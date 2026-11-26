// Package catalog lists products for the store page and the header search:
// filters, sorting, pagination and facets. Text matching and ranking come
// from the search package; this package owns the one query they plug into.
package catalog

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Syferis-rm/eneba-interview/backend/internal/pricing"
	"github.com/Syferis-rm/eneba-interview/backend/internal/search"
)

// Item is one product card.
type Item struct {
	ID       int64   `json:"id"`
	Slug     string  `json:"slug"`
	Title    string  `json:"title"`
	CoverURL *string `json:"cover_url"`
	Kind     string  `json:"kind"`
	Platform Ref     `json:"platform"`
	Region   Ref     `json:"region"`
	// Lowest price among active offers that have a key in stock.
	// null = sold out everywhere (the card shows "Out of stock").
	MinPriceCents *int `json:"min_price_cents"`
	MSRPCents     *int `json:"msrp_cents"`
	// Percent saved vs MSRP at MinPriceCents; null when not applicable.
	// Computed here so every client shows the same number.
	DiscountPercent *int `json:"discount_percent"`
	OfferCount      int  `json:"offer_count"` // in-stock offers
}

type Ref struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type Result struct {
	Items []Item `json:"items"`
	Total int    `json:"total"`
	Page  int    `json:"page"`
	Limit int    `json:"limit"`
	Sort  string `json:"sort"`
	// The query as the search engine saw it ("Éldén RING!" → "elden ring").
	Query string `json:"query"`
	// Set only when a text search found nothing and a close game exists.
	DidYouMean *string `json:"did_you_mean"`
}

// args collects positional SQL arguments; add returns the placeholder.
// This keeps placeholder numbers correct however many filters are present.
type args []any

func (a *args) add(v any) string {
	*a = append(*a, v)
	return "$" + strconv.Itoa(len(*a))
}

// query is the SQL for one list request, split so the count query can
// reuse FROM + WHERE without the ORDER BY / LIMIT.
type query struct {
	from, where, orderBy string
	args                 args
}

// cardColumns and cardFrom are the product-card part of every list query
// (store, search, homepage rails), so a card always has the same fields
// and the same price definition wherever it appears. scanItem reads
// cardColumns in this order.
const cardColumns = `p.id, p.slug, p.title, p.cover_url, p.kind, pl.slug, pl.name, r.slug, r.name,
	best.min_price, p.msrp_cents, best.offer_count`

// best: lowest price and number of offers a buyer can actually purchase
// right now (active AND at least one available key). LATERAL means it is
// computed only for products that pass the other filters, using the
// offers(product_id, …) unique index and the partial index on available
// keys. Stock is always derived from keys, never stored.
//
// sales: units sold in the last 30 days, for "best selling". Zero until
// checkout exists, so seed_popularity is the next tie-breaker.
const cardFrom = `
	FROM products p
	JOIN platforms pl ON pl.id = p.platform_id
	JOIN regions r ON r.id = p.region_id
	LEFT JOIN LATERAL (
		SELECT min(o.price_cents) AS min_price, count(*) AS offer_count
		FROM offers o
		WHERE o.product_id = p.id AND o.is_active
		  AND EXISTS (SELECT 1 FROM digital_keys k WHERE k.offer_id = o.id AND k.status = 'available')
	) best ON true
	LEFT JOIN LATERAL (
		SELECT coalesce(sum(oi.quantity), 0) AS sold
		FROM order_items oi
		JOIN orders o ON o.id = oi.order_id
		WHERE oi.product_id = p.id AND o.status = 'fulfilled'
		  AND o.paid_at > now() - interval '30 days'
	) sales ON true`

// buildQuery turns validated params (and the already-normalized search
// text, "" for none) into SQL. All values go in as arguments; the only
// strings concatenated into SQL are fixed fragments chosen by a switch.
func buildQuery(p Params, normalized string) query {
	var q query
	score := ""

	q.from = cardFrom

	var conds []string
	if normalized != "" {
		ph := q.args.add(normalized)
		conds = append(conds, search.Match(ph))
		score = search.Score(ph)
	}
	if len(p.Platforms) > 0 {
		conds = append(conds, "pl.slug = ANY("+q.args.add(p.Platforms)+")")
	}
	if len(p.Regions) > 0 {
		conds = append(conds, "r.slug = ANY("+q.args.add(p.Regions)+")")
	}
	if len(p.Kinds) > 0 {
		conds = append(conds, "p.kind = ANY("+q.args.add(p.Kinds)+")")
	}
	// Price filters compare against what the buyer would pay, so sold-out
	// products (min_price NULL) drop out of any price-filtered list.
	if p.MinPrice != nil {
		conds = append(conds, "best.min_price >= "+q.args.add(*p.MinPrice))
	}
	if p.MaxPrice != nil {
		conds = append(conds, "best.min_price <= "+q.args.add(*p.MaxPrice))
	}
	if len(conds) > 0 {
		q.where = "WHERE " + strings.Join(conds, " AND ")
	}

	// Every order ends with p.id so pages are stable: without a unique
	// last key, rows with equal prices could swap between page 1 and 2.
	popularity := "sales.sold DESC, p.seed_popularity DESC"
	switch p.Sort {
	case SortRelevance:
		if score == "" { // ParseParams never allows this; be safe anyway
			score = "0"
		}
		q.orderBy = score + " DESC, " + popularity + ", p.id"
	case SortPriceAsc:
		q.orderBy = "best.min_price ASC NULLS LAST, p.id"
	case SortPriceDesc:
		q.orderBy = "best.min_price DESC NULLS LAST, p.id"
	case SortNewest:
		q.orderBy = "p.release_date DESC NULLS LAST, p.id"
	default: // SortBestselling
		q.orderBy = popularity + ", p.id"
	}
	return q
}

