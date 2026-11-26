package catalog

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"

	"github.com/Syferis-rm/eneba-interview/backend/internal/search"
)

// Sort options. The labels are sent to the frontend by /facets, so the
// sort dropdown is backend-driven like the filters.
const (
	SortRelevance   = "relevance"
	SortBestselling = "bestselling"
	SortPriceAsc    = "price_asc"
	SortPriceDesc   = "price_desc"
	SortNewest      = "newest"
)

var sortOptions = []Option{
	{SortRelevance, "Relevance"},
	{SortBestselling, "Best selling"},
	{SortPriceAsc, "Price: low to high"},
	{SortPriceDesc, "Price: high to low"},
	{SortNewest, "Newest"},
}

// Product kinds, matching the CHECK constraint on products.kind.
var kindOptions = []Option{
	{"game", "Games"},
	{"dlc", "DLC"},
	{"gift_card", "Gift cards"},
	{"subscription", "Subscriptions"},
}

type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

const (
	DefaultLimit = 24 // 4 columns × 6 rows on desktop
	MaxLimit     = 48
	// Deep OFFSET pages get slow; nobody pages this far by hand.
	MaxPage = 500
)

// Params is a validated product-list request.
type Params struct {
	Q         string   // cleaned raw query; "" = no text search
	Platforms []string // platform slugs (OR within the list)
	Regions   []string
	Kinds     []string
	MinPrice  *int // cents, compared to the lowest in-stock offer
	MaxPrice  *int
	Sort      string
	Page      int
	Limit     int
}

// ParseParams validates the query string of GET /products. Multi-value
// filters are repeated keys (?platform=steam&platform=xbox), which is what
// URLSearchParams.getAll produces on the frontend.
//
// Unknown platform/region slugs are not an error: they simply match
// nothing, like any other filter. Unknown kinds and sorts are errors
// because they are a fixed list the client should know.
func ParseParams(v url.Values) (Params, error) {
	p := Params{
		Q:         search.Clean(v.Get("q")),
		Platforms: nonEmpty(v["platform"]),
		Regions:   nonEmpty(v["region"]),
		Kinds:     nonEmpty(v["kind"]),
		Sort:      v.Get("sort"),
		Page:      1,
		Limit:     DefaultLimit,
	}

	for _, k := range p.Kinds {
		if !hasOption(kindOptions, k) {
			return Params{}, fmt.Errorf("unknown kind %q", k)
		}
	}

	// Relevance only means something with a query, so it's the default only
	// then. Asking for relevance without a query falls back quietly instead
	// of erroring, because a shared link may have had its q removed.
	if p.Sort == "" || (p.Sort == SortRelevance && p.Q == "") {
		p.Sort = SortBestselling
		if p.Q != "" {
			p.Sort = SortRelevance
		}
	}
	if !hasOption(sortOptions, p.Sort) {
		return Params{}, fmt.Errorf("unknown sort %q", p.Sort)
	}

	var err error
	if p.MinPrice, err = optionalInt(v, "min_price", 0, 1<<31-1); err != nil {
		return Params{}, err
	}
	if p.MaxPrice, err = optionalInt(v, "max_price", 0, 1<<31-1); err != nil {
		return Params{}, err
	}
	if p.MinPrice != nil && p.MaxPrice != nil && *p.MinPrice > *p.MaxPrice {
		return Params{}, fmt.Errorf("min_price must not be greater than max_price")
	}

	if page, err := optionalInt(v, "page", 1, MaxPage); err != nil {
		return Params{}, err
	} else if page != nil {
		p.Page = *page
	}
	if limit, err := optionalInt(v, "limit", 1, MaxLimit); err != nil {
		return Params{}, err
	} else if limit != nil {
		p.Limit = *limit
	}
	return p, nil
}

func optionalInt(v url.Values, key string, lo, hi int) (*int, error) {
	s := v.Get(key)
	if s == "" {
		return nil, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < lo || n > hi {
		return nil, fmt.Errorf("%s must be a whole number between %d and %d", key, lo, hi)
	}
	return &n, nil
}

func nonEmpty(values []string) []string {
	return slices.DeleteFunc(slices.Clone(values), func(s string) bool { return s == "" })
}

func hasOption(opts []Option, value string) bool {
	return slices.ContainsFunc(opts, func(o Option) bool { return o.Value == value })
}
