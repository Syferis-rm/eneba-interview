package catalog

import (
	"cmp"
	"net/http"
	"slices"
	"strconv"
	"testing"

	"github.com/Syferis-rm/eneba-interview/backend/internal/httpx"
)

func TestListProducts(t *testing.T) {
	_, srv := seeded(t)

	var all Result
	getJSON(t, srv, "/products?limit=48", 200, &all)

	t.Run("defaults", func(t *testing.T) {
		var res Result
		getJSON(t, srv, "/products", 200, &res)
		if res.Page != 1 || res.Limit != DefaultLimit || res.Sort != SortBestselling {
			t.Fatalf("page/limit/sort = %d/%d/%s, want 1/%d/bestselling", res.Page, res.Limit, res.Sort, DefaultLimit)
		}
		if len(res.Items) != DefaultLimit || res.Total < 100 {
			t.Fatalf("items = %d, total = %d", len(res.Items), res.Total)
		}
		if res.DidYouMean != nil || res.Query != "" {
			t.Errorf("no query, but query = %q, did_you_mean = %v", res.Query, res.DidYouMean)
		}
	})

	filters := []struct {
		name, query string
		check       func(Item) bool
	}{
		{"platform", "platform=xbox", func(it Item) bool { return it.Platform.Slug == "xbox" }},
		{"two platforms", "platform=xbox&platform=psn", func(it Item) bool {
			return it.Platform.Slug == "xbox" || it.Platform.Slug == "psn"
		}},
		{"region", "region=europe", func(it Item) bool { return it.Region.Slug == "europe" }},
		{"kind", "kind=gift_card", func(it Item) bool { return it.Kind == "gift_card" }},
		{"price range (cents)", "min_price=1000&max_price=2000", func(it Item) bool {
			return it.MinPriceCents != nil && *it.MinPriceCents >= 1000 && *it.MinPriceCents <= 2000
		}},
		{"filters combine with AND", "platform=steam&kind=dlc", func(it Item) bool {
			return it.Platform.Slug == "steam" && it.Kind == "dlc"
		}},
		{"search combines with filters", "q=elden+ring&platform=steam", func(it Item) bool {
			return it.Platform.Slug == "steam"
		}},
	}
	for _, tt := range filters {
		t.Run("filter "+tt.name, func(t *testing.T) {
			var res Result
			getJSON(t, srv, "/products?limit=48&"+tt.query, 200, &res)
			if len(res.Items) == 0 {
				t.Fatal("no results")
			}
			if res.Total >= all.Total {
				t.Errorf("total = %d, not narrower than unfiltered %d", res.Total, all.Total)
			}
			for _, it := range res.Items {
				if !tt.check(it) {
					t.Errorf("%s does not satisfy %s", it.Slug, tt.query)
				}
			}
		})
	}

	t.Run("unknown platform slug matches nothing", func(t *testing.T) {
		var res Result
		getJSON(t, srv, "/products?platform=gameboy", 200, &res)
		if res.Total != 0 || res.Items == nil {
			t.Fatalf("total = %d, items = %v; want 0 and []", res.Total, res.Items)
		}
	})

	// Prices sort with sold-out products (no price) at the end either way.
	priceOrder := func(desc bool) func(a, b Item) int {
		return func(a, b Item) int {
			switch {
			case a.MinPriceCents == nil && b.MinPriceCents == nil:
				return 0
			case a.MinPriceCents == nil:
				return 1
			case b.MinPriceCents == nil:
				return -1
			case desc:
				return cmp.Compare(*b.MinPriceCents, *a.MinPriceCents)
			default:
				return cmp.Compare(*a.MinPriceCents, *b.MinPriceCents)
			}
		}
	}
	sorts := []struct {
		sort  string
		order func(a, b Item) int
	}{
		{SortPriceAsc, priceOrder(false)},
		{SortPriceDesc, priceOrder(true)},
	}
	for _, tt := range sorts {
		t.Run("sort "+tt.sort, func(t *testing.T) {
			var res Result
			getJSON(t, srv, "/products?limit=48&sort="+tt.sort, 200, &res)
			if !slices.IsSortedFunc(res.Items, tt.order) {
				t.Errorf("items not sorted by %s", tt.sort)
			}
		})
	}

	t.Run("pages don't overlap and cover everything", func(t *testing.T) {
		seen := map[string]bool{}
		for page := 1; ; page++ {
			var res Result
			getJSON(t, srv, "/products?sort=price_asc&limit=48&page="+strconv.Itoa(page), 200, &res)
			if res.Total != all.Total {
				t.Fatalf("page %d: total = %d, want %d", page, res.Total, all.Total)
			}
			if len(res.Items) == 0 {
				break
			}
			for _, it := range res.Items {
				if seen[it.Slug] {
					t.Fatalf("page %d repeats %s", page, it.Slug)
				}
				seen[it.Slug] = true
			}
		}
		if len(seen) != all.Total {
			t.Errorf("saw %d products across pages, want %d", len(seen), all.Total)
		}
	})

	t.Run("page past the end keeps the real total", func(t *testing.T) {
		var res Result
		getJSON(t, srv, "/products?page=400", 200, &res)
		if len(res.Items) != 0 || res.Total != all.Total {
			t.Fatalf("items = %d, total = %d; want 0 items and total %d", len(res.Items), res.Total, all.Total)
		}
	})

	t.Run("discount is computed from MSRP and rounds down", func(t *testing.T) {
		for _, it := range all.Items {
			if it.DiscountPercent == nil {
				continue
			}
			want := (*it.MSRPCents - *it.MinPriceCents) * 100 / *it.MSRPCents
			if *it.DiscountPercent != want || want <= 0 {
				t.Errorf("%s: discount %d, want %d", it.Slug, *it.DiscountPercent, want)
			}
		}
	})

	invalid := []string{
		"sort=cheapest",
		"kind=movie",
		"min_price=-5",
		"max_price=abc",
		"min_price=5000&max_price=1000",
		"page=0",
		"limit=1000",
	}
	for _, q := range invalid {
		t.Run("400 for "+q, func(t *testing.T) {
			var body httpx.ErrorBody
			getJSON(t, srv, "/products?"+q, http.StatusBadRequest, &body)
			if body.Error.Code != "invalid_param" || body.Error.Message == "" {
				t.Errorf("error = %+v", body.Error)
			}
		})
	}
}

