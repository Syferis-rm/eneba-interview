// Package auth handles accounts and server-side sessions.
//
// Passwords are hashed with bcrypt. A session is a random 32-byte token in
// an httpOnly cookie; the database stores only its SHA-256 hash, so a
// leaked database can't be used to log in, and logging out deletes the row
// so the session is revoked immediately (no JWT revocation problem).
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

const (
	// bcrypt cost 12 takes ~250 ms per hash on a small server: slow enough
	// to make offline guessing expensive, fast enough for a login.
	BcryptCost = 12
	SessionTTL = 30 * 24 * time.Hour

	MinPasswordLength = 8
	// bcrypt only uses the first 72 bytes and Go's bcrypt rejects longer
	// input, so we reject it up front with a clear message.
	MaxPasswordBytes   = 72
	MaxDisplayNameRune = 50
)

var (
	ErrEmailTaken = errors.New("email already registered")
	// One error for "no such email" and "wrong password", so the login
	// response doesn't reveal which emails have accounts.
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrNoSession          = errors.New("no valid session")
)

// ValidationError is a problem with user input; its message is safe to show.
type ValidationError struct{ Msg string }

func (e ValidationError) Error() string { return e.Msg }

type User struct {
	ID          string    `json:"id"`
	Email       string    `json:"email"`
	DisplayName string    `json:"display_name"`
	CreatedAt   time.Time `json:"created_at"`
}

// Register creates an account. Callers start a session separately.
func Register(ctx context.Context, db *pgxpool.Pool, email, password, displayName string) (User, error) {
	email = strings.TrimSpace(email)
	displayName = strings.TrimSpace(displayName)
	if err := validate(email, password, displayName); err != nil {
		return User{}, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), BcryptCost)
	if err != nil {
		return User{}, fmt.Errorf("hash password: %w", err)
	}

	var u User
	// No "SELECT first, then INSERT": two simultaneous sign-ups with one
	// email would both pass the check. The UNIQUE constraint on email
	// (citext, so case-insensitive) decides, and we translate its error.
	err = db.QueryRow(ctx, `
		INSERT INTO users (email, password_hash, display_name) VALUES ($1, $2, $3)
		RETURNING id, email, display_name, created_at`,
		email, string(hash), displayName,
	).Scan(&u.ID, &u.Email, &u.DisplayName, &u.CreatedAt)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" { // unique_violation
		return User{}, ErrEmailTaken
	}
	if err != nil {
		return User{}, fmt.Errorf("insert user: %w", err)
	}
	return u, nil
}

func validate(email, password, displayName string) error {
	// mail.ParseAddress also accepts `Name <a@b.c>`; requiring the parsed
	// address to equal the input rejects that form.
	if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email || len(email) > 254 {
		return ValidationError{"enter a valid email address"}
	}
	if utf8.RuneCountInString(password) < MinPasswordLength {
		return ValidationError{fmt.Sprintf("password must be at least %d characters", MinPasswordLength)}
	}
	if len(password) > MaxPasswordBytes {
		return ValidationError{fmt.Sprintf("password must be at most %d bytes", MaxPasswordBytes)}
	}
	if n := utf8.RuneCountInString(displayName); n == 0 || n > MaxDisplayNameRune {
		return ValidationError{fmt.Sprintf("display name must be 1 to %d characters", MaxDisplayNameRune)}
	}
	return nil
}

// dummyHash is compared against when the email doesn't exist, so a login
// for an unknown email takes as long as one with a wrong password. Without
// it, response time would reveal which emails are registered.
var dummyHash = sync.OnceValue(func() []byte {
	h, err := bcrypt.GenerateFromPassword([]byte("not-a-real-password"), BcryptCost)
	if err != nil {
		panic(err) // only fails for invalid cost or input, both constant here
	}
	return h
})

// Login checks credentials and returns the user.
func Login(ctx context.Context, db *pgxpool.Pool, email, password string) (User, error) {
	var u User
	var hash string
	err := db.QueryRow(ctx, `
		SELECT id, email, display_name, created_at, password_hash FROM users WHERE email = $1`,
		strings.TrimSpace(email),
	).Scan(&u.ID, &u.Email, &u.DisplayName, &u.CreatedAt, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		_ = bcrypt.CompareHashAndPassword(dummyHash(), []byte(password))
		return User{}, ErrInvalidCredentials
	}
	if err != nil {
		return User{}, fmt.Errorf("find user: %w", err)
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return User{}, ErrInvalidCredentials
	}
	return u, nil
}

// CreateSession issues a new session token for the user. The raw token
// goes to the browser only; the database keeps its hash.
func CreateSession(ctx context.Context, db *pgxpool.Pool, userID string) (token string, expires time.Time, err error) {
	raw := make([]byte, 32) // 256 bits from the OS CSPRNG: unguessable
	if _, err := rand.Read(raw); err != nil {
		return "", time.Time{}, fmt.Errorf("session token: %w", err)
	}
	token = base64.RawURLEncoding.EncodeToString(raw)
	expires = time.Now().Add(SessionTTL)

	// Housekeeping on login: drop this user's expired sessions so the table
	// doesn't grow forever without needing a background job.
	if _, err := db.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1 AND expires_at <= now()`, userID); err != nil {
		return "", time.Time{}, fmt.Errorf("clean sessions: %w", err)
	}
	if _, err := db.Exec(ctx,
		`INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		hashToken(token), userID, expires); err != nil {
		return "", time.Time{}, fmt.Errorf("insert session: %w", err)
	}
	return token, expires, nil
}

// UserBySession returns the user a session token belongs to, if the
// session exists and hasn't expired.
func UserBySession(ctx context.Context, db *pgxpool.Pool, token string) (User, error) {
	var u User
	err := db.QueryRow(ctx, `
		SELECT u.id, u.email, u.display_name, u.created_at
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > now()`, hashToken(token),
	).Scan(&u.ID, &u.Email, &u.DisplayName, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNoSession
	}
	if err != nil {
		return User{}, fmt.Errorf("find session: %w", err)
	}
	return u, nil
}

// DeleteSession revokes a session. Deleting an unknown token is not an
// error: logging out twice should just work.
func DeleteSession(ctx context.Context, db *pgxpool.Pool, token string) error {
	if _, err := db.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, hashToken(token)); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// hashToken is SHA-256, not bcrypt: the token is 256 random bits, so there
// is nothing to brute-force and a fast hash is enough. bcrypt's slowness
// only matters for low-entropy secrets like passwords.
func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