func (q query) listSQL(limit, offset int) (string, []any) {
	a := slices.Clone(q.args)
	sql := fmt.Sprintf(`
		SELECT %s
		%s
		%s
		ORDER BY %s
		LIMIT %s OFFSET %s`,
		cardColumns, q.from, q.where, q.orderBy, a.add(limit), a.add(offset))
	return sql, a
}

func (q query) countSQL() (string, []any) {
	return "SELECT count(*) " + q.from + " " + q.where, q.args
}

// List runs a product-list request. Used by GET /products (store) and
// GET /search/suggest (header dropdown), so both rank identically.
func List(ctx context.Context, db *pgxpool.Pool, p Params) (Result, error) {
	res := Result{Items: []Item{}, Page: p.Page, Limit: p.Limit, Sort: p.Sort}

	// Read-only transaction: search.Prepare's threshold setting is scoped
	// to it, and both queries below see the same settings.
	tx, err := db.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return res, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback(ctx) // read-only, so rollback vs commit makes no difference

	if p.Q != "" {
		if res.Query, err = search.Prepare(ctx, tx, p.Q); err != nil {
			return res, err
		}
		if res.Query == "" {
			// Only punctuation/emoji: there is nothing to search for, and
			// matching everything would be a surprising answer.
			return res, nil
		}
	}

	q := buildQuery(p, res.Query)

	countSQL, countArgs := q.countSQL()
	if err := tx.QueryRow(ctx, countSQL, countArgs...).Scan(&res.Total); err != nil {
		return res, fmt.Errorf("count products: %w", err)
	}

	if res.Total > 0 {
		listSQL, listArgs := q.listSQL(p.Limit, (p.Page-1)*p.Limit)
		rows, err := tx.Query(ctx, listSQL, listArgs...)
		if err != nil {
			return res, fmt.Errorf("list products: %w", err)
		}
		res.Items, err = pgx.CollectRows(rows, scanItem)
		if err != nil {
			return res, fmt.Errorf("scan products: %w", err)
		}
	}

	if res.Total == 0 && res.Query != "" {
		name, err := search.DidYouMean(ctx, tx, res.Query)
		if err != nil {
			return res, err
		}
		// If the closest game IS the query, it was the filters that
		// excluded everything, and "did you mean <same thing>" is noise.
		if name != "" && name != res.Query {
			res.DidYouMean = &name
		}
	}
	return res, nil
}

// ByIDs returns product cards for the given ids, in the given order
// (array_position keeps a hand-picked collection in its curated order).
// Unknown ids are skipped.
func ByIDs(ctx context.Context, db *pgxpool.Pool, ids []int64) ([]Item, error) {
	rows, err := db.Query(ctx, `SELECT `+cardColumns+cardFrom+`
		WHERE p.id = ANY($1)
		ORDER BY array_position($1::bigint[], p.id)`, ids)
	if err != nil {
		return nil, fmt.Errorf("products by id: %w", err)
	}
	items, err := pgx.CollectRows(rows, scanItem)
	if err != nil {
		return nil, fmt.Errorf("scan products by id: %w", err)
	}
	return items, nil
}

func scanItem(row pgx.CollectableRow) (Item, error) {
	var it Item
	err := row.Scan(&it.ID, &it.Slug, &it.Title, &it.CoverURL, &it.Kind,
		&it.Platform.Slug, &it.Platform.Name, &it.Region.Slug, &it.Region.Name,
		&it.MinPriceCents, &it.MSRPCents, &it.OfferCount)
	it.DiscountPercent = pricing.DiscountPercent(it.MinPriceCents, it.MSRPCents)
	return it, err
}
