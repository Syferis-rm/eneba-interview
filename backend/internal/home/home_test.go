package home_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Syferis-rm/eneba-interview/backend/internal/home"
	"github.com/Syferis-rm/eneba-interview/backend/internal/home/providers/banner"
	"github.com/Syferis-rm/eneba-interview/backend/internal/home/providers/bestsellers"
	"github.com/Syferis-rm/eneba-interview/backend/internal/home/providers/collection"
	"github.com/Syferis-rm/eneba-interview/backend/internal/home/providers/deals"
	"github.com/Syferis-rm/eneba-interview/backend/internal/seed"
	"github.com/Syferis-rm/eneba-interview/backend/internal/testdb"
)

// The page as the frontend sees it: data stays raw so each test decodes
// the payload of the block it cares about.
type page struct {
	Blocks []struct {
		ID        int             `json:"id"`
		Component string          `json:"component"`
		Source    string          `json:"source"`
		Title     string          `json:"title"`
		Status    string          `json:"status"`
		Data      json.RawMessage `json:"data"`
	} `json:"blocks"`
}

func realRegistry(pool *pgxpool.Pool) home.Registry {
	return home.NewRegistry(
		banner.Provider{DB: pool},
		bestsellers.Provider{DB: pool},
		collection.Provider{DB: pool},
		deals.Provider{DB: pool},
	)
}

