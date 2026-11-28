// Package cart is the signed-in user's shopping cart.
//
// A cart line points at an offer (one seller's listing), not a product,
// because the buyer chose who to buy from. The cart never stores what to
// charge: every read joins the offer's current price, and checkout
// re-reads it again inside its transaction.
package cart

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// MaxQuantity matches the cart_items CHECK constraint.
const MaxQuantity = 10

var (
	ErrOfferNotFound = errors.New("offer not found")
	ErrInvalidQty    = fmt.Errorf("quantity must be between 1 and %d", MaxQuantity)
)

// StockError means the offer doesn't have enough available keys.
type StockError struct{ Available int }

func (e StockError) Error() string { return fmt.Sprintf("only %d in stock", e.Available) }

type Cart struct {
	Items []Item `json:"items"`
	// Sum of the purchasable lines at current prices. What checkout will
	// charge, unless a price changes in between.
	TotalCents int `json:"total_cents"`
	ItemCount  int `json:"item_count"` // sum of quantities, for the header badge
	// False when any line can't be bought as is (paused offer, or fewer
	// keys left than requested). The cart page disables checkout.
	CanCheckout bool `json:"can_checkout"`
}

type Item struct {
	OfferID        int64 `json:"offer_id"`
	Quantity       int   `json:"quantity"`
	UnitPriceCents int   `json:"unit_price_cents"` // current price
	LineTotalCents int   `json:"line_total_cents"`
	// The seller changed the price since this was added. Checkout charges
	// the current price; the flag lets the cart say so up front.
	PriceChanged bool    `json:"price_changed"`
	Stock        int     `json:"stock"`
	Active       bool    `json:"active"`
	Product      Product `json:"product"`
	Seller       Seller  `json:"seller"`
}

type Product struct {
	ID       int64   `json:"id"`
	Slug     string  `json:"slug"`
	Title    string  `json:"title"`
	CoverURL *string `json:"cover_url"`
	Platform string  `json:"platform"`
	Region   string  `json:"region"`
}

type Seller struct {
	Name   string  `json:"name"`
	Rating float64 `json:"rating"`
}

// Get returns the user's cart; a user who never added anything gets an
// empty one (the carts row is only created on the first add).
func Get(ctx context.Context, db *pgxpool.Pool, userID string) (Cart, error) {
	rows, err := db.Query(ctx, `
		SELECT ci.offer_id, ci.quantity, o.price_cents, ci.added_price_cents,
		       o.is_active,
		       (SELECT count(*) FROM digital_keys k WHERE k.offer_id = o.id AND k.status = 'available'),
		       p.id, p.slug, p.title, p.cover_url, pl.name, r.name,
		       s.name, s.rating::float8
		FROM carts c
		JOIN cart_items ci ON ci.cart_id = c.id
		JOIN offers o ON o.id = ci.offer_id
		JOIN products p ON p.id = o.product_id
		JOIN platforms pl ON pl.id = p.platform_id
		JOIN regions r ON r.id = p.region_id
		JOIN sellers s ON s.id = o.seller_id
		WHERE c.user_id = $1
		ORDER BY ci.added_at, ci.offer_id`, userID)
	if err != nil {
		return Cart{}, fmt.Errorf("load cart: %w", err)
	}
	c := Cart{Items: []Item{}, CanCheckout: true}
	for rows.Next() {
		var it Item
		var addedPrice int
		err := rows.Scan(&it.OfferID, &it.Quantity, &it.UnitPriceCents, &addedPrice,
			&it.Active, &it.Stock,
			&it.Product.ID, &it.Product.Slug, &it.Product.Title, &it.Product.CoverURL,
			&it.Product.Platform, &it.Product.Region,
			&it.Seller.Name, &it.Seller.Rating)
		if err != nil {
			return Cart{}, fmt.Errorf("scan cart item: %w", err)
		}
		it.PriceChanged = addedPrice != it.UnitPriceCents
		it.LineTotalCents = it.UnitPriceCents * it.Quantity
		c.Items = append(c.Items, it)
		c.ItemCount += it.Quantity
		if it.Active && it.Stock >= it.Quantity {
			c.TotalCents += it.LineTotalCents
		} else {
			c.CanCheckout = false
		}
	}
	if err := rows.Err(); err != nil {
		return Cart{}, fmt.Errorf("load cart: %w", err)
	}
	if len(c.Items) == 0 {
		c.CanCheckout = false
	}
	return c, nil
}

// SetQuantity puts quantity keys of an offer in the cart (adding the line
// or replacing its quantity). Setting an absolute number instead of
// "add one" makes the request idempotent: a double click or a retry
// can't turn into two keys.
//
// Stock is checked here as a courtesy, so the shopper hears "only 2 left"
// now rather than at checkout. It is NOT a reservation: someone else can
// still buy those keys first, and checkout checks again under a lock.
func SetQuantity(ctx context.Context, db *pgxpool.Pool, userID string, offerID int64, quantity int) error {
	if quantity < 1 || quantity > MaxQuantity {
		return ErrInvalidQty
	}

	var price, stock int
	err := db.QueryRow(ctx, `
		SELECT o.price_cents,
		       (SELECT count(*) FROM digital_keys k WHERE k.offer_id = o.id AND k.status = 'available')
		FROM offers o
		WHERE o.id = $1 AND o.is_active`, offerID).Scan(&price, &stock)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrOfferNotFound // missing and paused look the same to a shopper
	}
	if err != nil {
		return fmt.Errorf("load offer: %w", err)
	}
	if quantity > stock {
		return StockError{Available: stock}
	}

	// One statement creates the cart on first use and upserts the line.
	// On update, added_price_cents is left alone: it records the price the
	// shopper first saw, which is what "price changed" compares against.
	_, err = db.Exec(ctx, `
		WITH c AS (
			INSERT INTO carts (user_id) VALUES ($1)
			ON CONFLICT (user_id) DO UPDATE SET updated_at = now()
			RETURNING id
		)
		INSERT INTO cart_items (cart_id, offer_id, quantity, added_price_cents)
		SELECT c.id, $2, $3, $4 FROM c
		ON CONFLICT (cart_id, offer_id) DO UPDATE SET quantity = EXCLUDED.quantity`,
		userID, offerID, quantity, price)
	if err != nil {
		return fmt.Errorf("set cart item: %w", err)
	}
	return nil
}

// Remove deletes a line. Removing something that isn't there is not an
// error, so the request is safe to repeat.
func Remove(ctx context.Context, db *pgxpool.Pool, userID string, offerID int64) error {
	_, err := db.Exec(ctx, `
		DELETE FROM cart_items
		WHERE offer_id = $2 AND cart_id = (SELECT id FROM carts WHERE user_id = $1)`,
		userID, offerID)
	if err != nil {
		return fmt.Errorf("remove cart item: %w", err)
	}
	return nil
}
