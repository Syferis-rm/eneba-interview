// Package config reads all runtime settings from environment variables.
// Locally the Makefile loads backend/.env; on Render they come from the dashboard.
package config

import (
	"fmt"
	"os"
)

type Config struct {
	DatabaseURL string
	Port        string
	AppEnv      string // "development" or "production"
	FrontendURL string
}

func Load() (Config, error) {
	cfg := Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		Port:        getenv("PORT", "8080"),
		AppEnv:      getenv("APP_ENV", "development"),
		FrontendURL: getenv("FRONTEND_URL", "http://localhost:5173"),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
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
