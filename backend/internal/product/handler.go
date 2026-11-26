package product

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Syferis-rm/eneba-interview/backend/internal/httpx"
)

const queryTimeout = 5 * time.Second

// DetailHandler serves GET /products/{slug}.
func DetailHandler(db *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
		defer cancel()
		d, err := Get(ctx, db, chi.URLParam(r, "slug"))
		if writeErr(w, err, "product") {
			return
		}
		httpx.JSON(w, http.StatusOK, d)
	}
}

type OffersResponse struct {
	Sort   string       `json:"sort"`
	Sorts  []SortOption `json:"sorts"`
	Offers []Offer      `json:"offers"`
}

// OffersHandler serves GET /products/{slug}/offers?sort=price|rating|sales&in_stock=1.
func OffersHandler(db *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p := OfferParams{Sort: r.URL.Query().Get("sort"), InStockOnly: r.URL.Query().Get("in_stock") == "1"}
		if p.Sort == "" {
			p.Sort = SortPrice
		}
		if !ValidSort(p.Sort) {
			httpx.Error(w, http.StatusBadRequest, "invalid_param", "sort must be price, rating or sales")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
		defer cancel()
		offers, err := ListOffers(ctx, db, chi.URLParam(r, "slug"), p)
		if writeErr(w, err, "offers") {
			return
		}
		httpx.JSON(w, http.StatusOK, OffersResponse{Sort: p.Sort, Sorts: SortOptions, Offers: offers})
	}
}

type HistoryResponse struct {
	Days   int          `json:"days"`
	Points []PricePoint `json:"points"`
}

// HistoryHandler serves GET /products/{slug}/price-history.
func HistoryHandler(db *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
		defer cancel()
		points, err := PriceHistory(ctx, db, chi.URLParam(r, "slug"))
		if writeErr(w, err, "price history") {
			return
		}
		httpx.JSON(w, http.StatusOK, HistoryResponse{Days: HistoryDays, Points: points})
	}
}

// writeErr writes the error response, if any, and reports whether it did.
// Unknown slugs are 404; anything else is logged and hidden behind a 500.
func writeErr(w http.ResponseWriter, err error, what string) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "not_found", "product not found")
	default:
		slog.Error("load "+what, "err", err)
		httpx.Error(w, http.StatusInternalServerError, "internal", "could not load "+what)
	}
	return true
}
