// Package product serves the product page: one SKU, the sellers competing
// to sell it (offers), its other editions, and its price history.
//
// A product is WHAT is sold (stored once); an offer is WHO sells it, at
// what price, with what stock. This page is where that split pays off:
// one page compares every seller.
package product

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Syferis-rm/eneba-interview/backend/internal/pricing"
)

// ErrNotFound means no product has this slug.
var ErrNotFound = errors.New("product not found")

type Detail struct {
	ID          int64      `json:"id"`
	Slug        string     `json:"slug"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	CoverURL    *string    `json:"cover_url"`
	Kind        string     `json:"kind"`
	Platform    Ref        `json:"platform"`
	Region      Region     `json:"region"`
	MSRPCents   *int       `json:"msrp_cents"`
	ReleaseDate *time.Time `json:"release_date"`

	// Same definition as the store card: the lowest price among active
	// offers with a key in stock. Null = sold out everywhere.
	MinPriceCents   *int `json:"min_price_cents"`
	DiscountPercent *int `json:"discount_percent"`
	OfferCount      int  `json:"offer_count"` // in-stock offers

	// Every SKU of the same game (this one included, marked Current), for
	// the "other editions" switcher: same game, other platform/region.
	Editions []Edition `json:"editions"`
}

type Ref struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type Region struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
	// "Can be activated in Europe only." Shown next to the price, because
	// a key for the wrong region is the classic key-store disappointment.
	ActivationNote string `json:"activation_note"`
}

type Edition struct {
	Slug          string `json:"slug"`
	Platform      Ref    `json:"platform"`
	Region        Ref    `json:"region"`
	MinPriceCents *int   `json:"min_price_cents"`
	Current       bool   `json:"current"`
}

// bestPrice is the shared "what would a buyer pay right now" subquery:
// active offers that have at least one available key. Stock is always
// derived from keys, never stored as a counter.
const bestPrice = `
	SELECT min(o.price_cents) AS min_price, count(*) AS offer_count
	FROM offers o
	WHERE o.product_id = p.id AND o.is_active
	  AND EXISTS (SELECT 1 FROM digital_keys k WHERE k.offer_id = o.id AND k.status = 'available')`

func Get(ctx context.Context, db *pgxpool.Pool, slug string) (Detail, error) {
	var d Detail
	var gameGroup string
	err := db.QueryRow(ctx, `
		SELECT p.id, p.slug, p.title, p.description, p.cover_url, p.kind,
		       pl.slug, pl.name, r.slug, r.name, r.activation_note,
		       p.msrp_cents, p.release_date, p.game_group,
		       best.min_price, best.offer_count
		FROM products p
		JOIN platforms pl ON pl.id = p.platform_id
		JOIN regions r ON r.id = p.region_id
		CROSS JOIN LATERAL (`+bestPrice+`) best
		WHERE p.slug = $1`, slug,
	).Scan(&d.ID, &d.Slug, &d.Title, &d.Description, &d.CoverURL, &d.Kind,
		&d.Platform.Slug, &d.Platform.Name, &d.Region.Slug, &d.Region.Name, &d.Region.ActivationNote,
		&d.MSRPCents, &d.ReleaseDate, &gameGroup,
		&d.MinPriceCents, &d.OfferCount)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, ErrNotFound
	}
	if err != nil {
		return d, fmt.Errorf("get product %s: %w", slug, err)
	}
	d.DiscountPercent = pricing.DiscountPercent(d.MinPriceCents, d.MSRPCents)

	// Editions: ordered by platform then region id, which is the seed's
	// display order (Steam first, Global first), so the switcher is stable.
	rows, err := db.Query(ctx, `
		SELECT p.slug, pl.slug, pl.name, r.slug, r.name, best.min_price
		FROM products p
		JOIN platforms pl ON pl.id = p.platform_id
		JOIN regions r ON r.id = p.region_id
		CROSS JOIN LATERAL (`+bestPrice+`) best
		WHERE p.game_group = $1
		ORDER BY pl.id, r.id`, gameGroup)
	if err != nil {
		return d, fmt.Errorf("list editions: %w", err)
	}
	d.Editions, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Edition, error) {
		var e Edition
		err := row.Scan(&e.Slug, &e.Platform.Slug, &e.Platform.Name, &e.Region.Slug, &e.Region.Name, &e.MinPriceCents)
		e.Current = e.Slug == d.Slug
		return e, err
	})
	if err != nil {
		return d, fmt.Errorf("scan editions: %w", err)
	}
	return d, nil
}

// productID resolves a slug for the sub-resources (offers, history), so
// an unknown slug is a 404 rather than an empty list.
func productID(ctx context.Context, db *pgxpool.Pool, slug string) (int64, error) {
	var id int64
	err := db.QueryRow(ctx, `SELECT id FROM products WHERE slug = $1`, slug).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("find product %s: %w", slug, err)
	}
	return id, nil
}
