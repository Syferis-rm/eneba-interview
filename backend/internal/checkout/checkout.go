// Package checkout turns a cart into a paid order with delivered keys:
//
//	POST /checkout  → reserve keys + pending order → Stripe Checkout URL
//	Stripe webhook  → paid: keys sold, order fulfilled
//	                → expired / cancelled: keys released, order expired
//
// The invariant everything here protects: a key is never sold twice, and
// a paid order always gets its keys. See docs/ARCHITECTURE.md §7.
package checkout

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	// How long keys stay reserved for a shopper on the payment page.
	ReservationTTL = 40 * time.Minute
	// The Stripe session closes this long BEFORE the reservation ends, so
	// nobody can pay for keys that are about to go back on sale. (Stripe
	// requires sessions to live at least 30 minutes, hence 40 − 5 = 35.)
	SessionMargin = 5 * time.Minute
)

var (
	ErrEmptyCart   = errors.New("cart is empty")
	ErrNotFound    = errors.New("order not found")
	ErrAlreadyPaid = errors.New("order is already paid")
)

// Shortage is one cart line checkout couldn't reserve.
type Shortage struct {
	OfferID   int64  `json:"offer_id"`
	Title     string `json:"title"`
	Requested int    `json:"requested"`
	Available int    `json:"available"`
}

// ShortError means some lines don't have enough keys (or their offer was
// paused). Nothing was reserved; the handler answers 409 with the list.
type ShortError struct{ Items []Shortage }

func (e ShortError) Error() string {
	titles := make([]string, len(e.Items))
	for i, s := range e.Items {
		titles[i] = s.Title
	}
	return "not enough keys for: " + strings.Join(titles, ", ")
}

type Result struct {
	OrderID     string `json:"order_id"`
	CheckoutURL string `json:"checkout_url"`
}

// line is a cart line with everything the order snapshot needs, read
// inside the checkout transaction.
type line struct {
	offerID      int64
	quantity     int
	price        int
	active       bool
	productID    int64
	productTitle string
	productSlug  string
	sellerName   string
	keyIDs       []int64
}

