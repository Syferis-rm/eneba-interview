package product_test

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Syferis-rm/eneba-interview/backend/internal/httpx"
	"github.com/Syferis-rm/eneba-interview/backend/internal/pricing"
	"github.com/Syferis-rm/eneba-interview/backend/internal/product"
	"github.com/Syferis-rm/eneba-interview/backend/internal/seed"
	"github.com/Syferis-rm/eneba-interview/backend/internal/testdb"
)

const eldenRing = "elden-ring-pc-steam-key-global"

func setup(t *testing.T) (*pgxpool.Pool, *httptest.Server) {
	t.Helper()
	pool := testdb.New(t)
	if _, err := seed.Run(context.Background(), pool, seed.Options{}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	// Mounted directly (not via server.New) so this package's tests don't
	// depend on the server package.
	r := chi.NewRouter()
	r.Get("/products/{slug}", product.DetailHandler(pool))
	r.Get("/products/{slug}/offers", product.OffersHandler(pool))
	r.Get("/products/{slug}/price-history", product.HistoryHandler(pool))
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return pool, srv
}

func getJSON(t *testing.T, srv *httptest.Server, path string, wantStatus int, out any) {
	t.Helper()
	resp, err := http.Get(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != wantStatus {
		t.Fatalf("GET %s: status = %d, want %d", path, resp.StatusCode, wantStatus)
	}
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatalf("GET %s: decode: %v", path, err)
		}
	}
}

func offers(t *testing.T, srv *httptest.Server, slug, query string) []product.Offer {
	t.Helper()
	var res product.OffersResponse
	getJSON(t, srv, "/products/"+slug+"/offers"+query, 200, &res)
	return res.Offers
}

// querySlug returns the first product slug a SQL query finds, so tests can
// pick "a product with a paused offer" etc. without hardcoding seed output.
func querySlug(t *testing.T, pool *pgxpool.Pool, sql string) string {
	t.Helper()
	var slug string
	if err := pool.QueryRow(context.Background(), sql).Scan(&slug); err != nil {
		t.Fatalf("find test product: %v", err)
	}
	return slug
}

func TestNotFound(t *testing.T) {
	_, srv := setup(t)
	for _, path := range []string{"/products/no-such-game", "/products/no-such-game/offers", "/products/no-such-game/price-history"} {
		t.Run(path, func(t *testing.T) {
			var body httpx.ErrorBody
			getJSON(t, srv, path, http.StatusNotFound, &body)
			if body.Error.Code != "not_found" {
				t.Errorf("code = %q, want not_found", body.Error.Code)
			}
		})
	}
}

func TestDetail(t *testing.T) {
	_, srv := setup(t)
	var d product.Detail
	getJSON(t, srv, "/products/"+eldenRing, 200, &d)

	if d.Slug != eldenRing || d.Title == "" || d.Description == "" || d.Region.ActivationNote == "" {
		t.Fatalf("incomplete product: %+v", d)
	}

	t.Run("price summary matches the offers", func(t *testing.T) {
		var inStock []product.Offer
		for _, o := range offers(t, srv, eldenRing, "") {
			if o.Stock > 0 {
				inStock = append(inStock, o)
			}
		}
		if d.OfferCount != len(inStock) || len(inStock) == 0 {
			t.Fatalf("offer_count = %d, in-stock offers = %d", d.OfferCount, len(inStock))
		}
		lowest := slices.MinFunc(inStock, func(a, b product.Offer) int { return cmp.Compare(a.PriceCents, b.PriceCents) })
		if d.MinPriceCents == nil || *d.MinPriceCents != lowest.PriceCents {
			t.Errorf("min_price = %v, cheapest in-stock offer = %d", d.MinPriceCents, lowest.PriceCents)
		}
		want := pricing.DiscountPercent(d.MinPriceCents, d.MSRPCents)
		if (want == nil) != (d.DiscountPercent == nil) || (want != nil && *want != *d.DiscountPercent) {
			t.Errorf("discount = %v, want %v", d.DiscountPercent, want)
		}
	})

	t.Run("editions are the same game, current one marked", func(t *testing.T) {
		if len(d.Editions) < 2 {
			t.Fatalf("editions = %d, want several", len(d.Editions))
		}
		current := 0
		for _, e := range d.Editions {
			// The Shadow of the Erdtree DLC shares the "elden-ring-" slug
			// prefix but is a different game_group, so it must not appear.
			if !strings.HasPrefix(e.Slug, "elden-ring-") || strings.Contains(e.Slug, "erdtree") {
				t.Errorf("unexpected edition %s", e.Slug)
			}
			if e.Current {
				current++
				if e.Slug != eldenRing {
					t.Errorf("current edition = %s", e.Slug)
				}
			}
		}
		if current != 1 {
			t.Errorf("%d editions marked current, want 1", current)
		}
	})
}

