package seed_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Syferis-rm/eneba-interview/backend/internal/seed"
	"github.com/Syferis-rm/eneba-interview/backend/internal/testdb"
)

func TestSeed(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()

	first, err := seed.Run(ctx, pool, seed.Options{})
	if err != nil {
		t.Fatalf("seed: %v", err)
	}
	if first.Products < 100 || first.Offers < first.Products*2 || first.Keys == 0 {
		t.Fatalf("catalog too small: %+v", first)
	}

	t.Run("refuses to run twice without reset", func(t *testing.T) {
		if _, err := seed.Run(ctx, pool, seed.Options{}); !errors.Is(err, seed.ErrAlreadySeeded) {
			t.Fatalf("err = %v, want ErrAlreadySeeded", err)
		}
	})

	t.Run("reset is deterministic", func(t *testing.T) {
		second, err := seed.Run(ctx, pool, seed.Options{Reset: true})
		if err != nil {
			t.Fatal(err)
		}
		if second != first {
			t.Fatalf("reseed gave %+v, first run gave %+v", second, first)
		}
	})

	// Data invariants the rest of the app relies on.
	checks := []struct {
		name  string
		query string // must return 0
	}{
		{"every product has at least 2 offers", `
			SELECT count(*) FROM products p
			WHERE (SELECT count(*) FROM offers o WHERE o.product_id = p.id) < 2`},
		{"seeded keys are all available and unowned", `
			SELECT count(*) FROM digital_keys WHERE status <> 'available' OR order_id IS NOT NULL`},
		{"some offers are sold out (for out-of-stock UI)", `
			SELECT CASE WHEN count(*) > 0 THEN 0 ELSE 1 END FROM offers o
			WHERE NOT EXISTS (SELECT 1 FROM digital_keys k WHERE k.offer_id = o.id)`},
		{"every game group has a unique slug per edition", `
			SELECT count(*) FROM (SELECT slug FROM products GROUP BY slug HAVING count(*) > 1) d`},
		{"homepage blocks exist", `
			SELECT CASE WHEN count(*) >= 4 THEN 0 ELSE 1 END FROM home_blocks WHERE enabled`},
		{"deals point at active offers", `
			SELECT count(*) FROM deals d JOIN offers o ON o.id = d.offer_id WHERE NOT o.is_active`},
	}
	for _, c := range checks {
		t.Run(c.name, func(t *testing.T) {
			var n int
			if err := pool.QueryRow(ctx, c.query).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n != 0 {
				t.Fatalf("check failed (%d)", n)
			}
		})
	}

	t.Run("schema rejects a reserved key without an order", func(t *testing.T) {
		_, err := pool.Exec(ctx, `UPDATE digital_keys SET status = 'reserved' WHERE id = 1`)
		if err == nil {
			t.Fatal("expected CHECK constraint violation, got nil")
		}
	})
}
