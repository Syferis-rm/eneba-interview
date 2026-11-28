// Package orders is the read side of orders: history and the order page
// with its keys. Every status change lives in the checkout package.
package orders

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("order not found")

type Summary struct {
	ID         string     `json:"id"`
	Status     string     `json:"status"`
	TotalCents int        `json:"total_cents"`
	Currency   string     `json:"currency"`
	CreatedAt  time.Time  `json:"created_at"`
	PaidAt     *time.Time `json:"paid_at"`
	ItemCount  int        `json:"item_count"`
	Titles     []string   `json:"titles"`
}

type Order struct {
	Summary
	Items []Item `json:"items"`
}

type Item struct {
	OfferID        int64  `json:"offer_id"`
	ProductTitle   string `json:"product_title"`
	ProductSlug    string `json:"product_slug"`
	SellerName     string `json:"seller_name"`
	UnitPriceCents int    `json:"unit_price_cents"`
	Quantity       int    `json:"quantity"`
	// Only filled when the order is fulfilled. A pending order's reserved
	// keys are never shown: they aren't paid for yet.
	Keys []Key `json:"keys"`
}

type Key struct {
	ID   int64  `json:"id"`
	Code string `json:"code"`
}

// List returns the user's orders, newest first. Every status is listed,
// so a cancelled or expired attempt doesn't silently vanish.
func List(ctx context.Context, db *pgxpool.Pool, userID string) ([]Summary, error) {
	rows, err := db.Query(ctx, `
		SELECT o.id, o.status, o.total_cents, o.currency, o.created_at, o.paid_at,
		       coalesce(sum(oi.quantity), 0),
		       coalesce(array_agg(oi.product_title ORDER BY oi.id) FILTER (WHERE oi.id IS NOT NULL), '{}')
		FROM orders o
		LEFT JOIN order_items oi ON oi.order_id = o.id
		WHERE o.user_id = $1
		GROUP BY o.id
		ORDER BY o.created_at DESC, o.id
		LIMIT 100`, userID)
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Summary, error) {
		var s Summary
		err := r.Scan(&s.ID, &s.Status, &s.TotalCents, &s.Currency, &s.CreatedAt, &s.PaidAt, &s.ItemCount, &s.Titles)
		return s, err
	})
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	return out, nil
}

// Get returns one order of this user. Someone else's order is
// ErrNotFound, exactly like a missing one, so ids can't be probed.
func Get(ctx context.Context, db *pgxpool.Pool, userID, orderID string) (Order, error) {
	var u pgtype.UUID
	if u.Scan(orderID) != nil {
		return Order{}, ErrNotFound
	}

	var o Order
	err := db.QueryRow(ctx, `
		SELECT id, status, total_cents, currency, created_at, paid_at
		FROM orders WHERE id = $1 AND user_id = $2`, orderID, userID).
		Scan(&o.ID, &o.Status, &o.TotalCents, &o.Currency, &o.CreatedAt, &o.PaidAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, ErrNotFound
	}
	if err != nil {
		return Order{}, fmt.Errorf("get order: %w", err)
	}

	rows, err := db.Query(ctx, `
		SELECT offer_id, product_title, product_slug, seller_name, unit_price_cents, quantity
		FROM order_items WHERE order_id = $1 ORDER BY id`, orderID)
	if err != nil {
		return Order{}, fmt.Errorf("get order items: %w", err)
	}
	o.Items, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Item, error) {
		it := Item{Keys: []Key{}}
		err := r.Scan(&it.OfferID, &it.ProductTitle, &it.ProductSlug, &it.SellerName, &it.UnitPriceCents, &it.Quantity)
		return it, err
	})
	if err != nil {
		return Order{}, fmt.Errorf("get order items: %w", err)
	}
	o.Titles = make([]string, len(o.Items))
	for i, it := range o.Items {
		o.Titles[i] = it.ProductTitle
		o.ItemCount += it.Quantity
	}

	if o.Status != "fulfilled" {
		return o, nil
	}
	// Keys belong to the order through digital_keys.order_id; the offer
	// tells us which line each one goes under.
	rows, err = db.Query(ctx, `
		SELECT offer_id, id, code FROM digital_keys
		WHERE order_id = $1 AND status = 'sold'
		ORDER BY id`, orderID)
	if err != nil {
		return Order{}, fmt.Errorf("get order keys: %w", err)
	}
	defer rows.Close()
	byOffer := map[int64]int{}
	for i, it := range o.Items {
		byOffer[it.OfferID] = i
	}
	for rows.Next() {
		var offerID int64
		var k Key
		if err := rows.Scan(&offerID, &k.ID, &k.Code); err != nil {
			return Order{}, fmt.Errorf("scan key: %w", err)
		}
		if i, ok := byOffer[offerID]; ok {
			o.Items[i].Keys = append(o.Items[i].Keys, k)
		}
	}
	if err := rows.Err(); err != nil {
		return Order{}, fmt.Errorf("get order keys: %w", err)
	}
	return o, nil
}
