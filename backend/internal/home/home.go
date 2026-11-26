// Package home builds the backend-driven homepage.
//
// The layout is data: home_blocks rows say which blocks appear, in what
// order, with what settings. Each block type is served by a Provider in
// its own package under providers/, owning its own tables. Providers never
// import each other, so any one of them could later move behind an HTTP
// call without the handler or frontend changing. Reordering, disabling or
// re-configuring blocks is a database update, not a deploy.
package home

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Provider fetches the data for one block type.
type Provider interface {
	// Type matches home_blocks.type, e.g. "collection".
	Type() string
	// Component is the frontend component that renders the data, e.g.
	// "product_rail". Several providers can share one (collections and
	// best sellers are both product rails).
	Component() string
	// Fetch returns render-ready data for one block, given its config.
	Fetch(ctx context.Context, config json.RawMessage) (any, error)
}

// Registry maps home_blocks.type to its provider.
type Registry map[string]Provider

func NewRegistry(providers ...Provider) Registry {
	r := Registry{}
	for _, p := range providers {
		r[p.Type()] = p
	}
	return r
}

// BlockTimeout bounds each block on its own: a slow block is dropped
// (status "error") instead of delaying the whole page.
const BlockTimeout = 2 * time.Second

type Block struct {
	ID        int    `json:"id"`
	Component string `json:"component"`
	Source    string `json:"source"` // provider type, for debugging
	Title     string `json:"title"`
	// "ok" or "error". An error block has no data; the frontend skips it
	// and the rest of the page still renders.
	Status string `json:"status"`
	Data   any    `json:"data"`
}

type Page struct {
	Blocks []Block `json:"blocks"`
}

type blockRow struct {
	id     int
	typ    string
	title  string
	config json.RawMessage
}

// Build loads the layout and fetches every block concurrently.
func Build(ctx context.Context, db *pgxpool.Pool, reg Registry) (Page, error) {
	rows, err := db.Query(ctx, `
		SELECT id, type, title, config FROM home_blocks
		WHERE enabled ORDER BY position, id`)
	if err != nil {
		return Page{}, fmt.Errorf("load home blocks: %w", err)
	}
	layout, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (blockRow, error) {
		var b blockRow
		err := row.Scan(&b.id, &b.typ, &b.title, &b.config)
		return b, err
	})
	if err != nil {
		return Page{}, fmt.Errorf("scan home blocks: %w", err)
	}

	// Each goroutine writes only its own slot, so no locking is needed and
	// the order of the layout is kept whatever order the fetches finish in.
	blocks := make([]*Block, len(layout))
	var wg sync.WaitGroup
	for i, row := range layout {
		p, ok := reg[row.typ]
		if !ok {
			// A row for a block type this server doesn't know (e.g. added
			// before the provider is deployed) is skipped, not an error.
			slog.Warn("home: unknown block type, skipped", "type", row.typ, "block", row.id)
			continue
		}
		wg.Go(func() {
			blocks[i] = fetch(ctx, p, row)
		})
	}
	wg.Wait()

	page := Page{Blocks: []Block{}}
	for _, b := range blocks {
		if b != nil {
			page.Blocks = append(page.Blocks, *b)
		}
	}
	return page, nil
}

func fetch(ctx context.Context, p Provider, row blockRow) (b *Block) {
	b = &Block{ID: row.id, Component: p.Component(), Source: row.typ, Title: row.title, Status: "ok"}

	// A panicking provider must not take the whole homepage down with it.
	defer func() {
		if r := recover(); r != nil {
			slog.Error("home: block panicked", "type", row.typ, "block", row.id, "panic", r)
			b.Status, b.Data = "error", nil
		}
	}()

	ctx, cancel := context.WithTimeout(ctx, BlockTimeout)
	defer cancel()
	data, err := p.Fetch(ctx, row.config)
	if err != nil {
		slog.Error("home: block failed", "type", row.typ, "block", row.id, "err", err)
		b.Status = "error"
		return b
	}
	b.Data = data
	return b
}

// ClampLimit applies a block config's "limit": the default when unset,
// capped at upper so a typo in a config row can't load the whole catalog.
func ClampLimit(n, def, upper int) int {
	if n <= 0 {
		return def
	}
	return min(n, upper)
}
