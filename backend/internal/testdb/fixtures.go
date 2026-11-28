package testdb

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Small hand-made fixtures for tests that need exact numbers ("an offer
// with exactly 10 keys") rather than the seeded catalog.

// User inserts a user and returns its id. The password hash is a
// placeholder: tests log in by creating a session directly.
func User(t *testing.T, pool *pgxpool.Pool, email string) string {
	t.Helper()
	var id string
	err := pool.QueryRow(context.Background(), `
		INSERT INTO users (email, password_hash, display_name)
		VALUES ($1, 'x', 'Tester') RETURNING id`, email).Scan(&id)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	return id
}

// Offer creates a product called title with one active offer at
// priceCents that has `keys` available keys, and returns the offer id.
// Titles must be unique within a test.
func Offer(t *testing.T, pool *pgxpool.Pool, title string, priceCents, keys int) int64 {
	t.Helper()
	ctx := context.Background()
	slug := strings.ReplaceAll(strings.ToLower(title), " ", "-")
	var offerID int64
	err := pool.QueryRow(ctx, `
		WITH pl AS (
			INSERT INTO platforms (slug, name) VALUES ('pc', 'PC')
			ON CONFLICT (slug) DO UPDATE SET name = EXCLUDED.name RETURNING id
		), r AS (
			INSERT INTO regions (slug, name) VALUES ('global', 'Global')
			ON CONFLICT (slug) DO UPDATE SET name = EXCLUDED.name RETURNING id
		), p AS (
			INSERT INTO products (slug, title, kind, platform_id, region_id, game_group)
			SELECT $1, $2, 'game', pl.id, r.id, $1 FROM pl, r RETURNING id
		), s AS (
			INSERT INTO sellers (name, rating, joined_at) VALUES ('Seller of ' || $2, 4.5, '2020-01-01') RETURNING id
		)
		INSERT INTO offers (product_id, seller_id, price_cents)
		SELECT p.id, s.id, $3 FROM p, s RETURNING id`, slug, title, priceCents).Scan(&offerID)
	if err != nil {
		t.Fatalf("insert offer %q: %v", title, err)
	}
	_, err = pool.Exec(ctx, `
		INSERT INTO digital_keys (offer_id, code)
		SELECT $1, $2 || '-' || g FROM generate_series(1, $3::int) g`,
		offerID, fmt.Sprintf("KEY-%d", offerID), keys)
	if err != nil {
		t.Fatalf("insert keys: %v", err)
	}
	return offerID
}

// AvailableKeys counts an offer's available keys (its stock).
func AvailableKeys(t *testing.T, pool *pgxpool.Pool, offerID int64) int {
	t.Helper()
	var n int
	err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM digital_keys WHERE offer_id = $1 AND status = 'available'`, offerID).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	return n
}
