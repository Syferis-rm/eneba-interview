// Command migrate applies pending migrations and exits. The API also does
// this on startup; this command exists for `make migrate` and for running
// against Neon from a laptop.
package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/Syferis-rm/eneba-interview/backend/internal/config"
	"github.com/Syferis-rm/eneba-interview/backend/internal/db"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config", "err", err)
		os.Exit(1)
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("connect", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := db.Migrate(pool); err != nil {
		slog.Error("migrate", "err", err)
		os.Exit(1)
	}
	slog.Info("migrations applied")
}
