package orders

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Syferis-rm/eneba-interview/backend/internal/auth"
	"github.com/Syferis-rm/eneba-interview/backend/internal/httpx"
)

const queryTimeout = 5 * time.Second

type listResponse struct {
	Orders []Summary `json:"orders"`
}

// ListHandler serves GET /orders (behind RequireAuth).
func ListHandler(db *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, _ := auth.UserFrom(r.Context())
		ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
		defer cancel()
		list, err := List(ctx, db, u.ID)
		if err != nil {
			slog.Error("list orders", "err", err)
			httpx.Error(w, http.StatusInternalServerError, "internal", "could not load orders")
			return
		}
		httpx.JSON(w, http.StatusOK, listResponse{list})
	}
}

// GetHandler serves GET /orders/{id} (behind RequireAuth).
func GetHandler(db *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, _ := auth.UserFrom(r.Context())
		ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
		defer cancel()
		o, err := Get(ctx, db, u.ID, chi.URLParam(r, "id"))
		if errors.Is(err, ErrNotFound) {
			httpx.Error(w, http.StatusNotFound, "not_found", "order not found")
			return
		}
		if err != nil {
			slog.Error("get order", "err", err)
			httpx.Error(w, http.StatusInternalServerError, "internal", "could not load the order")
			return
		}
		// The response can contain key codes: never let a browser or a
		// shared proxy cache it.
		w.Header().Set("Cache-Control", "no-store")
		httpx.JSON(w, http.StatusOK, o)
	}
}
