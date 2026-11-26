package catalog

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// TestSearchRanking is the search quality suite: real queries a shopper
// might type, and the game that must come first. Run against the seeded
// catalog through the real HTTP handler, so it covers normalization,
// matching, ranking and JSON together.
func TestSearchRanking(t *testing.T) {
	_, srv := seeded(t)

	tests := []struct {
		name, q   string
		wantFirst string // slug prefix of the expected top result
	}{
		// exact and partial names
		{"exact name", "elden ring", "elden-ring-pc"},
		{"case and punctuation", "  ELDEN   ring!!! ", "elden-ring-pc"},
		{"prefix", "eld", "elden-ring-pc"},
		{"prefix of a later word", "knight", "hollow-knight"},
		{"name beats longer name with same prefix", "hades", "hades-pc"},
		{"base game beats its DLC", "cyberpunk 2077", "cyberpunk-2077-pc"},
		{"platform word narrows to that SKU", "elden ring xbox", "elden-ring-xbox"},

		// typos
		{"two typos", "eldn rign", "elden-ring-pc"},
		{"missing letter", "cyberpnk", "cyberpunk-2077-pc"},
		{"swapped letters", "grnad theft auto", "grand-theft-auto-v-pc"},
		{"typos in two words", "holow knigt", "hollow-knight"},
		{"typo after article", "the wtcher", "the-witcher-3"},

		// aliases
		{"alias", "gta", "grand-theft-auto-v-pc"},
		{"alias abbreviation", "rdr2", "red-dead-redemption-2"},
		{"short alias beats substring matches", "er", "elden-ring-pc"},
		{"alias with digits", "bg3", "baldurs-gate-3"},
		{"alias cod", "cod", "call-of-duty"},

		// numerals and apostrophes
		{"arabic for roman title", "hades 2", "hades-ii"},
		{"roman typed", "hades ii", "hades-ii"},
		{"gta 5", "gta 5", "grand-theft-auto-v-pc"},
		{"gta v", "gta v", "grand-theft-auto-v-pc"},
		{"diablo 4 → Diablo IV", "diablo 4", "diablo-iv"},
		{"apostrophe typed", "baldur's gate", "baldurs-gate-3"},
		{"apostrophe omitted", "baldurs gate", "baldurs-gate-3"},

		// accents
		{"accents ignored", "éldén ring", "elden-ring-pc"},

		// non-games
		{"gift card", "steam gift card", "steam-gift-card"},
		{"subscription alias", "game pass", "xbox-game-pass"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var res Result
			getJSON(t, srv, "/products?q="+url.QueryEscape(tt.q), 200, &res)
			if len(res.Items) == 0 {
				t.Fatalf("q=%q: no results", tt.q)
			}
			if got := res.Items[0].Slug; !strings.HasPrefix(got, tt.wantFirst) {
				t.Errorf("q=%q: first = %s, want %s… (top 3: %s)", tt.q, got, tt.wantFirst, top(res.Items, 3))
			}
			if res.Sort != SortRelevance {
				t.Errorf("sort = %q, want relevance by default when q is set", res.Sort)
			}
		})
	}
}

func top(items []Item, n int) string {
	var s []string
	for i := 0; i < n && i < len(items); i++ {
		s = append(s, items[i].Slug)
	}
	return strings.Join(s, ", ")
}

func TestSearchNoResults(t *testing.T) {
	pool, srv := seeded(t)

	t.Run("garbage finds nothing and is logged", func(t *testing.T) {
		var res Result
		getJSON(t, srv, "/products?q=xqzjvw", 200, &res)
		if res.Total != 0 || len(res.Items) != 0 {
			t.Fatalf("total = %d, want 0", res.Total)
		}
		var n int
		if err := pool.QueryRow(context.Background(),
			`SELECT count(*) FROM search_queries WHERE normalized = 'xqzjvw' AND result_count = 0`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Errorf("logged %d zero-result rows, want 1", n)
		}
	})

	t.Run("punctuation only matches nothing", func(t *testing.T) {
		var res Result
		getJSON(t, srv, "/products?q="+url.QueryEscape("!!! ??"), 200, &res)
		if res.Total != 0 {
			t.Fatalf("total = %d, want 0", res.Total)
		}
	})

	// Typos too far off for the 0.3 match threshold, but close enough to one
	// game's name for a suggestion. Most typos never get here: fuzzy
	// matching already finds them, so "did you mean" is the last resort.
	for _, tt := range []struct{ q, want string }{
		{"hllw knght", "hollow knight"},
		{"lithel compeny", "lethal company"},
	} {
		t.Run("did you mean "+tt.want, func(t *testing.T) {
			var res Result
			getJSON(t, srv, "/products?q="+url.QueryEscape(tt.q), 200, &res)
			if res.Total != 0 {
				t.Fatalf("q=%q matched %d products; the test needs a zero-result typo", tt.q, res.Total)
			}
			if res.DidYouMean == nil || *res.DidYouMean != tt.want {
				t.Fatalf("q=%q: did_you_mean = %v, want %q", tt.q, res.DidYouMean, tt.want)
			}
		})
	}

	t.Run("gibberish gets no suggestion", func(t *testing.T) {
		var res Result
		getJSON(t, srv, "/products?q=xqzjvw", 200, &res)
		if res.DidYouMean != nil {
			t.Errorf("did_you_mean = %q, want none", *res.DidYouMean)
		}
	})

	t.Run("no did-you-mean when filters excluded the match", func(t *testing.T) {
		var res Result
		// No products are seeded for the UK region, so any query is empty.
		getJSON(t, srv, "/products?q=elden+ring&region=united-kingdom", 200, &res)
		if res.Total != 0 {
			t.Fatalf("total = %d, want 0", res.Total)
		}
		if res.DidYouMean != nil {
			t.Errorf("did_you_mean = %q, want none", *res.DidYouMean)
		}
	})
}

