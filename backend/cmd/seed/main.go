// Command seed loads the demo catalog.
//
//	go run ./cmd/seed          # only works on an empty database
//	go run ./cmd/seed -reset   # wipe catalog/orders/homepage and reseed
package main

import (
	"context"
	"flag"
	"log/slog"
	"os"

	"github.com/Syferis-rm/eneba-interview/backend/internal/config"
	"github.com/Syferis-rm/eneba-interview/backend/internal/db"
	"github.com/Syferis-rm/eneba-interview/backend/internal/seed"
)

func main() {
	reset := flag.Bool("reset", false, "truncate existing catalog, orders and homepage data first")
	flag.Parse()

	if err := run(*reset); err != nil {
		slog.Error("seed failed", "err", err)
		os.Exit(1)
	}
}

func run(reset bool) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	// Seeding assumes the schema exists, so make sure it does.
	if err := db.Migrate(pool); err != nil {
		return err
	}
	stats, err := seed.Run(ctx, pool, seed.Options{Reset: reset})
	if err != nil {
		return err
	}
	slog.Info("seeded", "products", stats.Products, "offers", stats.Offers, "keys", stats.Keys)
	return nil
}
