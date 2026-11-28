package checkout

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stripe/stripe-go/v87"
)

// The Stripe events we act on. Cards pay synchronously ("completed" with
// payment_status=paid); the async_* events cover methods like SEPA debit
// that settle later, so enabling one in the Stripe dashboard can't strand
// a paid order.
const (
	evCompleted    = "checkout.session.completed"
	evAsyncSuccess = "checkout.session.async_payment_succeeded"
	evExpired      = "checkout.session.expired"
	evAsyncFailed  = "checkout.session.async_payment_failed"
)

// HandleEvent applies one verified Stripe event.
//
// Idempotency: the event id is inserted into stripe_events in the SAME
// transaction as the work it triggers. Stripe delivers at least once and
// retries on any non-2xx, so:
//   - a duplicate delivery hits the primary key and changes nothing;
//   - if the work fails, the insert rolls back with it, we answer 500, and
//     Stripe's retry gets a clean second attempt.
//
// Recording the id first in its own transaction would lose the order
// forever if the work then failed: the retry would look like a duplicate.
func HandleEvent(ctx context.Context, db *pgxpool.Pool, event stripe.Event) error {
	switch string(event.Type) {
	case evCompleted, evAsyncSuccess, evExpired, evAsyncFailed:
	default:
		return nil // not ours; don't even record it
	}
	var sess stripe.CheckoutSession
	if event.Data == nil || json.Unmarshal(event.Data.Raw, &sess) != nil {
		return fmt.Errorf("event %s: data is not a checkout session", event.ID)
	}

	tx, err := db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin webhook: %w", err)
	}
	defer tx.Rollback(ctx)

	// A concurrent duplicate blocks here on the primary key until the first
	// delivery commits, then sees the conflict and becomes a no-op.
	tag, err := tx.Exec(ctx, `
		INSERT INTO stripe_events (event_id, type) VALUES ($1, $2)
		ON CONFLICT (event_id) DO NOTHING`, event.ID, string(event.Type))
	if err != nil {
		return fmt.Errorf("record event: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil // already processed
	}

	orderID := sess.ClientReferenceID
	if !validUUID(orderID) {
		// A session our checkout didn't create (same Stripe account used by
		// something else, or a test event from the dashboard). Record it so
		// it isn't retried, and move on.
		slog.Warn("stripe session without our order id", "event", event.ID, "session", sess.ID)
		return tx.Commit(ctx)
	}

	switch string(event.Type) {
	case evCompleted, evAsyncSuccess:
		if sess.PaymentStatus != stripe.CheckoutSessionPaymentStatusPaid {
			// Async method: the money isn't there yet. async_payment_succeeded
			// (or _failed) follows; until then the keys stay reserved.
			break
		}
		if err := fulfill(ctx, tx, orderID, sess); err != nil {
			return err
		}
	case evExpired:
		if _, err := releaseInTx(ctx, tx, orderID, "expired"); err != nil {
			return err
		}
	case evAsyncFailed:
		if _, err := releaseInTx(ctx, tx, orderID, "failed"); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// fulfill marks a paid order fulfilled and sells its reserved keys.
func fulfill(ctx context.Context, tx pgx.Tx, orderID string, sess stripe.CheckoutSession) error {
	var status, userID string
	var total, keyCount int
	// FOR UPDATE: a cancel or expiry running at the same moment waits for
	// us (or we for it), so the order can't be both released and sold.
	err := tx.QueryRow(ctx, `
		SELECT o.status, o.user_id, o.total_cents,
		       (SELECT coalesce(sum(quantity), 0) FROM order_items WHERE order_id = o.id)
		FROM orders o WHERE o.id = $1
		FOR UPDATE`, orderID).Scan(&status, &userID, &total, &keyCount)
	if errors.Is(err, pgx.ErrNoRows) {
		slog.Warn("paid session for unknown order", "order", orderID, "session", sess.ID)
		return nil
	}
	if err != nil {
		return fmt.Errorf("load order: %w", err)
	}

	if status != "pending" {
		if status != "fulfilled" {
			// Paid after we released the keys. The session closes before the
			// reservation ends, so this shouldn't happen; if it does, it
			// needs a human (refund), not a silent re-sale. Out of scope:
			// see "no recovery for late payments" in ARCHITECTURE.md.
			slog.Error("payment for an order that is no longer pending",
				"order", orderID, "status", status, "session", sess.ID)
		}
		return nil
	}
	// Stripe charged what we sent, but check anyway: delivering keys for
	// the wrong amount would be a silent loss.
	if sess.AmountTotal != int64(total) || sess.Currency != stripe.CurrencyEUR {
		slog.Error("paid amount does not match order",
			"order", orderID, "paid", sess.AmountTotal, "currency", sess.Currency, "expected", total)
		return nil
	}

	tag, err := tx.Exec(ctx, `
		UPDATE orders
		SET status = 'fulfilled', paid_at = now(), stripe_session_id = $2
		WHERE id = $1 AND status = 'pending'`, orderID, sess.ID)
	if err != nil {
		return fmt.Errorf("fulfill order: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return fmt.Errorf("fulfill order %s: not pending", orderID)
	}

	tag, err = tx.Exec(ctx, `
		UPDATE digital_keys
		SET status = 'sold', sold_at = now(), reserved_until = NULL
		WHERE order_id = $1 AND status = 'reserved'`, orderID)
	if err != nil {
		return fmt.Errorf("sell keys: %w", err)
	}
	if int(tag.RowsAffected()) != keyCount {
		// Returning an error rolls everything back (order stays pending,
		// event unrecorded) and makes Stripe retry, rather than marking an
		// order fulfilled with keys missing.
		return fmt.Errorf("sell keys for order %s: %d reserved, want %d", orderID, tag.RowsAffected(), keyCount)
	}

	// The seller's public "sales" number on the product page.
	_, err = tx.Exec(ctx, `
		UPDATE sellers s SET sales_count = s.sales_count + x.qty
		FROM (
			SELECT o.seller_id, sum(oi.quantity) AS qty
			FROM order_items oi JOIN offers o ON o.id = oi.offer_id
			WHERE oi.order_id = $1
			GROUP BY o.seller_id
		) x
		WHERE s.id = x.seller_id`, orderID)
	if err != nil {
		return fmt.Errorf("update seller sales: %w", err)
	}

	// Bought, so out of the cart. Only these offers: anything the shopper
	// added after starting checkout stays.
	_, err = tx.Exec(ctx, `
		DELETE FROM cart_items ci
		USING carts c
		WHERE ci.cart_id = c.id AND c.user_id = $2
		  AND ci.offer_id IN (SELECT offer_id FROM order_items WHERE order_id = $1)`, orderID, userID)
	if err != nil {
		return fmt.Errorf("clear cart: %w", err)
	}
	return nil
}