func TestSuggest(t *testing.T) {
	_, srv := seeded(t)

	t.Run("same top hit as the store", func(t *testing.T) {
		for _, q := range []string{"eldn", "gta 5", "witcher", "cod"} {
			var sug SuggestResponse
			var store Result
			getJSON(t, srv, "/search/suggest?q="+url.QueryEscape(q), 200, &sug)
			getJSON(t, srv, "/products?q="+url.QueryEscape(q), 200, &store)
			if len(sug.Items) == 0 || len(sug.Items) > SuggestLimit {
				t.Fatalf("q=%q: %d suggestions, want 1..%d", q, len(sug.Items), SuggestLimit)
			}
			for i := range sug.Items {
				if sug.Items[i].Slug != store.Items[i].Slug {
					t.Errorf("q=%q: suggestion %d = %s, store has %s", q, i, sug.Items[i].Slug, store.Items[i].Slug)
				}
			}
		}
	})

	t.Run("empty query returns an empty list, not an error", func(t *testing.T) {
		var sug SuggestResponse
		getJSON(t, srv, "/search/suggest?q=%20%20", 200, &sug)
		if sug.Items == nil || len(sug.Items) != 0 {
			t.Fatalf("items = %v, want []", sug.Items)
		}
	})

	t.Run("very long query is capped, not rejected", func(t *testing.T) {
		var sug SuggestResponse
		getJSON(t, srv, "/search/suggest?q="+strings.Repeat("a", 5000), 200, &sug)
	})
}

// TestSearchUsesIndex checks the trigram index serves the search query at
// realistic catalog size. Below roughly 50k products Postgres correctly
// prefers a sequential scan (reading a few hundred pages beats any index),
// so we add 100k filler products, inside a transaction that is rolled back.
func TestSearchUsesIndex(t *testing.T) {
	if testing.Short() {
		t.Skip("inserts 100k rows")
	}
	pool, _ := seeded(t)
	ctx := context.Background()

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)

	// Word-like titles ("Iron Odyssey 4821") so trigram statistics look
	// like a real catalog, not random hex.
	if _, err := tx.Exec(ctx, `
		INSERT INTO products (slug, title, kind, platform_id, region_id, game_group)
		SELECT 'filler-' || g,
		       (ARRAY['Dark','Lost','Iron','Star','Shadow','Last','Space','Dragon','Night','Wild','Crystal','Silent'])[1 + g % 12]
		       || ' ' ||
		       (ARRAY['Legends','Kingdom','Hunter','Odyssey','Frontier','Empire','Tactics','Racer','Saga','Protocol','Harbor'])[1 + (g / 12) % 11]
		       || ' ' || g,
		       'game', (SELECT min(id) FROM platforms), (SELECT min(id) FROM regions), 'filler-' || g
		FROM generate_series(1, 100000) g`); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `ANALYZE products`); err != nil {
		t.Fatal(err)
	}

	for _, q := range []string{"eldn rign", "cyberpunk"} {
		p := Params{Q: q, Sort: SortRelevance, Page: 1, Limit: DefaultLimit}
		sql, args := buildQuery(p, q).listSQL(p.Limit, 0)
		rows, err := tx.Query(ctx, "EXPLAIN "+sql, args...)
		if err != nil {
			t.Fatal(err)
		}
		lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		plan := strings.Join(lines, "\n")
		if !strings.Contains(plan, "products_search_doc_trgm_idx") {
			t.Errorf("q=%q: plan does not use the trigram index:\n%s", q, plan)
		}
	}
}
