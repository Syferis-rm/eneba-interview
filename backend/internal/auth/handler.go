package auth

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"mime"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Syferis-rm/eneba-interview/backend/internal/httpx"
)

const CookieName = "session"

// Handlers holds what the auth endpoints need. One limiter is shared by
// login and register: both are ways to hammer the password hasher.
type Handlers struct {
	DB *pgxpool.Pool
	// Secure is true in production (HTTPS). Locally the app runs on plain
	// http://localhost, where a Secure cookie would never be sent back.
	Secure  bool
	Limiter *RateLimiter
}

type credentials struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
}

type userResponse struct {
	User User `json:"user"`
}

// Register serves POST /auth/register and logs the new user in.
func (h Handlers) Register(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if !h.allow(w, r) || !decodeJSON(w, r, &c) {
		return
	}
	u, err := Register(r.Context(), h.DB, c.Email, c.Password, c.DisplayName)
	var ve ValidationError
	switch {
	case errors.As(err, &ve):
		httpx.Error(w, http.StatusBadRequest, "invalid_input", ve.Msg)
		return
	case errors.Is(err, ErrEmailTaken):
		// Unlike login, sign-up can't hide whether an email is registered:
		// the user needs to know to log in instead. The rate limit is what
		// stops this being used to enumerate emails in bulk.
		httpx.Error(w, http.StatusConflict, "email_taken", "an account with this email already exists")
		return
	case err != nil:
		slog.Error("register", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "internal", "could not create the account")
		return
	}
	if !h.startSession(w, r, u) {
		return
	}
	httpx.JSON(w, http.StatusCreated, userResponse{u})
}

// Login serves POST /auth/login.
func (h Handlers) Login(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if !h.allow(w, r) || !decodeJSON(w, r, &c) {
		return
	}
	u, err := Login(r.Context(), h.DB, c.Email, c.Password)
	if errors.Is(err, ErrInvalidCredentials) {
		httpx.Error(w, http.StatusUnauthorized, "invalid_credentials", "invalid email or password")
		return
	}
	if err != nil {
		slog.Error("login", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "internal", "could not log in")
		return
	}
	if !h.startSession(w, r, u) {
		return
	}
	httpx.JSON(w, http.StatusOK, userResponse{u})
}

// Logout serves POST /auth/logout. It always succeeds and clears the
// cookie, even with no valid session, so the client ends up logged out.
func (h Handlers) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(CookieName); err == nil {
		if err := DeleteSession(r.Context(), h.DB, c.Value); err != nil {
			slog.Error("logout", "err", err)
			httpx.Error(w, http.StatusInternalServerError, "internal", "could not log out")
			return
		}
	}
	http.SetCookie(w, h.cookie("", time.Unix(0, 0), -1))
	w.WriteHeader(http.StatusNoContent)
}

// Me serves GET /auth/me. Mounted behind RequireAuth, so a user is present.
func (h Handlers) Me(w http.ResponseWriter, r *http.Request) {
	u, _ := UserFrom(r.Context())
	httpx.JSON(w, http.StatusOK, userResponse{u})
}

func (h Handlers) startSession(w http.ResponseWriter, r *http.Request, u User) bool {
	token, expires, err := CreateSession(r.Context(), h.DB, u.ID)
	if err != nil {
		slog.Error("create session", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "internal", "could not start a session")
		return false
	}
	http.SetCookie(w, h.cookie(token, expires, int(SessionTTL.Seconds())))
	return true
}

func (h Handlers) cookie(value string, expires time.Time, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:  CookieName,
		Value: value,
		Path:  "/",
		// HttpOnly: page JavaScript can't read the token, so an XSS bug
		// can't steal the session.
		HttpOnly: true,
		Secure:   h.Secure,
		// Lax: the browser doesn't send the cookie on cross-site POSTs,
		// which is our CSRF protection (together with JSON-only bodies).
		SameSite: http.SameSiteLaxMode,
		Expires:  expires,
		MaxAge:   maxAge,
	}
}

func (h Handlers) allow(w http.ResponseWriter, r *http.Request) bool {
	ok, retry := h.Limiter.Allow(clientIP(r))
	if !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(retry.Seconds()))))
		httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "too many attempts, try again later")
	}
	return ok
}

// clientIP is the rate-limit key. chi's RealIP middleware replaces
// RemoteAddr with the X-Forwarded-For / X-Real-IP address set by Render
// and Vercel. Without those headers (local dev) RemoteAddr is "ip:port"
// and the port changes per connection, so it must be stripped.
//
// Known limit: RealIP trusts the header, so a client calling the Render
// URL directly could rotate fake IPs. Fine for a demo; production would
// only trust the header from known proxy addresses.
func clientIP(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// decodeJSON accepts only application/json bodies of a few KB.
// Requiring JSON matters for CSRF: a plain HTML form on another site can
// only send form-encoded or text bodies, never application/json.
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mt != "application/json" {
		httpx.Error(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "send a JSON body")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_json", "request body is not valid JSON")
		return false
	}
	return true
}

type ctxKey struct{}

// UserFrom returns the logged-in user stored by LoadUser, if any.
func UserFrom(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(ctxKey{}).(User)
	return u, ok
}

// LoadUser reads the session cookie on every request and, if it's valid,
// puts the user in the request context. It never rejects a request;
// RequireAuth does that for routes that need a user.
func LoadUser(db *pgxpool.Pool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := r.Cookie(CookieName)
			if err != nil || c.Value == "" {
				next.ServeHTTP(w, r)
				return
			}
			u, err := UserBySession(r.Context(), db, c.Value)
			if err != nil {
				if !errors.Is(err, ErrNoSession) {
					slog.Error("load session", "err", err) // the token itself is never logged
				}
				next.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)))
		})
	}
}

// RequireAuth answers 401 when no user is logged in.
func RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := UserFrom(r.Context()); !ok {
			httpx.Error(w, http.StatusUnauthorized, "unauthorized", "log in to continue")
			return
		}
		next.ServeHTTP(w, r)
	})
}