func TestOffers(t *testing.T) {
	pool, srv := setup(t)
	ctx := context.Background()

	// A product with at least one sold-out offer and at least one in-stock
	// offer, so ordering across the two groups is actually exercised.
	mixed := querySlug(t, pool, `
		SELECT p.slug FROM products p
		WHERE EXISTS (SELECT 1 FROM offers o WHERE o.product_id = p.id AND o.is_active
		              AND NOT EXISTS (SELECT 1 FROM digital_keys k WHERE k.offer_id = o.id))
		  AND EXISTS (SELECT 1 FROM offers o JOIN digital_keys k ON k.offer_id = o.id
		              WHERE o.product_id = p.id AND o.is_active)
		ORDER BY p.id LIMIT 1`)

	byPrice := func(a, b product.Offer) int { return cmp.Compare(a.PriceCents, b.PriceCents) }
	sorts := []struct {
		sort  string
		order func(a, b product.Offer) int
	}{
		{"", byPrice}, // default
		{"price", byPrice},
		{"rating", func(a, b product.Offer) int { return cmp.Compare(b.Seller.Rating, a.Seller.Rating) }},
		{"sales", func(a, b product.Offer) int { return cmp.Compare(b.Seller.SalesCount, a.Seller.SalesCount) }},
	}
	var bestIDs []int64
	for _, tt := range sorts {
		t.Run("sort="+tt.sort, func(t *testing.T) {
			list := offers(t, srv, mixed, "?sort="+tt.sort)
			split := slices.IndexFunc(list, func(o product.Offer) bool { return o.Stock == 0 })
			if split <= 0 {
				t.Fatalf("expected in-stock offers first, then sold out; got split at %d", split)
			}
			inStock, soldOut := list[:split], list[split:]
			if slices.ContainsFunc(soldOut, func(o product.Offer) bool { return o.Stock > 0 }) {
				t.Error("an in-stock offer is listed after a sold-out one")
			}
			if !slices.IsSortedFunc(inStock, tt.order) || !slices.IsSortedFunc(soldOut, tt.order) {
				t.Errorf("not sorted by %q within stock groups", tt.sort)
			}

			var best []product.Offer
			for _, o := range list {
				if o.IsBest {
					best = append(best, o)
				}
			}
			if len(best) != 1 || best[0].Stock == 0 {
				t.Fatalf("want exactly one in-stock best offer, got %+v", best)
			}
			if best[0].PriceCents != slices.MinFunc(inStock, byPrice).PriceCents {
				t.Errorf("best offer %d is not the cheapest in stock", best[0].ID)
			}
			bestIDs = append(bestIDs, best[0].ID)
		})
	}
	t.Run("best offer is the same whatever the sort", func(t *testing.T) {
		if len(slices.Compact(slices.Clone(bestIDs))) != 1 {
			t.Errorf("best offer changed with sort: %v", bestIDs)
		}
	})

	t.Run("in_stock=1 hides sold-out offers", func(t *testing.T) {
		all := offers(t, srv, mixed, "")
		list := offers(t, srv, mixed, "?in_stock=1")
		if len(list) == 0 || len(list) >= len(all) {
			t.Fatalf("in-stock list has %d of %d offers", len(list), len(all))
		}
		for _, o := range list {
			if o.Stock == 0 {
				t.Errorf("offer %d has no stock", o.ID)
			}
		}
	})

	t.Run("stock equals available keys", func(t *testing.T) {
		for _, o := range offers(t, srv, mixed, "") {
			var n int
			if err := pool.QueryRow(ctx,
				`SELECT count(*) FROM digital_keys WHERE offer_id = $1 AND status = 'available'`, o.ID).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if o.Stock != n {
				t.Errorf("offer %d: stock %d, available keys %d", o.ID, o.Stock, n)
			}
		}
	})

	t.Run("paused offers are hidden", func(t *testing.T) {
		paused := querySlug(t, pool, `
			SELECT p.slug FROM products p JOIN offers o ON o.product_id = p.id
			WHERE NOT o.is_active ORDER BY p.id LIMIT 1`)
		var inactive []int64
		rows, err := pool.Query(ctx, `
			SELECT o.id FROM offers o JOIN products p ON p.id = o.product_id
			WHERE p.slug = $1 AND NOT o.is_active`, paused)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				t.Fatal(err)
			}
			inactive = append(inactive, id)
		}
		for _, o := range offers(t, srv, paused, "") {
			if slices.Contains(inactive, o.ID) {
				t.Errorf("paused offer %d is listed", o.ID)
			}
		}
	})

	t.Run("invalid sort is 400", func(t *testing.T) {
		getJSON(t, srv, "/products/"+mixed+"/offers?sort=cheapest", http.StatusBadRequest, nil)
	})
}