func setup(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := testdb.New(t)
	if _, err := seed.Run(context.Background(), pool, seed.Options{}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	return pool
}

func getPage(t *testing.T, pool *pgxpool.Pool, reg home.Registry) page {
	t.Helper()
	rec := httptest.NewRecorder()
	home.Handler(pool, reg)(rec, httptest.NewRequest(http.MethodGet, "/home", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body)
	}
	var p page
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func TestHomePage(t *testing.T) {
	pool := setup(t)
	p := getPage(t, pool, realRegistry(pool))

	t.Run("seeded layout, in position order, all ok", func(t *testing.T) {
		want := []string{"hero_banner", "bestsellers", "deals", "collection", "collection"}
		if len(p.Blocks) != len(want) {
			t.Fatalf("blocks = %d, want %d", len(p.Blocks), len(want))
		}
		for i, b := range p.Blocks {
			if b.Source != want[i] || b.Status != "ok" {
				t.Errorf("block %d = %s/%s, want %s/ok", i, b.Source, b.Status, want[i])
			}
		}
	})

	t.Run("payloads are render-ready", func(t *testing.T) {
		for _, b := range p.Blocks {
			switch b.Component {
			case "hero_banner":
				var d banner.Data
				mustDecode(t, b.Data, &d)
				if len(d.Banners) == 0 || d.Banners[0].ImageURL == "" || d.Banners[0].CTAHref == "" {
					t.Errorf("banner block: %+v", d)
				}
			case "product_rail":
				var d bestsellers.Data // same item shape as collection.Data
				mustDecode(t, b.Data, &d)
				if len(d.Items) == 0 || d.Items[0].Slug == "" {
					t.Errorf("%s rail is empty", b.Source)
				}
			case "deal_grid":
				var d deals.Data
				mustDecode(t, b.Data, &d)
				if len(d.Deals) == 0 {
					t.Fatal("no deals")
				}
				for _, deal := range d.Deals {
					if deal.PriceCents <= 0 || deal.SellerName == "" || deal.Product.Slug == "" {
						t.Errorf("incomplete deal: %+v", deal)
					}
				}
			default:
				t.Errorf("unexpected component %q", b.Component)
			}
		}
	})

	t.Run("collection keeps its curated order and limit", func(t *testing.T) {
		var got collection.Data
		for _, b := range p.Blocks {
			if b.Title == "Top RPGs" {
				mustDecode(t, b.Data, &got)
			}
		}
		rows, err := pool.Query(context.Background(), `
			SELECT p.slug FROM collection_items ci JOIN products p ON p.id = ci.product_id
			WHERE ci.collection_slug = 'top-rpg' ORDER BY ci.position LIMIT 10`)
		if err != nil {
			t.Fatal(err)
		}
		var want []string
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			want = append(want, s)
		}
		if len(got.Items) != len(want) {
			t.Fatalf("items = %d, want %d", len(got.Items), len(want))
		}
		for i := range want {
			if got.Items[i].Slug != want[i] {
				t.Errorf("position %d = %s, want %s", i, got.Items[i].Slug, want[i])
			}
		}
	})
}

// The layout is data: these changes take effect with no code change.
func TestLayoutIsData(t *testing.T) {
	pool := setup(t)
	reg := realRegistry(pool)

	t.Run("disabled blocks are hidden", func(t *testing.T) {
		exec(t, pool, `UPDATE home_blocks SET enabled = false WHERE type = 'deals'`)
		for _, b := range getPage(t, pool, reg).Blocks {
			if b.Source == "deals" {
				t.Error("disabled deals block is still on the page")
			}
		}
	})

	t.Run("reordering moves blocks", func(t *testing.T) {
		exec(t, pool, `UPDATE home_blocks SET position = 1 WHERE type = 'collection' AND config->>'collection' = 'indie-gems'`)
		if first := getPage(t, pool, reg).Blocks[0]; first.Title != "Indie gems" {
			t.Errorf("first block = %q, want Indie gems", first.Title)
		}
	})

	t.Run("adding a row adds a section", func(t *testing.T) {
		// A second copy of an existing collection, placed first: no code
		// change, just a row.
		exec(t, pool, `INSERT INTO home_blocks (position, type, title, config)
		               VALUES (0, 'collection', 'Added by SQL', '{"collection": "top-rpg", "limit": 3}')`)
		blocks := getPage(t, pool, reg).Blocks
		if len(blocks) == 0 || blocks[0].Title != "Added by SQL" || blocks[0].Status != "ok" {
			t.Fatalf("first block = %+v, want the new ok row", blocks[0])
		}
		exec(t, pool, `DELETE FROM home_blocks WHERE title = 'Added by SQL'`)
	})

	t.Run("unknown block types are skipped", func(t *testing.T) {
		exec(t, pool, `INSERT INTO home_blocks (position, type, title) VALUES (5, 'video_wall', 'Not built yet')`)
		for _, b := range getPage(t, pool, reg).Blocks {
			if b.Source == "video_wall" {
				t.Error("unknown block type was returned")
			}
		}
	})

	t.Run("a block with bad config fails alone", func(t *testing.T) {
		exec(t, pool, `INSERT INTO home_blocks (position, type, title, config)
		               VALUES (6, 'collection', 'Missing', '{"collection": "does-not-exist"}')`)
		p := getPage(t, pool, reg)
		for _, b := range p.Blocks {
			want := "ok"
			if b.Title == "Missing" {
				want = "error"
			}
			if b.Status != want {
				t.Errorf("%q: status %s, want %s", b.Title, b.Status, want)
			}
		}
	})
}

// fakeProvider lets a test control how a block behaves.
type fakeProvider struct {
	typ   string
	fetch func(ctx context.Context) (any, error)
}

func (f fakeProvider) Type() string      { return f.typ }
func (f fakeProvider) Component() string { return "test" }
func (f fakeProvider) Fetch(ctx context.Context, _ json.RawMessage) (any, error) {
	return f.fetch(ctx)
}

func TestFailingBlocksDontBreakThePage(t *testing.T) {
	pool := setup(t)
	exec(t, pool, `DELETE FROM home_blocks`)
	exec(t, pool, `INSERT INTO home_blocks (position, type, title) VALUES
		(1, 'works', 'Works'), (2, 'errors', 'Errors'), (3, 'panics', 'Panics'), (4, 'hangs', 'Hangs')`)

	reg := home.NewRegistry(
		fakeProvider{"works", func(context.Context) (any, error) { return map[string]int{"n": 1}, nil }},
		fakeProvider{"errors", func(context.Context) (any, error) { return nil, errors.New("boom") }},
		fakeProvider{"panics", func(context.Context) (any, error) { panic("provider bug") }},
		// Respects its context like a real database call would.
		fakeProvider{"hangs", func(ctx context.Context) (any, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		}},
	)

	start := time.Now()
	p := getPage(t, pool, reg)
	elapsed := time.Since(start)

	want := map[string]string{"works": "ok", "errors": "error", "panics": "error", "hangs": "error"}
	if len(p.Blocks) != len(want) {
		t.Fatalf("blocks = %d, want %d", len(p.Blocks), len(want))
	}
	for _, b := range p.Blocks {
		if b.Status != want[b.Source] {
			t.Errorf("%s: status %s, want %s", b.Source, b.Status, want[b.Source])
		}
		if b.Status == "error" && string(b.Data) != "null" {
			t.Errorf("%s: error block has data %s", b.Source, b.Data)
		}
		if b.ID == 0 {
			t.Errorf("block missing id: %+v", b)
		}
	}
	if p.Blocks[0].Source != "works" || p.Blocks[3].Source != "hangs" {
		t.Error("layout order was not kept")
	}
	// The slow block is cut off at BlockTimeout instead of holding the page.
	if elapsed > home.BlockTimeout+time.Second {
		t.Errorf("page took %v; the hanging block wasn't cut off at %v", elapsed, home.BlockTimeout)
	}
}

func TestDeals(t *testing.T) {
	pool := setup(t)
	reg := home.NewRegistry(deals.Provider{DB: pool})
	exec(t, pool, `DELETE FROM home_blocks`)
	exec(t, pool, `INSERT INTO home_blocks (position, type, title, config) VALUES (1, 'deals', 'Deals', '{"limit": 48}')`)

	dealOffers := func() map[int64]bool {
		var d deals.Data
		mustDecode(t, getPage(t, pool, reg).Blocks[0].Data, &d)
		ids := map[int64]bool{}
		for _, deal := range d.Deals {
			ids[deal.OfferID] = true
		}
		return ids
	}

	var soldOut, expired, paused int64
	q := `SELECT offer_id FROM deals ORDER BY id OFFSET $1 LIMIT 1`
	for i, id := range []*int64{&soldOut, &expired, &paused} {
		if err := pool.QueryRow(context.Background(), q, i).Scan(id); err != nil {
			t.Fatal(err)
		}
	}
	before := dealOffers()
	for _, id := range []int64{soldOut, expired, paused} {
		if !before[id] {
			t.Fatalf("offer %d should be a live deal before the test changes it", id)
		}
	}

	exec(t, pool, `DELETE FROM digital_keys WHERE offer_id = $1 AND status = 'available'`, soldOut)
	exec(t, pool, `UPDATE deals SET ends_at = now() - interval '1 minute' WHERE offer_id = $1`, expired)
	exec(t, pool, `UPDATE offers SET is_active = false WHERE id = $1`, paused)

	after := dealOffers()
	for name, id := range map[string]int64{"sold-out": soldOut, "expired": expired, "paused": paused} {
		if after[id] {
			t.Errorf("%s deal (offer %d) is still shown", name, id)
		}
	}
	if len(after) != len(before)-3 {
		t.Errorf("deals went from %d to %d, want exactly 3 fewer", len(before), len(after))
	}
}

func mustDecode(t *testing.T, raw json.RawMessage, v any) {
	t.Helper()
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
}
