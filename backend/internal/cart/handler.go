package cart

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Syferis-rm/eneba-interview/backend/internal/auth"
	"github.com/Syferis-rm/eneba-interview/backend/internal/httpx"
)

const queryTimeout = 5 * time.Second

// Every cart endpoint answers with the whole cart, so the frontend can
// put the response straight into its cache instead of refetching.

// GetHandler serves GET /cart.
func GetHandler(db *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		respond(w, r, db)
	}
}

// SetHandler serves PUT /cart/items/{offerID} with {"quantity": n}.
func SetHandler(db *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		offerID, ok := parseOfferID(w, r)
		if !ok {
			return
		}
		var body struct {
			Quantity int `json:"quantity"`
		}
		if !httpx.DecodeJSON(w, r, &body) {
			return
		}
		u, _ := auth.UserFrom(r.Context())
		ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
		defer cancel()

		err := SetQuantity(ctx, db, u.ID, offerID, body.Quantity)
		var se StockError
		switch {
		case errors.Is(err, ErrInvalidQty):
			httpx.Error(w, http.StatusBadRequest, "invalid_input", err.Error())
			return
		case errors.Is(err, ErrOfferNotFound):
			httpx.Error(w, http.StatusNotFound, "not_found", "this offer is no longer available")
			return
		case errors.As(err, &se):
			httpx.Error(w, http.StatusConflict, "insufficient_stock", se.Error())
			return
		case err != nil:
			slog.Error("set cart item", "err", err)
			httpx.Error(w, http.StatusInternalServerError, "internal", "could not update the cart")
			return
		}
		respond(w, r, db)
	}
}

// RemoveHandler serves DELETE /cart/items/{offerID}.
func RemoveHandler(db *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		offerID, ok := parseOfferID(w, r)
		if !ok {
			return
		}
		u, _ := auth.UserFrom(r.Context())
		ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
		defer cancel()
		if err := Remove(ctx, db, u.ID, offerID); err != nil {
			slog.Error("remove cart item", "err", err)
			httpx.Error(w, http.StatusInternalServerError, "internal", "could not update the cart")
			return
		}
		respond(w, r, db)
	}
}

func respond(w http.ResponseWriter, r *http.Request, db *pgxpool.Pool) {
	u, _ := auth.UserFrom(r.Context()) // routes are behind RequireAuth
	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()
	c, err := Get(ctx, db, u.ID)
	if err != nil {
		slog.Error("get cart", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "internal", "could not load the cart")
		return
	}
	httpx.JSON(w, http.StatusOK, c)
}

func parseOfferID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "offerID"), 10, 64)
	if err != nil || id <= 0 {
		httpx.Error(w, http.StatusBadRequest, "invalid_param", "offer id must be a positive integer")
		return 0, false
	}
	return id, true
}
