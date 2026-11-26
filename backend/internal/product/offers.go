package product

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Offer sorts. Each one is the order a shopper means by it: cheapest
// first, best-rated first, most experienced seller first.
const (
	SortPrice  = "price"
	SortRating = "rating"
	SortSales  = "sales"
)

// SortOption is sent with every offers response, so the sort dropdown's
// options and labels come from the backend like the store's.
type SortOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

var SortOptions = []SortOption{
	{SortPrice, "Lowest price"},
	{SortRating, "Best rated seller"},
	{SortSales, "Most sales"},
}

type Offer struct {
	ID         int64  `json:"id"`
	Seller     Seller `json:"seller"`
	PriceCents int    `json:"price_cents"`
	// Available keys, counted live. Reserved keys (someone is mid-checkout)
	// don't count, so two buyers can't both see "1 in stock" for one key.
	Stock int `json:"stock"`
	// The lowest-priced offer you can buy right now. Exactly one offer has
	// it (none if everything is sold out); it becomes the page's main CTA.
	IsBest bool `json:"is_best"`
}

type Seller struct {
	ID         int       `json:"id"`
	Name       string    `json:"name"`
	Rating     float64   `json:"rating"`
	SalesCount int       `json:"sales_count"`
	JoinedAt   time.Time `json:"joined_at"`
}

type OfferParams struct {
	Sort        string
	InStockOnly bool
}

// ValidSort reports whether s is a known offer sort.
func ValidSort(s string) bool {
	return slices.ContainsFunc(SortOptions, func(o SortOption) bool { return o.Value == s })
}

// ListOffers returns the active offers for a product.
//
// Inactive offers (paused by the seller) are never shown. Sold-out offers
// are shown, but always after every buyable offer whatever the sort, so
// the top of the list is always something you can actually buy.
func ListOffers(ctx context.Context, db *pgxpool.Pool, slug string, p OfferParams) ([]Offer, error) {
	id, err := productID(ctx, db, slug)
	if err != nil {
		return nil, err
	}

	// Fixed fragments picked by a switch; no user input is concatenated.
	// Every order ends in price then id, so ties are deterministic.
	var order string
	switch p.Sort {
	case SortRating:
		order = "rating DESC, sales_count DESC, price_cents, id"
	case SortSales:
		order = "sales_count DESC, price_cents, id"
	default:
		order = "price_cents, rating DESC, id"
	}

	// candidates: every active offer with its live stock. The LATERAL count
	// uses the partial index on available keys, and runs in the same query
	// as the offers, so price and stock come from one consistent snapshot.
	//
	// best: chosen from ALL in-stock candidates by price (then rating), not
	// from the filtered or re-sorted list, so the "best price" badge stays
	// on the same offer whichever way the table is sorted.
	rows, err := db.Query(ctx, `
		WITH candidates AS (
			SELECT o.id, s.id AS seller_id, s.name, s.rating::float8 AS rating, s.sales_count,
			       s.joined_at, o.price_cents, st.stock
			FROM offers o
			JOIN sellers s ON s.id = o.seller_id
			CROSS JOIN LATERAL (
				SELECT count(*)::int AS stock FROM digital_keys k
				WHERE k.offer_id = o.id AND k.status = 'available'
			) st
			WHERE o.product_id = $1 AND o.is_active
		),
		best AS (
			SELECT id FROM candidates WHERE stock > 0
			ORDER BY price_cents, rating DESC, id
			LIMIT 1
		)
		SELECT id, seller_id, name, rating, sales_count, joined_at, price_cents, stock,
		       id = (SELECT id FROM best) AS is_best
		FROM candidates
		WHERE NOT $2 OR stock > 0
		ORDER BY stock > 0 DESC, `+order, id, p.InStockOnly)
	if err != nil {
		return nil, fmt.Errorf("list offers: %w", err)
	}
	offers, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Offer, error) {
		var o Offer
		var isBest *bool // NULL when nothing is in stock (best is empty)
		err := row.Scan(&o.ID, &o.Seller.ID, &o.Seller.Name, &o.Seller.Rating, &o.Seller.SalesCount,
			&o.Seller.JoinedAt, &o.PriceCents, &o.Stock, &isBest)
		o.IsBest = isBest != nil && *isBest
		return o, err
	})
	if err != nil {
		return nil, fmt.Errorf("scan offers: %w", err)
	}
	return offers, nil
}
