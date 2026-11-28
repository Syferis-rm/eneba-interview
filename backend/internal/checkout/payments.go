package checkout

import (
	"context"
	"fmt"
	"time"

	"github.com/stripe/stripe-go/v87"
)

// Payments is the part of Stripe that checkout calls over the network.
// It's an interface so tests can use a fake and never touch Stripe. The
// webhook side needs no interface: verifying a signature is local, and
// tests sign their own payloads with the same secret.
type Payments interface {
	CreateSession(ctx context.Context, req SessionRequest) (Session, error)
	// ExpireSession closes a session so it can no longer be paid, and
	// returns its final status: "expired", or "complete" if the customer
	// paid before we could close it (then the keys must NOT be released).
	ExpireSession(ctx context.Context, sessionID string) (string, error)
}

type SessionRequest struct {
	OrderID    string
	Items      []LineItem
	ExpiresAt  time.Time
	SuccessURL string
	CancelURL  string
}

type LineItem struct {
	Name           string
	UnitPriceCents int
	Quantity       int
}

type Session struct {
	ID  string
	URL string
}

// Session statuses returned by ExpireSession (Stripe's own values).
const (
	SessionComplete = string(stripe.CheckoutSessionStatusComplete)
	SessionExpired  = string(stripe.CheckoutSessionStatusExpired)
)

// Stripe is the real Payments, using Stripe Checkout (the hosted payment
// page), so card details never reach our server.
type Stripe struct {
	client *stripe.Client
}

func NewStripe(secretKey string) *Stripe {
	return &Stripe{client: stripe.NewClient(secretKey)}
}

func (s *Stripe) CreateSession(ctx context.Context, req SessionRequest) (Session, error) {
	params := &stripe.CheckoutSessionCreateParams{
		Mode: stripe.String(string(stripe.CheckoutSessionModePayment)),
		// How the webhook finds our order again.
		ClientReferenceID: stripe.String(req.OrderID),
		SuccessURL:        stripe.String(req.SuccessURL),
		CancelURL:         stripe.String(req.CancelURL),
		ExpiresAt:         stripe.Int64(req.ExpiresAt.Unix()),
		// New Stripe accounts turn on Managed Payments (Stripe as merchant
		// of record) by default, which rejects sessions whose products
		// have no tax code. We're the seller and don't do tax categories,
		// so switch it off per session rather than depend on a dashboard
		// setting.
		ManagedPayments: &stripe.CheckoutSessionCreateManagedPaymentsParams{Enabled: stripe.Bool(false)},
	}
	for _, it := range req.Items {
		params.LineItems = append(params.LineItems, &stripe.CheckoutSessionCreateLineItemParams{
			Quantity: stripe.Int64(int64(it.Quantity)),
			// Inline price_data: prices come from our database at checkout
			// time, so there are no Stripe Product/Price objects to sync.
			PriceData: &stripe.CheckoutSessionCreateLineItemPriceDataParams{
				Currency:    stripe.String(string(stripe.CurrencyEUR)),
				UnitAmount:  stripe.Int64(int64(it.UnitPriceCents)),
				ProductData: &stripe.CheckoutSessionCreateLineItemPriceDataProductDataParams{Name: stripe.String(it.Name)},
			},
		})
	}
	// If our request times out after Stripe created the session and we
	// retry, the same key returns the same session instead of a second one.
	params.SetIdempotencyKey("checkout-" + req.OrderID)

	sess, err := s.client.V1CheckoutSessions.Create(ctx, params)
	if err != nil {
		return Session{}, fmt.Errorf("create stripe session: %w", err)
	}
	return Session{ID: sess.ID, URL: sess.URL}, nil
}

func (s *Stripe) ExpireSession(ctx context.Context, sessionID string) (string, error) {
	sess, err := s.client.V1CheckoutSessions.Expire(ctx, sessionID, nil)
	if err == nil {
		return string(sess.Status), nil
	}
	// Expire fails if the session isn't open any more: it was paid, or it
	// already expired. Ask Stripe which, because the two need opposite
	// handling (keep the keys vs. release them).
	sess, rerr := s.client.V1CheckoutSessions.Retrieve(ctx, sessionID, nil)
	if rerr != nil {
		return "", fmt.Errorf("expire stripe session: %w (retrieve: %v)", err, rerr)
	}
	if sess.Status == stripe.CheckoutSessionStatusOpen {
		return "", fmt.Errorf("expire stripe session: %w", err)
	}
	return string(sess.Status), nil
}
