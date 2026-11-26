// Package search decides which products match a text query and how they
// rank. It produces SQL fragments; the catalog package puts them into its
// one product-list query, so header autocomplete and the store results can
// never disagree.
//
// Normalization ("Pokémon" → "pokemon", "gta v" → "gta 5") happens in the
// database function search_normalize (migration 00006), which is also used
// to build the stored search columns. Keeping the rule in one place means
// the query and the indexed text are always normalized the same way.
package search

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// SimilarityThreshold is the minimum pg_trgm word_similarity for a fuzzy
// match. Tuned against the ranking tests: 0.3 still catches two typos in a
// short title ("eldn rign" scores 0.38 against "elden ring …") while random
// strings score ~0.
const SimilarityThreshold = 0.3

// didYouMeanThreshold is looser than SimilarityThreshold: it only runs when
// nothing matched, and a weak suggestion is better than none.
const didYouMeanThreshold = 0.15

// MaxQueryLength caps the query before it reaches SQL. Titles are far
// shorter, and trigram work grows with input length.
const MaxQueryLength = 100

// Clean trims the raw query and caps its length (in characters, not bytes,
// so a multi-byte letter is never cut in half).
func Clean(raw string) string {
	q := strings.TrimSpace(raw)
	if utf8.RuneCountInString(q) > MaxQueryLength {
		q = string([]rune(q)[:MaxQueryLength])
	}
	return q
}

// Prepare normalizes the query and sets the fuzzy-match threshold for the
// rest of the transaction, in one round trip.
//
// The threshold is a session setting read by the <% operator. It must be
// the operator (not `word_similarity(...) > 0.3`) because only the operator
// can use the GIN index. set_config(..., true) is the function form of
// SET LOCAL: it resets at the end of the transaction, so it never leaks to
// other requests sharing the pooled connection.
//
// An empty result means the query had no letters or digits ("!!!").
func Prepare(ctx context.Context, tx pgx.Tx, q string) (string, error) {
	var normalized string
	err := tx.QueryRow(ctx,
		`SELECT search_normalize($1), set_config('pg_trgm.word_similarity_threshold', $2, true)`,
		q, fmt.Sprint(SimilarityThreshold),
	).Scan(&normalized, new(string))
	if err != nil {
		return "", fmt.Errorf("prepare search: %w", err)
	}
	return normalized, nil
}

// Match returns the WHERE condition for products matching the normalized
// query in placeholder q (e.g. "$1"). A product matches if its search text
// contains the query (covers prefixes, partial names and aliases) or is
// similar enough to it (covers typos). Both sides are served by the GIN
// trigram index, and the normalized query only contains [a-z0-9 ], so it
// is safe to put inside a LIKE pattern.
func Match(q string) string {
	return fmt.Sprintf(`(p.search_doc LIKE '%%' || %[1]s || '%%' OR %[1]s <%% p.search_doc)`, q)
}

// Score returns the relevance expression for ORDER BY. The integer part is
// a match tier, the fractional part (word similarity, 0..1) orders products
// within a tier:
//
//	3  exact: the game's name or one of its aliases equals the query
//	2  word prefix: some word of the title/aliases starts with the query
//	1  substring anywhere
//	0  fuzzy only (typos)
//
// Tiers come first so a typo-level match can never outrank a product whose
// name the user actually typed. Popularity breaks ties (see catalog).
func Score(q string) string {
	return fmt.Sprintf(`(
		CASE
			WHEN p.search_name = %[1]s
			  OR EXISTS (SELECT 1 FROM unnest(p.search_aliases) a WHERE search_normalize(a) = %[1]s) THEN 3
			WHEN ' ' || p.search_doc LIKE '%% ' || %[1]s || '%%' THEN 2
			WHEN p.search_doc LIKE '%%' || %[1]s || '%%' THEN 1
			ELSE 0
		END + word_similarity(%[1]s, p.search_doc))`, q)
}

// DidYouMean returns the game name closest to a query that found nothing,
// or "" if nothing is close. It compares against search_name (the game,
// not the SKU title), so the suggestion is "elden ring", not "elden ring pc
// steam key global". No index is used: this only runs on zero results, and
// there is one search_name per SKU.
func DidYouMean(ctx context.Context, tx pgx.Tx, normalized string) (string, error) {
	var name string
	err := tx.QueryRow(ctx, `
		SELECT search_name FROM products
		WHERE similarity(search_name, $1) >= $2
		ORDER BY similarity(search_name, $1) DESC, seed_popularity DESC
		LIMIT 1`, normalized, didYouMeanThreshold).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("did you mean: %w", err)
	}
	return name, nil
}

// LogZeroResults records a search that found nothing. Failing to log must
// never fail the search itself, so errors are only logged.
func LogZeroResults(ctx context.Context, db *pgxpool.Pool, raw, normalized string) {
	_, err := db.Exec(ctx,
		`INSERT INTO search_queries (q, normalized, result_count) VALUES ($1, $2, 0)`,
		raw, normalized)
	if err != nil {
		slog.Warn("log zero-result search", "err", err)
	}
}
