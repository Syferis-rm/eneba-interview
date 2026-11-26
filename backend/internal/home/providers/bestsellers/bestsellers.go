// Package bestsellers provides the "Best sellers" product rail. It has no
// table of its own: it is the catalog's best-selling sort (units sold in
// the last 30 days, then seed popularity so the demo isn't empty).
package bestsellers

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Syferis-rm/eneba-interview/backend/internal/catalog"
	"github.com/Syferis-rm/eneba-interview/backend/internal/home"
)

type Provider struct{ DB *pgxpool.Pool }

func (Provider) Type() string      { return "bestsellers" }
func (Provider) Component() string { return "product_rail" }

type config struct {
	Limit int `json:"limit"`
}

type Data struct {
	Items []catalog.Item `json:"items"`
	// Where "See all" goes: the store with the same ordering.
	SeeAllHref string `json:"see_all_href"`
}

func (p Provider) Fetch(ctx context.Context, raw json.RawMessage) (any, error) {
	var cfg config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("bestsellers config: %w", err)
	}
	res, err := catalog.List(ctx, p.DB, catalog.Params{
		Sort:  catalog.SortBestselling,
		Page:  1,
		Limit: home.ClampLimit(cfg.Limit, 12, catalog.MaxLimit),
	})
	if err != nil {
		return nil, err
	}
	return Data{Items: res.Items, SeeAllHref: "/store?sort=" + catalog.SortBestselling}, nil
}
