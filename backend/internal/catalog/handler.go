package catalog

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Syferis-rm/eneba-interview/backend/internal/httpx"
	"github.com/Syferis-rm/eneba-interview/backend/internal/search"
)

// SuggestLimit is how many hits the header dropdown shows.
const SuggestLimit = 6

// queryTimeout bounds every catalog request, so one pathological query
// can't hold a database connection from the small pool for long.
const queryTimeout = 5 * time.Second

// ListHandler serves GET /products: the store page, with or without q.
func ListHandler(db *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, err := ParseParams(r.URL.Query())
		if err != nil {
			// Validation messages are written for API users and contain no
			// internal detail, so they are safe to return.
			httpx.Error(w, http.StatusBadRequest, "invalid_param", err.Error())
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
		defer cancel()

		res, err := List(ctx, db, p)
		if err != nil {
			slog.Error("list products", "err", err)
			httpx.Error(w, http.StatusInternalServerError, "internal", "could not load products")
			return
		}
		if res.Query != "" && res.Total == 0 {
			search.LogZeroResults(ctx, db, p.Q, res.Query)
		}
		httpx.JSON(w, http.StatusOK, res)
	}
}

// SuggestResponse is deliberately smaller than Result: the dropdown has no
// paging or "did you mean".
type SuggestResponse struct {
	Query string `json:"query"`
	Items []Item `json:"items"`
}

// SuggestHandler serves GET /search/suggest: the header autocomplete. It is
// List with relevance order and a small limit, so the dropdown's top hit
// is always the store's top hit for the same text.
func SuggestHandler(db *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := search.Clean(r.URL.Query().Get("q"))
		if q == "" {
			httpx.JSON(w, http.StatusOK, SuggestResponse{Items: []Item{}})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
		defer cancel()

		res, err := List(ctx, db, Params{Q: q, Sort: SortRelevance, Page: 1, Limit: SuggestLimit})
		if err != nil {
			slog.Error("search suggest", "err", err)
			httpx.Error(w, http.StatusInternalServerError, "internal", "could not load suggestions")
			return
		}
		httpx.JSON(w, http.StatusOK, SuggestResponse{Query: res.Query, Items: res.Items})
	}
}

// FacetsHandler serves GET /facets: filter and sort options for the store.
func FacetsHandler(db *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
		defer cancel()

		f, err := GetFacets(ctx, db)
		if err != nil {
			slog.Error("facets", "err", err)
			httpx.Error(w, http.StatusInternalServerError, "internal", "could not load filters")
			return
		}
		httpx.JSON(w, http.StatusOK, f)
	}
}
