// Package seed fills the database with a deterministic demo catalog:
// platforms, regions, sellers, products (SKUs), offers, price history,
// digital keys and homepage content.
//
// "Deterministic" means a fixed random seed: every run produces the same
// products, prices and stock, so bugs and screenshots are reproducible.
package seed

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrAlreadySeeded is returned when products exist and Reset is false,
// so an accidental `make seed` can't wipe a database.
var ErrAlreadySeeded = errors.New("database already has products; run with -reset to wipe and reseed")

type Options struct {
	// Reset truncates all catalog, commerce and homepage tables first.
	// Users and sessions are kept so you stay logged in.
	Reset bool
}

type Stats struct {
	Products, Offers, Keys int
}

const steamCDN = "https://cdn.cloudflare.steamstatic.com/steam/apps"

func Run(ctx context.Context, pool *pgxpool.Pool, opts Options) (Stats, error) {
	var stats Stats

	// Everything happens in one transaction: either the whole demo catalog
	// is there, or none of it is.
	tx, err := pool.Begin(ctx)
	if err != nil {
		return stats, err
	}
	defer tx.Rollback(ctx) // no-op after a successful Commit

	if opts.Reset {
		if _, err := tx.Exec(ctx, `
			TRUNCATE platforms, regions, products, sellers, offers, offer_price_history,
			         digital_keys, carts, cart_items, orders, order_items, stripe_events,
			         home_blocks, banners, deals, collections, collection_items
			RESTART IDENTITY CASCADE`); err != nil {
			return stats, fmt.Errorf("truncate: %w", err)
		}
	} else {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM products`).Scan(&n); err != nil {
			return stats, err
		}
		if n > 0 {
			return stats, ErrAlreadySeeded
		}
	}

	rng := rand.New(rand.NewPCG(2027, 11)) // fixed seed → same data every run
	now := time.Now().UTC().Truncate(time.Hour)

	platformIDs, err := insertPlatforms(ctx, tx)
	if err != nil {
		return stats, err
	}
	regionIDs, err := insertRegions(ctx, tx)
	if err != nil {
		return stats, err
	}
	sellerIDs, err := insertSellers(ctx, tx)
	if err != nil {
		return stats, err
	}

	products, err := insertProducts(ctx, tx, platformIDs, regionIDs)
	if err != nil {
		return stats, err
	}
	stats.Products = len(products)

	offers, err := insertOffers(ctx, tx, rng, products, sellerIDs)
	if err != nil {
		return stats, err
	}
	stats.Offers = len(offers)

	if err := insertPriceHistory(ctx, tx, rng, offers, now); err != nil {
		return stats, err
	}
	stats.Keys, err = insertKeys(ctx, tx, rng, offers)
	if err != nil {
		return stats, err
	}

	if err := insertHomepage(ctx, tx, products, offers, now); err != nil {
		return stats, err
	}

	return stats, tx.Commit(ctx)
}

func insertPlatforms(ctx context.Context, tx pgx.Tx) (map[string]int16, error) {
	ids := map[string]int16{}
	for _, p := range platforms {
		var id int16
		if err := tx.QueryRow(ctx,
			`INSERT INTO platforms (slug, name) VALUES ($1, $2) RETURNING id`,
			p.Slug, p.Name).Scan(&id); err != nil {
			return nil, fmt.Errorf("insert platform %s: %w", p.Slug, err)
		}
		ids[p.Slug] = id
	}
	return ids, nil
}

func insertRegions(ctx context.Context, tx pgx.Tx) (map[string]int16, error) {
	ids := map[string]int16{}
	for _, r := range regions {
		var id int16
		if err := tx.QueryRow(ctx,
			`INSERT INTO regions (slug, name, activation_note) VALUES ($1, $2, $3) RETURNING id`,
			r.Slug, r.Name, r.Note).Scan(&id); err != nil {
			return nil, fmt.Errorf("insert region %s: %w", r.Slug, err)
		}
		ids[r.Slug] = id
	}
	return ids, nil
}

func insertSellers(ctx context.Context, tx pgx.Tx) ([]int32, error) {
	var ids []int32
	for _, s := range sellers {
		var id int32
		if err := tx.QueryRow(ctx,
			`INSERT INTO sellers (name, rating, sales_count, joined_at) VALUES ($1, $2, $3, $4) RETURNING id`,
			s.Name, s.Rating, s.Sales, s.JoinedAt).Scan(&id); err != nil {
			return nil, fmt.Errorf("insert seller %s: %w", s.Name, err)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// productRow is what later steps need to know about an inserted product.
type productRow struct {
	ID         int64
	Slug       string
	Game       gameSeed
	Platform   string
	Region     string
	IsFirstSKU bool // the game's first edition; used for homepage links
}

func insertProducts(ctx context.Context, tx pgx.Tx, platformIDs, regionIDs map[string]int16) ([]productRow, error) {
	var rows []productRow
	// pgx.Batch sends all INSERTs in one network round trip. This matters
	// when seeding Neon from a laptop: ~150 separate round trips are slow.
	batch := &pgx.Batch{}

	for _, g := range games {
		group := slugify(g.Title)
		for i, ed := range g.Editions {
			platformSlug, regionSlug, ok := strings.Cut(ed, "/")
			if !ok {
				return nil, fmt.Errorf("bad edition %q for %s", ed, g.Title)
			}
			p := platformBySlug(platformSlug)
			r := regionBySlug(regionSlug)
			title := skuTitle(g, p, r)
			slug := slugify(title)

			var cover *string
			if g.SteamAppID != 0 {
				// Steam has no portrait "library" art for DLCs (404), only the
				// landscape header; the frontend crops it to fit the card.
				art := "library_600x900.jpg"
				if g.Kind == "dlc" {
					art = "header.jpg"
				}
				u := fmt.Sprintf("%s/%d/%s", steamCDN, g.SteamAppID, art)
				cover = &u
			}
			var release *string
			if g.Release != "" {
				release = &g.Release
			}
			aliases := g.Aliases
			if aliases == nil {
				aliases = []string{}
			}

			batch.Queue(`
				INSERT INTO products (slug, title, description, cover_url, kind, platform_id, region_id,
				                      msrp_cents, game_group, search_aliases, seed_popularity, release_date)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
				RETURNING id`,
				slug, title, description(g, p, r), cover, g.Kind,
				platformIDs[platformSlug], regionIDs[regionSlug],
				g.MSRP, group, aliases, editionPopularity(g.Popularity, i), release)

			rows = append(rows, productRow{Slug: slug, Game: g, Platform: platformSlug, Region: regionSlug, IsFirstSKU: i == 0})
		}
	}

	br := tx.SendBatch(ctx, batch)
	for i := range rows {
		if err := br.QueryRow().Scan(&rows[i].ID); err != nil {
			br.Close()
			return nil, fmt.Errorf("insert product %s: %w", rows[i].Slug, err)
		}
	}
	return rows, br.Close()
}

type offerRow struct {
	ID         int64
	Product    productRow
	PriceCents int
	Active     bool
}

func insertOffers(ctx context.Context, tx pgx.Tx, rng *rand.Rand, products []productRow, sellerIDs []int32) ([]offerRow, error) {
	var rows []offerRow
	batch := &pgx.Batch{}

	for _, p := range products {
		// 2–6 different sellers per product.
		n := 2 + rng.IntN(5)
		picked := rng.Perm(len(sellerIDs))[:n]

		// Gift cards sell close to face value; games at a discount.
		lo, hi := 0.45, 0.90
		if p.Game.Kind == "gift_card" || p.Game.Kind == "subscription" {
			lo, hi = 0.90, 1.04
		}
		base := float64(p.Game.MSRP) * (lo + rng.Float64()*(hi-lo))

		for _, si := range picked {
			// Each seller is within ±12% of the base price.
			// Round to the nearest 10 cents, then subtract 1 so every price
			// ends in 9 (e.g. 30.49), like real store pricing.
			price := int(math.Round(base*(0.88+rng.Float64()*0.24)/10))*10 - 1
			price = max(price, 99)
			active := rng.Float64() > 0.05 // ~5% of offers are paused by the seller
			batch.Queue(`
				INSERT INTO offers (product_id, seller_id, price_cents, is_active)
				VALUES ($1, $2, $3, $4) RETURNING id`,
				p.ID, sellerIDs[si], price, active)
			rows = append(rows, offerRow{Product: p, PriceCents: price, Active: active})
		}
	}

	br := tx.SendBatch(ctx, batch)
	for i := range rows {
		if err := br.QueryRow().Scan(&rows[i].ID); err != nil {
			br.Close()
			return nil, fmt.Errorf("insert offer for %s: %w", rows[i].Product.Slug, err)
		}
	}
	return rows, br.Close()
}

// insertPriceHistory writes 8 weekly price points per offer that drift down
// to today's price, so the product-page sparkline has a realistic shape.
func insertPriceHistory(ctx context.Context, tx pgx.Tx, rng *rand.Rand, offers []offerRow, now time.Time) error {
	var rows [][]any
	for _, o := range offers {
		for week := 7; week >= 0; week-- {
			price := o.PriceCents
			if week > 0 {
				bump := 1 + float64(week)*rng.Float64()*0.03
				price = int(math.Round(float64(o.PriceCents) * bump))
			}
			rows = append(rows, []any{o.ID, price, now.AddDate(0, 0, -7*week)})
		}
	}
	// COPY is the fastest bulk-insert path in Postgres (~5k rows here).
	_, err := tx.CopyFrom(ctx, pgx.Identifier{"offer_price_history"},
		[]string{"offer_id", "price_cents", "recorded_at"}, pgx.CopyFromRows(rows))
	if err != nil {
		return fmt.Errorf("copy price history: %w", err)
	}
	return nil
}

func insertKeys(ctx context.Context, tx pgx.Tx, rng *rand.Rand, offers []offerRow) (int, error) {
	seen := map[string]bool{}
	var rows [][]any
	for _, o := range offers {
		// ~10% of offers are sold out, to exercise the out-of-stock UI.
		n := 0
		if rng.Float64() > 0.10 {
			n = 1 + rng.IntN(12)
		}
		for range n {
			code := keyCode(rng)
			for seen[code] {
				code = keyCode(rng)
			}
			seen[code] = true
			rows = append(rows, []any{o.ID, code})
		}
	}
	_, err := tx.CopyFrom(ctx, pgx.Identifier{"digital_keys"},
		[]string{"offer_id", "code"}, pgx.CopyFromRows(rows))
	if err != nil {
		return 0, fmt.Errorf("copy keys: %w", err)
	}
	return len(rows), nil
}

func insertHomepage(ctx context.Context, tx pgx.Tx, products []productRow, offers []offerRow, now time.Time) error {
	firstSKU := map[string]productRow{} // game title → its first edition
	for _, p := range products {
		if p.IsFirstSKU {
			firstSKU[p.Game.Title] = p
		}
	}

	// Banners: wide Steam "library hero" art, linking to the product page.
	for i, title := range []string{"Elden Ring", "Baldur's Gate 3", "Cyberpunk 2077"} {
		p := firstSKU[title]
		subtitle := map[string]string{
			"Elden Ring":      "Rise, Tarnished. Keys from verified sellers.",
			"Baldur's Gate 3": "Game of the Year. Gather your party.",
			"Cyberpunk 2077":  "Night City awaits — now with Phantom Liberty.",
		}[title]
		if _, err := tx.Exec(ctx, `
			INSERT INTO banners (title, subtitle, image_url, cta_label, cta_href, priority)
			VALUES ($1, $2, $3, 'Buy now', $4, $5)`,
			title, subtitle,
			fmt.Sprintf("%s/%d/library_hero.jpg", steamCDN, p.Game.SteamAppID),
			"/product/"+p.Slug, 10-i); err != nil {
			return fmt.Errorf("insert banner: %w", err)
		}
	}

	// Deals: the 8 active offers with the biggest discount vs MSRP,
	// at most one per game so the grid isn't repetitive.
	usedGame := map[string]bool{}
	dealCount := 0
	for _, o := range sortedByDiscount(offers) {
		if dealCount == 8 {
			break
		}
		if !o.Active || usedGame[o.Product.Game.Title] || o.Product.Game.Kind != "game" {
			continue
		}
		usedGame[o.Product.Game.Title] = true
		dealCount++
		if _, err := tx.Exec(ctx,
			`INSERT INTO deals (offer_id, badge, ends_at) VALUES ($1, 'Hot deal', $2)`,
			o.ID, now.AddDate(0, 0, 7)); err != nil {
			return fmt.Errorf("insert deal: %w", err)
		}
	}

	for _, c := range collectionSeeds {
		if _, err := tx.Exec(ctx, `INSERT INTO collections (slug, name) VALUES ($1, $2)`, c.Slug, c.Name); err != nil {
			return fmt.Errorf("insert collection: %w", err)
		}
		for pos, title := range c.Titles {
			p, ok := firstSKU[title]
			if !ok {
				return fmt.Errorf("collection %s: unknown game %q", c.Slug, title)
			}
			if _, err := tx.Exec(ctx,
				`INSERT INTO collection_items (collection_slug, product_id, position) VALUES ($1, $2, $3)`,
				c.Slug, p.ID, pos); err != nil {
				return fmt.Errorf("insert collection item: %w", err)
			}
		}
	}

	// The homepage layout. Reordering or disabling these rows changes the
	// homepage with no frontend deploy. Block types match Go providers
	// that are implemented on day 4.
	blocks := []struct {
		Type, Title, Config string
	}{
		{"hero_banner", "", `{}`},
		{"bestsellers", "Best sellers", `{"limit": 12}`},
		{"deals", "Hot deals", `{"limit": 8}`},
		{"collection", "Top RPGs", `{"collection": "top-rpg", "limit": 10}`},
		{"collection", "Indie gems", `{"collection": "indie-gems", "limit": 10}`},
	}
	for i, b := range blocks {
		if _, err := tx.Exec(ctx,
			`INSERT INTO home_blocks (position, type, title, config) VALUES ($1, $2, $3, $4)`,
			(i+1)*10, b.Type, b.Title, b.Config); err != nil {
			return fmt.Errorf("insert home block: %w", err)
		}
	}
	return nil
}

// ---- helpers ----

func platformBySlug(slug string) platformSeed {
	for _, p := range platforms {
		if p.Slug == slug {
			return p
		}
	}
	panic("unknown platform " + slug) // static seed data; a typo should fail loudly
}

func regionBySlug(slug string) regionSeed {
	for _, r := range regions {
		if r.Slug == slug {
			return r
		}
	}
	panic("unknown region " + slug)
}

// skuTitle builds an Eneba-style listing name.
func skuTitle(g gameSeed, p platformSeed, r regionSeed) string {
	switch g.Kind {
	case "gift_card", "subscription":
		return fmt.Sprintf("%s Key %s", g.Title, r.Label)
	default:
		return fmt.Sprintf("%s (%s) %s %s", g.Title, p.Device, p.KeyLabel, r.Label)
	}
}

func description(g gameSeed, p platformSeed, r regionSeed) string {
	return fmt.Sprintf("%s is %s. This is a digital %s for %s, delivered instantly after payment. %s",
		g.Title, genreBlurb[g.Genre], p.KeyLabel, p.Name, r.Note)
}

// The first edition of a game is the most popular; later ones less so.
func editionPopularity(base, editionIndex int) int {
	return max(base-editionIndex*8, 1)
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(s string) string {
	s = strings.ToLower(strings.ReplaceAll(s, "'", ""))
	return strings.Trim(nonSlug.ReplaceAllString(s, "-"), "-")
}

// Key alphabet without 0/O/1/I so codes are easy to read and type.
const keyAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func keyCode(rng *rand.Rand) string {
	var b strings.Builder
	for i := range 15 {
		if i > 0 && i%5 == 0 {
			b.WriteByte('-')
		}
		b.WriteByte(keyAlphabet[rng.IntN(len(keyAlphabet))])
	}
	return b.String() // e.g. 7KQ2M-XH4PZ-9RTNA
}

func discount(o offerRow) float64 {
	return 1 - float64(o.PriceCents)/float64(o.Product.Game.MSRP)
}

// sortedByDiscount returns a copy, biggest discount first. Stable sort keeps
// equal discounts in seed order, so the chosen deals are deterministic.
func sortedByDiscount(offers []offerRow) []offerRow {
	out := slices.Clone(offers)
	slices.SortStableFunc(out, func(a, b offerRow) int {
		return cmp.Compare(discount(b), discount(a))
	})
	return out
}