// Stock and "best price" are derived live from digital_keys, so a key
// being reserved or the cheapest seller selling out must show immediately.
func TestStockIsLive(t *testing.T) {
	pool, srv := setup(t)
	ctx := context.Background()

	before := offers(t, srv, eldenRing, "")
	best := before[slices.IndexFunc(before, func(o product.Offer) bool { return o.IsBest })]

	t.Run("a reserved key no longer counts as stock", func(t *testing.T) {
		var orderID string
		if err := pool.QueryRow(ctx, `
			WITH u AS (
				INSERT INTO users (email, password_hash, display_name)
				VALUES ('stock-test@example.com', 'x', 'Stock Test') RETURNING id
			)
			INSERT INTO orders (user_id, total_cents) SELECT id, $1 FROM u RETURNING id`,
			best.PriceCents).Scan(&orderID); err != nil {
			t.Fatal(err)
		}
		tag, err := pool.Exec(ctx, `
			UPDATE digital_keys SET status = 'reserved', order_id = $1, reserved_until = now() + interval '30 minutes'
			WHERE id = (SELECT id FROM digital_keys WHERE offer_id = $2 AND status = 'available' ORDER BY id LIMIT 1)
			  AND status = 'available'`, orderID, best.ID)
		if err != nil || tag.RowsAffected() != 1 {
			t.Fatalf("reserve key: rows %d, err %v", tag.RowsAffected(), err)
		}
		after := offers(t, srv, eldenRing, "")
		got := after[slices.IndexFunc(after, func(o product.Offer) bool { return o.ID == best.ID })]
		if got.Stock != best.Stock-1 {
			t.Errorf("stock = %d after reserving one of %d", got.Stock, best.Stock)
		}
	})

	t.Run("when the best offer sells out, the next cheapest takes over", func(t *testing.T) {
		// Deleting the remaining available keys simulates them being sold.
		if _, err := pool.Exec(ctx,
			`DELETE FROM digital_keys WHERE offer_id = $1 AND status = 'available'`, best.ID); err != nil {
			t.Fatal(err)
		}
		after := offers(t, srv, eldenRing, "")
		newBest := after[slices.IndexFunc(after, func(o product.Offer) bool { return o.IsBest })]
		if newBest.ID == best.ID {
			t.Fatal("sold-out offer is still marked best")
		}
		// The old best must now be in the sold-out group: zero stock, and no
		// buyable offer listed after it.
		idx := slices.IndexFunc(after, func(o product.Offer) bool { return o.ID == best.ID })
		if after[idx].Stock != 0 {
			t.Fatalf("old best still has stock %d", after[idx].Stock)
		}
		for _, o := range after[idx+1:] {
			if o.Stock > 0 {
				t.Errorf("in-stock offer %d is listed after the sold-out one", o.ID)
			}
		}
		var d product.Detail
		getJSON(t, srv, "/products/"+eldenRing, 200, &d)
		if d.MinPriceCents == nil || *d.MinPriceCents != newBest.PriceCents {
			t.Errorf("product min price = %v, want new best %d", d.MinPriceCents, newBest.PriceCents)
		}
	})
}

func TestPriceHistory(t *testing.T) {
	pool, srv := setup(t)
	var res product.HistoryResponse
	getJSON(t, srv, "/products/"+eldenRing+"/price-history", 200, &res)

	if len(res.Points) < 2 {
		t.Fatalf("points = %d, want a series", len(res.Points))
	}
	cutoff := time.Now().AddDate(0, 0, -res.Days)
	for i, p := range res.Points {
		if p.Day.Before(cutoff) {
			t.Errorf("point %v is older than %d days", p.Day, res.Days)
		}
		if i > 0 && !p.Day.After(res.Points[i-1].Day) {
			t.Errorf("points not in ascending day order at %d", i)
		}
	}

	// The seeder records each offer's current price as today's point, so
	// the last point is today's lowest price across active offers.
	var want int
	if err := pool.QueryRow(context.Background(), `
		SELECT min(o.price_cents) FROM offers o JOIN products p ON p.id = o.product_id
		WHERE p.slug = $1 AND o.is_active`, eldenRing).Scan(&want); err != nil {
		t.Fatal(err)
	}
	if last := res.Points[len(res.Points)-1]; last.MinPriceCents != want {
		t.Errorf("last point = %d, want current lowest active price %d", last.MinPriceCents, want)
	}
}
