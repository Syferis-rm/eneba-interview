// Command api runs the marketplace REST API.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Syferis-rm/eneba-interview/backend/internal/checkout"
	"github.com/Syferis-rm/eneba-interview/backend/internal/config"
	"github.com/Syferis-rm/eneba-interview/backend/internal/db"
	"github.com/Syferis-rm/eneba-interview/backend/internal/server"
)

func main() {
	if err := run(); err != nil {
		slog.Error("api stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	// Cancelled on Ctrl+C locally, or on SIGTERM when Render redeploys.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := db.Migrate(pool); err != nil {
		return err
	}
	slog.Info("database migrated")

	deps := server.Deps{
		DB:                  pool,
		SecureCookies:       cfg.IsProduction(),
		StripeWebhookSecret: cfg.StripeWebhookSecret,
		FrontendURL:         cfg.FrontendURL,
	}
	if cfg.StripeSecretKey != "" {
		deps.Payments = checkout.NewStripe(cfg.StripeSecretKey)
	} else {
		slog.Warn("STRIPE_SECRET_KEY not set: checkout is disabled")
	}

	// Gives abandoned reservations' keys back if Stripe's expiry webhook
	// never arrives. Stops with ctx on shutdown.
	go checkout.RunSweeper(ctx, pool, time.Minute)

	srv := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: server.New(deps),
		// Timeouts so a slow or malicious client can't hold connections forever.
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("api listening", "addr", srv.Addr, "env", cfg.AppEnv)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		slog.Info("shutting down")
	}

	// Let in-flight requests finish before exiting.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
