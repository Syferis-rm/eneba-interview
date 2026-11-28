package checkout

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stripe/stripe-go/v87/webhook"

	"github.com/Syferis-rm/eneba-interview/backend/internal/auth"
	"github.com/Syferis-rm/eneba-interview/backend/internal/httpx"
)

// Long enough for a Stripe round trip on top of the database work.
const requestTimeout = 20 * time.Second

type Handlers struct {
	DB *pgxpool.Pool
	// Nil when STRIPE_SECRET_KEY isn't set; checkout then answers 503
	// instead of failing in a confusing way.
	Payments      Payments
	WebhookSecret string
	// Where Stripe sends the shopper back to (success / cancel pages).
	FrontendURL string
}

type shortageBody struct {
	Error struct {
		Code    string     `json:"code"`
		Message string     `json:"message"`
		Items   []Shortage `json:"items"`
	} `json:"error"`
}

// Start serves POST /checkout. The body is ignored: everything comes from
// the server-side cart. It still has to be JSON, which is part of the
// CSRF protection (see httpx.DecodeJSON).
func (h Handlers) Start(w http.ResponseWriter, r *http.Request) {
	var ignored struct{}
	if !httpx.DecodeJSON(w, r, &ignored) {
		return
	}
	if h.Payments == nil {
		httpx.Error(w, http.StatusServiceUnavailable, "payments_unavailable", "payments are not configured on this server")
		return
	}
	u, _ := auth.UserFrom(r.Context())
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	res, err := Start(ctx, h.DB, h.Payments, u.ID, h.FrontendURL)
	var se ShortError
	switch {
	case errors.Is(err, ErrEmptyCart):
		httpx.Error(w, http.StatusBadRequest, "empty_cart", "your cart is empty")
	case errors.As(err, &se):
		// The standard error shape plus the lines that are short, so the
		// cart can mark exactly which items to fix.
		var body shortageBody
		body.Error.Code = "insufficient_stock"
		body.Error.Message = "some items in your cart no longer have enough keys"
		body.Error.Items = se.Items
		httpx.JSON(w, http.StatusConflict, body)
	case err != nil:
		slog.Error("checkout", "err", err)
		httpx.Error(w, http.StatusBadGateway, "checkout_failed", "could not start the payment, please try again")
	default:
		httpx.JSON(w, http.StatusOK, res)
	}
}

// Cancel serves POST /orders/{id}/cancel.
func (h Handlers) Cancel(w http.ResponseWriter, r *http.Request) {
	var ignored struct{}
	if !httpx.DecodeJSON(w, r, &ignored) {
		return
	}
	if h.Payments == nil {
		httpx.Error(w, http.StatusServiceUnavailable, "payments_unavailable", "payments are not configured on this server")
		return
	}
	u, _ := auth.UserFrom(r.Context())
	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()

	err := Cancel(ctx, h.DB, h.Payments, u.ID, chi.URLParam(r, "id"))
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.Error(w, http.StatusNotFound, "not_found", "order not found")
	case errors.Is(err, ErrAlreadyPaid):
		httpx.Error(w, http.StatusConflict, "already_paid", "this order has already been paid")
	case err != nil:
		slog.Error("cancel order", "err", err)
		httpx.Error(w, http.StatusBadGateway, "cancel_failed", "could not cancel the payment, please try again")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// Webhook serves POST /webhooks/stripe. Stripe calls it directly (not
// through the browser), so there's no session; the signature is the auth.
func (h Handlers) Webhook(w http.ResponseWriter, r *http.Request) {
	if h.WebhookSecret == "" {
		httpx.Error(w, http.StatusServiceUnavailable, "payments_unavailable", "webhooks are not configured on this server")
		return
	}
	// Checkout session events are a few KB; 64 KB is generous.
	payload, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_body", "could not read the body")
		return
	}
	// Verifies the HMAC signature over the raw body and rejects old
	// timestamps (replays). The API-version check is skipped: we read a
	// handful of long-stable session fields, and the webhook endpoint's
	// version is set in the Stripe dashboard, not by this library.
	event, err := webhook.ConstructEventWithOptions(payload, r.Header.Get("Stripe-Signature"), h.WebhookSecret,
		webhook.ConstructEventOptions{IgnoreAPIVersionMismatch: true})
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_signature", "signature verification failed")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), requestTimeout)
	defer cancel()
	if err := HandleEvent(ctx, h.DB, event); err != nil {
		// 500 makes Stripe retry later; HandleEvent rolled everything back.
		slog.Error("stripe webhook", "event", event.ID, "type", event.Type, "err", err)
		httpx.Error(w, http.StatusInternalServerError, "internal", "could not process the event")
		return
	}
	w.WriteHeader(http.StatusOK)
}
