package catalog

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Facets is everything the store's filter sidebar and sort dropdown need,
// so the frontend hardcodes no platform, region, kind or sort lists.
//
// Counts are over the whole catalog, not the current filtered result.
// Per-filter counts ("Xbox (3) given your search") need one count query
// per facet group; that's a reasonable next step, not needed for the demo.
type Facets struct {
	Platforms []FacetValue `json:"platforms"`
	Regions   []FacetValue `json:"regions"`
	Kinds     []FacetValue `json:"kinds"`
	Sorts     []Option     `json:"sorts"`
	// Range of buyable prices (lowest in-stock offer per product), for the
	// price inputs' placeholders. Null when nothing is in stock.
	Price *PriceRange `json:"price"`
}

type FacetValue struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

type PriceRange struct {
	MinCents int `json:"min_cents"`
	MaxCents int `json:"max_cents"`
}

func GetFacets(ctx context.Context, db *pgxpool.Pool) (Facets, error) {
	f := Facets{Sorts: sortOptions}
	var err error

	// LEFT JOIN so a platform with no products still shows (count 0);
	// ordered by id, which is the seed's intended display order.
	if f.Platforms, err = facetQuery(ctx, db, `
		SELECT pl.slug, pl.name, count(p.id)::int
		FROM platforms pl LEFT JOIN products p ON p.platform_id = pl.id
		GROUP BY pl.id ORDER BY pl.id`); err != nil {
		return f, fmt.Errorf("platform facets: %w", err)
	}
	if f.Regions, err = facetQuery(ctx, db, `
		SELECT r.slug, r.name, count(p.id)::int
		FROM regions r LEFT JOIN products p ON p.region_id = r.id
		GROUP BY r.id ORDER BY r.id`); err != nil {
		return f, fmt.Errorf("region facets: %w", err)
	}

	// Kinds are a fixed list (a CHECK constraint, not a table), so labels
	// come from Go and only the counts from SQL.
	counts := map[string]int{}
	rows, err := db.Query(ctx, `SELECT kind, count(*)::int FROM products GROUP BY kind`)
	if err != nil {
		return f, fmt.Errorf("kind facets: %w", err)
	}
	var kind string
	var n int
	if _, err := pgx.ForEachRow(rows, []any{&kind, &n}, func() error {
		counts[kind] = n
		return nil
	}); err != nil {
		return f, fmt.Errorf("kind facets: %w", err)
	}
	for _, k := range kindOptions {
		f.Kinds = append(f.Kinds, FacetValue{Value: k.Value, Label: k.Label, Count: counts[k.Value]})
	}

	// Same definition of "buyable price" as the list query's best lateral.
	var lo, hi *int
	if err := db.QueryRow(ctx, `
		SELECT min(min_price), max(min_price)
		FROM (
			SELECT min(o.price_cents) AS min_price
			FROM offers o
			WHERE o.is_active
			  AND EXISTS (SELECT 1 FROM digital_keys k WHERE k.offer_id = o.id AND k.status = 'available')
			GROUP BY o.product_id
		) per_product`,
	).Scan(&lo, &hi); err != nil {
		return f, fmt.Errorf("price facet: %w", err)
	}
	if lo != nil && hi != nil {
		f.Price = &PriceRange{MinCents: *lo, MaxCents: *hi}
	}
	return f, nil
}

func facetQuery(ctx context.Context, db *pgxpool.Pool, sql string) ([]FacetValue, error) {
	rows, err := db.Query(ctx, sql)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (FacetValue, error) {
		var v FacetValue
		err := row.Scan(&v.Value, &v.Label, &v.Count)
		return v, err
	})
}