// Start runs POST /checkout for one user.
//
// The database work (steps 1–3) is one transaction; the Stripe call comes
// after it commits. Holding row locks open across a network call to
// Stripe would block other buyers for as long as Stripe takes to answer.
func Start(ctx context.Context, db *pgxpool.Pool, pay Payments, userID, frontendURL string) (Result, error) {
	// 1. A shopper who went back from the Stripe page and clicks checkout
	// again still holds keys in their earlier order. Give those back
	// first, or they'd be told their own reservation is "out of stock".
	cancelOpenOrders(ctx, db, pay, userID)

	// 2–3. Reserve keys and write the pending order.
	orderID, lines, expiresAt, err := reserve(ctx, db, userID)
	if err != nil {
		return Result{}, err
	}

	// 4. Stripe. Prices sent are the ones just read from the database
	// inside the transaction, never anything the client said.
	req := SessionRequest{
		OrderID:    orderID,
		ExpiresAt:  expiresAt.Add(-SessionMargin),
		SuccessURL: frontendURL + "/checkout/success?order=" + orderID,
		CancelURL:  frontendURL + "/checkout/cancel?order=" + orderID,
	}
	for _, l := range lines {
		req.Items = append(req.Items, LineItem{
			Name:           l.productTitle + " (sold by " + l.sellerName + ")",
			UnitPriceCents: l.price,
			Quantity:       l.quantity,
		})
	}
	sess, err := pay.CreateSession(ctx, req)
	if err != nil {
		// No payment page exists, so nobody can pay: give the keys back now
		// instead of leaving them stuck until the reservation runs out.
		if rerr := releaseOrder(context.WithoutCancel(ctx), db, orderID, "failed"); rerr != nil {
			slog.Error("release keys after stripe error", "order", orderID, "err", rerr)
		}
		return Result{}, err
	}

	tag, err := db.Exec(ctx, `
		UPDATE orders SET stripe_session_id = $2
		WHERE id = $1 AND status = 'pending'`, orderID, sess.ID)
	if err != nil {
		return Result{}, fmt.Errorf("save stripe session: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return Result{}, fmt.Errorf("save stripe session: order %s is no longer pending", orderID)
	}
	return Result{OrderID: orderID, CheckoutURL: sess.URL}, nil
}

func reserve(ctx context.Context, db *pgxpool.Pool, userID string) (orderID string, lines []line, expiresAt time.Time, err error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return "", nil, time.Time{}, fmt.Errorf("begin checkout: %w", err)
	}
	defer tx.Rollback(ctx) // no-op after Commit

	// Lock this user's cart row. Two checkouts of the same cart (double
	// click, two tabs) now run one after the other instead of both
	// reserving keys. Other users' checkouts don't touch this row.
	var cartID int64
	err = tx.QueryRow(ctx, `SELECT id FROM carts WHERE user_id = $1 FOR UPDATE`, userID).Scan(&cartID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, time.Time{}, ErrEmptyCart
	}
	if err != nil {
		return "", nil, time.Time{}, fmt.Errorf("lock cart: %w", err)
	}

	// Current prices and offer state, read under the same transaction as
	// the reservation. The cart's stored price is never used to charge.
	rows, err := tx.Query(ctx, `
		SELECT ci.offer_id, ci.quantity, o.price_cents, o.is_active,
		       p.id, p.title, p.slug, s.name
		FROM cart_items ci
		JOIN offers o ON o.id = ci.offer_id
		JOIN products p ON p.id = o.product_id
		JOIN sellers s ON s.id = o.seller_id
		WHERE ci.cart_id = $1
		ORDER BY ci.offer_id`, cartID)
	if err != nil {
		return "", nil, time.Time{}, fmt.Errorf("load cart: %w", err)
	}
	lines, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (line, error) {
		var l line
		err := r.Scan(&l.offerID, &l.quantity, &l.price, &l.active,
			&l.productID, &l.productTitle, &l.productSlug, &l.sellerName)
		return l, err
	})
	if err != nil {
		return "", nil, time.Time{}, fmt.Errorf("load cart: %w", err)
	}
	if len(lines) == 0 {
		return "", nil, time.Time{}, ErrEmptyCart
	}

	// Pick and lock specific keys for every line.
	var short []Shortage
	total := 0
	for i := range lines {
		l := &lines[i]
		if !l.active {
			short = append(short, Shortage{l.offerID, l.productTitle, l.quantity, 0})
			continue
		}
		// FOR UPDATE locks the chosen key rows until we commit: that is what
		// stops two buyers holding the same key (TestNoKeySoldTwice fails
		// without it). SKIP LOCKED is about speed, not correctness: plain
		// FOR UPDATE would make a concurrent checkout wait for ours to
		// finish; SKIP LOCKED makes it take the next free keys instead, so
		// a popular offer's buyers don't queue behind each other.
		rows, err := tx.Query(ctx, `
			SELECT id FROM digital_keys
			WHERE offer_id = $1 AND status = 'available'
			ORDER BY id
			LIMIT $2
			FOR UPDATE SKIP LOCKED`, l.offerID, l.quantity)
		if err != nil {
			return "", nil, time.Time{}, fmt.Errorf("lock keys: %w", err)
		}
		l.keyIDs, err = pgx.CollectRows(rows, pgx.RowTo[int64])
		if err != nil {
			return "", nil, time.Time{}, fmt.Errorf("lock keys: %w", err)
		}
		if len(l.keyIDs) < l.quantity {
			short = append(short, Shortage{l.offerID, l.productTitle, l.quantity, len(l.keyIDs)})
		}
		total += l.price * l.quantity
	}
	if len(short) > 0 {
		// All or nothing: returning rolls back, which also drops the locks.
		return "", nil, time.Time{}, ShortError{Items: short}
	}

	err = tx.QueryRow(ctx, `
		INSERT INTO orders (user_id, status, total_cents, expires_at)
		VALUES ($1, 'pending', $2, now() + make_interval(secs => $3))
		RETURNING id, expires_at`,
		userID, total, ReservationTTL.Seconds()).Scan(&orderID, &expiresAt)
	if err != nil {
		return "", nil, time.Time{}, fmt.Errorf("create order: %w", err)
	}

	for _, l := range lines {
		// The key rows are locked by us, so they're still available; the
		// status check and row count are the belt-and-braces version of
		// that promise (every key transition is conditional, see CLAUDE.md).
		tag, err := tx.Exec(ctx, `
			UPDATE digital_keys
			SET status = 'reserved', order_id = $1, reserved_until = $2
			WHERE id = ANY($3) AND status = 'available'`, orderID, expiresAt, l.keyIDs)
		if err != nil {
			return "", nil, time.Time{}, fmt.Errorf("reserve keys: %w", err)
		}
		if int(tag.RowsAffected()) != len(l.keyIDs) {
			return "", nil, time.Time{}, fmt.Errorf("reserve keys: %d of %d keys changed", tag.RowsAffected(), len(l.keyIDs))
		}

		// Snapshot of what was bought. Later edits to titles, prices or
		// sellers must not rewrite a customer's order history.
		_, err = tx.Exec(ctx, `
			INSERT INTO order_items (order_id, offer_id, product_id, product_title, product_slug,
			                         seller_name, unit_price_cents, quantity)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			orderID, l.offerID, l.productID, l.productTitle, l.productSlug, l.sellerName, l.price, l.quantity)
		if err != nil {
			return "", nil, time.Time{}, fmt.Errorf("save order item: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return "", nil, time.Time{}, fmt.Errorf("commit checkout: %w", err)
	}
	return orderID, lines, expiresAt, nil
}

// ReleaseExpired gives back the keys of every pending order whose
// reservation has run out, and marks those orders expired.
//
// Normally Stripe's checkout.session.expired webhook does this. This is
// the fallback for when it never arrives (webhook misconfigured, or local
// dev without `stripe listen`); without it those keys would show as out
// of stock forever. It is safe because the Stripe session closed
// SessionMargin earlier, so these orders can no longer be paid.
func ReleaseExpired(ctx context.Context, db *pgxpool.Pool) error {
	// One statement, so an order and its keys change together.
	_, err := db.Exec(ctx, `
		WITH stale AS (
			UPDATE orders SET status = 'expired'
			WHERE status = 'pending' AND expires_at < now()
			RETURNING id
		)
		UPDATE digital_keys k
		SET status = 'available', order_id = NULL, reserved_until = NULL
		FROM stale
		WHERE k.order_id = stale.id AND k.status = 'reserved'`)
	if err != nil {
		return fmt.Errorf("release expired reservations: %w", err)
	}
	return nil
}

// RunSweeper calls ReleaseExpired every interval until ctx is cancelled.
// Running it in the API process keeps deployment to one service; running
// it on several instances at once is harmless, since the statement only
// touches orders that are still pending.
func RunSweeper(ctx context.Context, db *pgxpool.Pool, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := ReleaseExpired(ctx, db); err != nil && ctx.Err() == nil {
				slog.Error("sweep expired reservations", "err", err)
			}
		}
	}
}

// releaseOrder moves a pending order to toStatus (expired or failed) and
// puts its keys back on sale. It does nothing if the order isn't pending
// any more, which makes it safe to call from several places that may race
// (cancel button, expiry webhook, failed Stripe call).
func releaseOrder(ctx context.Context, db *pgxpool.Pool, orderID, toStatus string) error {
	tx, err := db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin release: %w", err)
	}
	defer tx.Rollback(ctx)
	if _, err := releaseInTx(ctx, tx, orderID, toStatus); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func releaseInTx(ctx context.Context, tx pgx.Tx, orderID, toStatus string) (bool, error) {
	tag, err := tx.Exec(ctx, `
		UPDATE orders SET status = $2
		WHERE id = $1 AND status = 'pending'`, orderID, toStatus)
	if err != nil {
		return false, fmt.Errorf("release order: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil // already fulfilled, expired or failed
	}
	_, err = tx.Exec(ctx, `
		UPDATE digital_keys
		SET status = 'available', order_id = NULL, reserved_until = NULL
		WHERE order_id = $1 AND status = 'reserved'`, orderID)
	if err != nil {
		return false, fmt.Errorf("release keys: %w", err)
	}
	return true, nil
}

// Cancel is the "I changed my mind" path, called from the page Stripe's
// cancel link returns to. It closes the Stripe session first, and only
// releases the keys once Stripe confirms the session can't be paid.
// Cancelling an order that's already expired or failed is a no-op.
func Cancel(ctx context.Context, db *pgxpool.Pool, pay Payments, userID, orderID string) error {
	if !validUUID(orderID) {
		return ErrNotFound
	}
	var status string
	var sessionID *string
	err := db.QueryRow(ctx, `
		SELECT status, stripe_session_id FROM orders
		WHERE id = $1 AND user_id = $2`, orderID, userID).Scan(&status, &sessionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound // also for someone else's order: don't reveal it exists
	}
	if err != nil {
		return fmt.Errorf("load order: %w", err)
	}
	switch status {
	case "fulfilled":
		return ErrAlreadyPaid
	case "expired", "failed":
		return nil
	}

	if sessionID != nil {
		final, err := pay.ExpireSession(ctx, *sessionID)
		if err != nil {
			return err
		}
		if final == SessionComplete {
			// They paid in another tab a moment ago. The completed webhook
			// will deliver the keys; releasing them now would sell them twice.
			return ErrAlreadyPaid
		}
	}
	return releaseOrder(ctx, db, orderID, "expired")
}

// cancelOpenOrders cancels the user's other pending orders before a new
// checkout. Failures are only logged: the worst case is that the old
// reservation holds its keys until it expires.
func cancelOpenOrders(ctx context.Context, db *pgxpool.Pool, pay Payments, userID string) {
	rows, err := db.Query(ctx, `SELECT id FROM orders WHERE user_id = $1 AND status = 'pending'`, userID)
	if err != nil {
		slog.Error("list pending orders", "err", err)
		return
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		slog.Error("list pending orders", "err", err)
		return
	}
	for _, id := range ids {
		if err := Cancel(ctx, db, pay, userID, id); err != nil && !errors.Is(err, ErrAlreadyPaid) {
			slog.Error("cancel previous order", "order", id, "err", err)
		}
	}
}

// validUUID stops malformed ids before they reach Postgres, where they'd
// be a 500 (invalid input syntax) instead of a 404.
func validUUID(s string) bool {
	var u pgtype.UUID
	return u.Scan(s) == nil
}
