// Package config reads all runtime settings from environment variables.
// Locally the Makefile loads backend/.env; on Render they come from the dashboard.
package config

import (
	"fmt"
	"os"
	"strings"
)

type Config struct {
	DatabaseURL string
	Port        string
	AppEnv      string // "development" or "production"
	FrontendURL string
	// Stripe test-mode keys. Both may be empty locally: the API still
	// runs, and checkout answers 503 until they're set.
	StripeSecretKey     string
	StripeWebhookSecret string
}

func Load() (Config, error) {
	cfg := Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		Port:        getenv("PORT", "8080"),
		AppEnv:      getenv("APP_ENV", "development"),
		FrontendURL: strings.TrimRight(getenv("FRONTEND_URL", "http://localhost:5173"), "/"),

		StripeSecretKey:     os.Getenv("STRIPE_SECRET_KEY"),
		StripeWebhookSecret: os.Getenv("STRIPE_WEBHOOK_SECRET"),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	// In production a half-configured payment setup is a deploy mistake;
	// fail at boot rather than on the first customer's checkout.
	if cfg.IsProduction() && (cfg.StripeSecretKey == "" || cfg.StripeWebhookSecret == "") {
		return Config{}, fmt.Errorf("STRIPE_SECRET_KEY and STRIPE_WEBHOOK_SECRET are required in production")
	}
	return cfg, nil
}

func (c Config) IsProduction() bool { return c.AppEnv == "production" }

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
