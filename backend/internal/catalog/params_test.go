package catalog

import (
	"net/url"
	"strings"
	"testing"
)

// Pure parsing rules; no database needed.
func TestParseParams(t *testing.T) {
	tests := []struct {
		query    string
		wantSort string
		wantErr  string // substring; "" = no error
	}{
		{"", SortBestselling, ""},
		{"q=elden", SortRelevance, ""},
		{"q=elden&sort=price_asc", SortPriceAsc, ""},
		// A shared link that lost its q shouldn't break.
		{"sort=relevance", SortBestselling, ""},
		{"q=%20%20", SortBestselling, ""}, // whitespace-only q is no q
		{"sort=cheapest", "", "unknown sort"},
		{"kind=game&kind=movie", "", "unknown kind"},
		{"min_price=1.5", "", "min_price"},
		{"min_price=900&max_price=100", "", "greater than"},
		{"page=501", "", "page"},
		{"limit=0", "", "limit"},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			v, _ := url.ParseQuery(tt.query)
			p, err := ParseParams(v)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want it to mention %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if p.Sort != tt.wantSort {
				t.Errorf("sort = %q, want %q", p.Sort, tt.wantSort)
			}
		})
	}

	t.Run("empty repeated values are dropped", func(t *testing.T) {
		v, _ := url.ParseQuery("platform=&platform=steam")
		p, err := ParseParams(v)
		if err != nil || len(p.Platforms) != 1 || p.Platforms[0] != "steam" {
			t.Fatalf("platforms = %v, err = %v", p.Platforms, err)
		}
	})
}
