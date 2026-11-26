package home

import (
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Syferis-rm/eneba-interview/backend/internal/httpx"
)

// Handler serves GET /home. Only a failure to read the layout itself is a
// 500; a failing block is reported inside the page as status "error".
func Handler(db *pgxpool.Pool, reg Registry) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, err := Build(r.Context(), db, reg)
		if err != nil {
			slog.Error("home page", "err", err)
			httpx.Error(w, http.StatusInternalServerError, "internal", "could not load the homepage")
			return
		}
		httpx.JSON(w, http.StatusOK, page)
	}
}
