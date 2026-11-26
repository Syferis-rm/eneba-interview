// Package collection provides hand-picked product rails ("Top RPGs").
// It owns the collections and collection_items tables; one provider serves
// every collection, chosen by the block's config.
package collection

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Syferis-rm/eneba-interview/backend/internal/catalog"
	"github.com/Syferis-rm/eneba-interview/backend/internal/home"
)

type Provider struct{ DB *pgxpool.Pool }

func (Provider) Type() string      { return "collection" }
func (Provider) Component() string { return "product_rail" }

type config struct {
	Collection string `json:"collection"`
	Limit      int    `json:"limit"`
}

type Data struct {
	Name       string         `json:"name"`
	Items      []catalog.Item `json:"items"`
	SeeAllHref string         `json:"see_all_href"` // empty: collections have no store page
}

func (p Provider) Fetch(ctx context.Context, raw json.RawMessage) (any, error) {
	var cfg config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("collection config: %w", err)
	}
	if cfg.Collection == "" {
		return nil, errors.New("collection config: missing \"collection\"")
	}

	var data Data
	err := p.DB.QueryRow(ctx, `SELECT name FROM collections WHERE slug = $1`, cfg.Collection).Scan(&data.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("collection %q does not exist", cfg.Collection)
	}
	if err != nil {
		return nil, fmt.Errorf("collection %s: %w", cfg.Collection, err)
	}

	rows, err := p.DB.Query(ctx, `
		SELECT product_id FROM collection_items
		WHERE collection_slug = $1
		ORDER BY position
		LIMIT $2`, cfg.Collection, home.ClampLimit(cfg.Limit, 10, catalog.MaxLimit))
	if err != nil {
		return nil, fmt.Errorf("collection items: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return nil, fmt.Errorf("scan collection items: %w", err)
	}
	// Cards come from the catalog, so a collection card shows exactly the
	// same price and stock as the store's card for that product.
	if data.Items, err = catalog.ByIDs(ctx, p.DB, ids); err != nil {
		return nil, err
	}
	return data, nil
}