func TestFacets(t *testing.T) {
	_, srv := seeded(t)

	var f Facets
	getJSON(t, srv, "/facets", 200, &f)
	var all Result
	getJSON(t, srv, "/products?limit=1", 200, &all)

	// Every product has exactly one platform, region and kind, so each
	// facet group's counts must add up to the catalog size.
	groups := map[string][]FacetValue{"platforms": f.Platforms, "regions": f.Regions, "kinds": f.Kinds}
	for name, values := range groups {
		sum := 0
		for _, v := range values {
			sum += v.Count
			if v.Value == "" || v.Label == "" {
				t.Errorf("%s: empty value or label: %+v", name, v)
			}
		}
		if sum != all.Total {
			t.Errorf("%s counts sum to %d, want %d", name, sum, all.Total)
		}
	}

	// A facet's count must equal what filtering by it returns.
	for _, p := range f.Platforms {
		var res Result
		getJSON(t, srv, "/products?limit=1&platform="+p.Value, 200, &res)
		if res.Total != p.Count {
			t.Errorf("platform %s: facet says %d, list returns %d", p.Value, p.Count, res.Total)
		}
	}

	if len(f.Sorts) == 0 {
		t.Error("no sort options")
	}
	if f.Price == nil || f.Price.MinCents <= 0 || f.Price.MinCents > f.Price.MaxCents {
		t.Errorf("price range = %+v", f.Price)
	}
}
