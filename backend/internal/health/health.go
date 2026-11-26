// Package health exposes GET /api/v1/healthz, used by Render's health check
// and by the frontend's day-1 "is everything connected" check.
package health

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/Syferis-rm/eneba-interview/backend/internal/httpx"
)

// Pinger is the one thing this handler needs from the database. Taking an
// interface instead of *pgxpool.Pool lets the test fake a dead database.
type Pinger interface {
	Ping(ctx context.Context) error
}

type Response struct {
	Status   string `json:"status"`   // "ok" or "degraded"
	Database string `json:"database"` // "ok" or "unreachable"
}

func Handler(db Pinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()

		if err := db.Ping(ctx); err != nil {
			slog.Warn("health check: database ping failed", "err", err)
			httpx.JSON(w, http.StatusServiceUnavailable, Response{Status: "degraded", Database: "unreachable"})
			return
		}
		httpx.JSON(w, http.StatusOK, Response{Status: "ok", Database: "ok"})
	}
}
