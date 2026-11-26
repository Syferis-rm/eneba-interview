package auth_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Syferis-rm/eneba-interview/backend/internal/auth"
	"github.com/Syferis-rm/eneba-interview/backend/internal/httpx"
	"github.com/Syferis-rm/eneba-interview/backend/internal/testdb"
)

const password = "correct horse battery"

// newServer mounts the auth routes the same way server.New does.
func newServer(t *testing.T, pool *pgxpool.Pool, h auth.Handlers) *httptest.Server {
	t.Helper()
	if h.Limiter == nil {
		h.Limiter = auth.NewRateLimiter(1000, time.Minute)
	}
	h.DB = pool
	r := chi.NewRouter()
	r.Use(auth.LoadUser(pool))
	r.Post("/auth/register", h.Register)
	r.Post("/auth/login", h.Login)
	r.Post("/auth/logout", h.Logout)
	r.With(auth.RequireAuth).Get("/auth/me", h.Me)
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return srv
}

// do sends a request, optionally with a JSON body and a session cookie.
func do(t *testing.T, srv *httptest.Server, method, path string, body any, session string) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequest(method, srv.URL+path, &buf)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if session != "" {
		req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: session})
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func sessionCookie(t *testing.T, resp *http.Response) *http.Cookie {
	t.Helper()
	for _, c := range resp.Cookies() {
		if c.Name == auth.CookieName {
			return c
		}
	}
	t.Fatalf("no %s cookie in response", auth.CookieName)
	return nil
}

func errorCode(t *testing.T, resp *http.Response) string {
	t.Helper()
	var body httpx.ErrorBody
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("error body is not JSON: %v", err)
	}
	return body.Error.Code
}

func register(t *testing.T, srv *httptest.Server, email string) *http.Cookie {
	t.Helper()
	resp := do(t, srv, "POST", "/auth/register",
		map[string]string{"email": email, "password": password, "display_name": "Tester"}, "")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register %s: status %d", email, resp.StatusCode)
	}
	return sessionCookie(t, resp)
}

