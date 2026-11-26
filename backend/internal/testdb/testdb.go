// Package testdb gives tests a real, migrated Postgres database.
//
// We test against real Postgres rather than mocks because the interesting
// behaviour (constraints, locking, trigram search) lives in the database.
package testdb

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Syferis-rm/eneba-interview/backend/internal/db"
)

const defaultURL = "postgres://eneba:eneba@localhost:5432/eneba_test?sslmode=disable"

// New connects to TEST_DATABASE_URL (or the docker-compose test database),
// applies migrations, and empties every table so each test starts clean.
//
// Packages share one test database, so `make test` runs them with -p 1
// (one package at a time) to stop them truncating each other's data.
func New(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		url = defaultURL
	}

	ctx := context.Background()
	pool, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatalf("test database unavailable (run `docker compose up -d db`): %v", err)
	}
	t.Cleanup(pool.Close)

	if err := db.Migrate(pool); err != nil {
		t.Fatalf("migrate test database: %v", err)
	}
	Truncate(t, pool)
	return pool
}

// Truncate empties all application tables (but not goose's version table).
func Truncate(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		DO $$
		DECLARE tables text;
		BEGIN
			SELECT string_agg(format('%I', tablename), ', ') INTO tables
			FROM pg_tables
			WHERE schemaname = 'public' AND tablename <> 'goose_db_version';
			IF tables IS NOT NULL THEN
				EXECUTE 'TRUNCATE ' || tables || ' RESTART IDENTITY CASCADE';
			END IF;
		END $$`)
	if err != nil {
		t.Fatalf("truncate: %v", err)
	}
}
