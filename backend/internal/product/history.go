package product

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// HistoryDays is how far back the price chart goes.
const HistoryDays = 90

type PricePoint struct {
	Day           time.Time `json:"day"`
	MinPriceCents int       `json:"min_price_cents"`
}

// PriceHistory returns the product's lowest offer price per day.
//
// The chart answers "is now a good time to buy?", which is about the best
// price on the page, not any one seller, so it aggregates across offers.
// Only currently active offers count, so a seller who left doesn't keep
// dragging the line down. We don't record stock over time, so a past low
// might have been from an offer that was sold out that day; acceptable for
// a trend line.
func PriceHistory(ctx context.Context, db *pgxpool.Pool, slug string) ([]PricePoint, error) {
	id, err := productID(ctx, db, slug)
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(ctx, `
		SELECT date_trunc('day', h.recorded_at) AS day, min(h.price_cents)::int
		FROM offer_price_history h
		JOIN offers o ON o.id = h.offer_id
		WHERE o.product_id = $1 AND o.is_active
		  AND h.recorded_at > now() - make_interval(days => $2)
		GROUP BY day
		ORDER BY day`, id, HistoryDays)
	if err != nil {
		return nil, fmt.Errorf("price history: %w", err)
	}
	points, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (PricePoint, error) {
		var p PricePoint
		err := row.Scan(&p.Day, &p.MinPriceCents)
		return p, err
	})
	if err != nil {
		return nil, fmt.Errorf("scan price history: %w", err)
	}
	return points, nil
}