func TestRegister(t *testing.T) {
	pool := testdb.New(t)
	srv := newServer(t, pool, auth.Handlers{})
	ctx := context.Background()

	resp := do(t, srv, "POST", "/auth/register",
		map[string]string{"email": "Alice@Example.com", "password": password, "display_name": "  Alice "}, "")
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	var body struct{ User auth.User }
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.User.DisplayName != "Alice" || body.User.ID == "" {
		t.Errorf("user = %+v (display name should be trimmed)", body.User)
	}

	t.Run("session cookie is httpOnly and SameSite=Lax", func(t *testing.T) {
		c := sessionCookie(t, resp)
		if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.Value == "" {
			t.Errorf("cookie = %+v", c)
		}
		if c.Secure {
			t.Error("cookie is Secure although Handlers.Secure is false (local http)")
		}
	})

	t.Run("password is stored as a bcrypt hash", func(t *testing.T) {
		var hash string
		if err := pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1`, body.User.ID).Scan(&hash); err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(hash, "$2a$12$") || strings.Contains(hash, password) {
			t.Errorf("password_hash = %q, want a cost-12 bcrypt hash", hash)
		}
	})

	t.Run("only the token's SHA-256 is stored", func(t *testing.T) {
		token := sessionCookie(t, resp).Value
		var stored []byte
		if err := pool.QueryRow(ctx, `SELECT token_hash FROM sessions WHERE user_id = $1`, body.User.ID).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		want := sha256.Sum256([]byte(token))
		if !bytes.Equal(stored, want[:]) || bytes.Contains(stored, []byte(token)) {
			t.Error("sessions.token_hash is not the SHA-256 of the cookie token")
		}
	})

	t.Run("email is unique case-insensitively", func(t *testing.T) {
		resp := do(t, srv, "POST", "/auth/register",
			map[string]string{"email": "alice@example.COM", "password": password, "display_name": "Other"}, "")
		if resp.StatusCode != http.StatusConflict || errorCode(t, resp) != "email_taken" {
			t.Errorf("status = %d, want 409 email_taken", resp.StatusCode)
		}
	})

	invalid := []struct{ name, email, password, display string }{
		{"no @", "alice.example.com", password, "A"},
		{"display-name form", "Alice <a@example.com>", password, "A"},
		{"short password", "b@example.com", "short", "B"},
		{"73-byte password", "c@example.com", strings.Repeat("x", 73), "C"},
		{"empty display name", "d@example.com", password, "   "},
		{"long display name", "e@example.com", password, strings.Repeat("n", 51)},
	}
	for _, tt := range invalid {
		t.Run("400 for "+tt.name, func(t *testing.T) {
			resp := do(t, srv, "POST", "/auth/register",
				map[string]string{"email": tt.email, "password": tt.password, "display_name": tt.display}, "")
			if resp.StatusCode != http.StatusBadRequest || errorCode(t, resp) != "invalid_input" {
				t.Errorf("status = %d, want 400 invalid_input", resp.StatusCode)
			}
		})
	}
}

func TestLoginLogout(t *testing.T) {
	pool := testdb.New(t)
	srv := newServer(t, pool, auth.Handlers{})
	register(t, srv, "bob@example.com")

	t.Run("me without a session is 401", func(t *testing.T) {
		if resp := do(t, srv, "GET", "/auth/me", nil, ""); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("status = %d", resp.StatusCode)
		}
	})

	t.Run("wrong password and unknown email look identical", func(t *testing.T) {
		wrong := do(t, srv, "POST", "/auth/login", map[string]string{"email": "bob@example.com", "password": "nope-nope-nope"}, "")
		unknown := do(t, srv, "POST", "/auth/login", map[string]string{"email": "nobody@example.com", "password": password}, "")
		for name, resp := range map[string]*http.Response{"wrong password": wrong, "unknown email": unknown} {
			if resp.StatusCode != http.StatusUnauthorized || errorCode(t, resp) != "invalid_credentials" {
				t.Errorf("%s: status = %d, want 401 invalid_credentials", name, resp.StatusCode)
			}
			if len(resp.Cookies()) != 0 {
				t.Errorf("%s: a cookie was set", name)
			}
		}
	})

	var session string
	t.Run("login works with any email casing", func(t *testing.T) {
		resp := do(t, srv, "POST", "/auth/login", map[string]string{"email": " BOB@example.com ", "password": password}, "")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status = %d", resp.StatusCode)
		}
		session = sessionCookie(t, resp).Value
	})

	t.Run("me with the session returns the user", func(t *testing.T) {
		resp := do(t, srv, "GET", "/auth/me", nil, session)
		var body struct{ User auth.User }
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK || body.User.Email != "bob@example.com" {
			t.Errorf("status %d, user %+v", resp.StatusCode, body.User)
		}
	})

	t.Run("logout revokes the session immediately", func(t *testing.T) {
		resp := do(t, srv, "POST", "/auth/logout", nil, session)
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("status = %d", resp.StatusCode)
		}
		if c := sessionCookie(t, resp); c.MaxAge >= 0 || c.Value != "" {
			t.Errorf("cookie not cleared: %+v", c)
		}
		// Even a client that ignores the cleared cookie is now logged out.
		if resp := do(t, srv, "GET", "/auth/me", nil, session); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("me after logout: status = %d, want 401", resp.StatusCode)
		}
	})

	t.Run("logging out twice is fine", func(t *testing.T) {
		if resp := do(t, srv, "POST", "/auth/logout", nil, session); resp.StatusCode != http.StatusNoContent {
			t.Errorf("status = %d", resp.StatusCode)
		}
	})

	t.Run("expired sessions are rejected", func(t *testing.T) {
		s := register(t, srv, "carol@example.com").Value
		if _, err := pool.Exec(context.Background(), `
			UPDATE sessions SET expires_at = now() - interval '1 second'
			WHERE user_id = (SELECT id FROM users WHERE email = 'carol@example.com')`); err != nil {
			t.Fatal(err)
		}
		if resp := do(t, srv, "GET", "/auth/me", nil, s); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", resp.StatusCode)
		}
	})

	t.Run("a made-up token is rejected", func(t *testing.T) {
		if resp := do(t, srv, "GET", "/auth/me", nil, "not-a-real-token"); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", resp.StatusCode)
		}
	})
}

func TestRequestFormat(t *testing.T) {
	srv := newServer(t, testdb.New(t), auth.Handlers{})

	t.Run("non-JSON body is 415 (CSRF: HTML forms can't send JSON)", func(t *testing.T) {
		resp, err := http.Post(srv.URL+"/auth/login", "application/x-www-form-urlencoded",
			strings.NewReader("email=a@b.c&password=12345678"))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusUnsupportedMediaType {
			t.Errorf("status = %d, want 415", resp.StatusCode)
		}
	})

	t.Run("malformed JSON is 400", func(t *testing.T) {
		resp, err := http.Post(srv.URL+"/auth/login", "application/json", strings.NewReader("{nope"))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("status = %d, want 400", resp.StatusCode)
		}
	})
}

func TestSecureCookieInProduction(t *testing.T) {
	srv := newServer(t, testdb.New(t), auth.Handlers{Secure: true})
	if c := register(t, srv, "dana@example.com"); !c.Secure {
		t.Error("cookie is not Secure with Handlers.Secure = true")
	}
}

func TestLoginRateLimit(t *testing.T) {
	srv := newServer(t, testdb.New(t), auth.Handlers{Limiter: auth.NewRateLimiter(3, time.Minute)})
	creds := map[string]string{"email": "nobody@example.com", "password": "guess-guess"}
	for i := range 3 {
		if resp := do(t, srv, "POST", "/auth/login", creds, ""); resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("attempt %d: status = %d, want 401", i+1, resp.StatusCode)
		}
	}
	resp := do(t, srv, "POST", "/auth/login", creds, "")
	if resp.StatusCode != http.StatusTooManyRequests || resp.Header.Get("Retry-After") == "" {
		t.Errorf("4th attempt: status = %d, Retry-After = %q; want 429 with Retry-After",
			resp.StatusCode, resp.Header.Get("Retry-After"))
	}
}
