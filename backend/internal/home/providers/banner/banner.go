// Package banner provides the hero carousel at the top of the homepage.
// It owns the banners table.
package banner

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Provider struct{ DB *pgxpool.Pool }

func (Provider) Type() string      { return "hero_banner" }
func (Provider) Component() string { return "hero_banner" }

type Banner struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	ImageURL string `json:"image_url"`
	CTALabel string `json:"cta_label"`
	CTAHref  string `json:"cta_href"`
}

type Data struct {
	Banners []Banner `json:"banners"`
}

// Fetch returns banners inside their scheduling window, highest priority
// first, so a campaign can be set up in advance and ends on its own.
func (p Provider) Fetch(ctx context.Context, _ json.RawMessage) (any, error) {
	rows, err := p.DB.Query(ctx, `
		SELECT id, title, subtitle, image_url, cta_label, cta_href
		FROM banners
		WHERE starts_at <= now() AND (ends_at IS NULL OR ends_at > now())
		ORDER BY priority DESC, id`)
	if err != nil {
		return nil, fmt.Errorf("banners: %w", err)
	}
	banners, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Banner])
	if err != nil {
		return nil, fmt.Errorf("scan banners: %w", err)
	}
	return Data{Banners: banners}, nil
}
