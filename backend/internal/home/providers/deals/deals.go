// Package deals provides the "Hot deals" grid: specific seller offers
// promoted for a limited time. It owns the deals table.
package deals

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Syferis-rm/eneba-interview/backend/internal/catalog"
	"github.com/Syferis-rm/eneba-interview/backend/internal/home"
	"github.com/Syferis-rm/eneba-interview/backend/internal/pricing"
)

type Provider struct{ DB *pgxpool.Pool }

func (Provider) Type() string      { return "deals" }
func (Provider) Component() string { return "deal_grid" }

type config struct {
	Limit int `json:"limit"`
}

// Deal is one promoted offer. Unlike a product card it shows THIS offer's
// price (not the product's lowest), because the deal is with this seller.
type Deal struct {
	Product         catalog.Item `json:"product"`
	OfferID         int64        `json:"offer_id"`
	SellerName      string       `json:"seller_name"`
	PriceCents      int          `json:"price_cents"`
	DiscountPercent *int         `json:"discount_percent"`
	Badge           string       `json:"badge"`
	EndsAt          *time.Time   `json:"ends_at"`
}

type Data struct {
	Deals []Deal `json:"deals"`
}

type dealRow struct {
	productID  int64
	offerID    int64
	seller     string
	priceCents int
	badge      string
	endsAt     *time.Time
}

// Fetch returns deals that are running now and can actually be bought:
// the offer is active and has a key in stock. A sold-out deal disappears
// instead of advertising a price nobody can pay.
func (p Provider) Fetch(ctx context.Context, raw json.RawMessage) (any, error) {
	var cfg config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("deals config: %w", err)
	}
	rows, err := p.DB.Query(ctx, `
		SELECT o.product_id, o.id, s.name, o.price_cents, d.badge, d.ends_at
		FROM deals d
		JOIN offers o ON o.id = d.offer_id
		JOIN sellers s ON s.id = o.seller_id
		WHERE d.starts_at <= now() AND (d.ends_at IS NULL OR d.ends_at > now())
		  AND o.is_active
		  AND EXISTS (SELECT 1 FROM digital_keys k WHERE k.offer_id = o.id AND k.status = 'available')
		ORDER BY d.ends_at NULLS LAST, d.id
		LIMIT $1`, home.ClampLimit(cfg.Limit, 8, catalog.MaxLimit))
	if err != nil {
		return nil, fmt.Errorf("deals: %w", err)
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (dealRow, error) {
		var d dealRow
		err := row.Scan(&d.productID, &d.offerID, &d.seller, &d.priceCents, &d.badge, &d.endsAt)
		return d, err
	})
	if err != nil {
		return nil, fmt.Errorf("scan deals: %w", err)
	}

	ids := make([]int64, len(found))
	for i, d := range found {
		ids[i] = d.productID
	}
	cards, err := catalog.ByIDs(ctx, p.DB, ids)
	if err != nil {
		return nil, err
	}
	byID := map[int64]catalog.Item{}
	for _, c := range cards {
		byID[c.ID] = c
	}

	data := Data{Deals: []Deal{}}
	for _, d := range found {
		card := byID[d.productID]
		price := d.priceCents
		data.Deals = append(data.Deals, Deal{
			Product:         card,
			OfferID:         d.offerID,
			SellerName:      d.seller,
			PriceCents:      price,
			DiscountPercent: pricing.DiscountPercent(&price, card.MSRPCents),
			Badge:           d.badge,
			EndsAt:          d.endsAt,
		})
	}
	return data, nil
}
