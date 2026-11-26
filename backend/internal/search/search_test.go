package search_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Syferis-rm/eneba-interview/backend/internal/search"
	"github.com/Syferis-rm/eneba-interview/backend/internal/testdb"
)

// search_normalize lives in SQL (migration 00006), so it is tested by
// calling it in the real database.
func TestNormalize(t *testing.T) {
	pool := testdb.New(t)
	tests := []struct{ in, want string }{
		{"Elden Ring", "elden ring"},
		{"  ÉLDÉN   ring!!! ", "elden ring"},
		{"Baldur's Gate 3", "baldurs gate 3"},
		{"Baldur’s Gate 3", "baldurs gate 3"}, // typographic apostrophe
		{"Call of Duty: Modern Warfare III", "call of duty modern warfare 3"},
		{"Grand Theft Auto V", "grand theft auto 5"},
		{"gta v", "gta 5"},
		{"Diablo IV", "diablo 4"},
		{"vivid", "vivid"},                     // roman letters inside a word stay
		{"Xbox Series X|S", "xbox series x s"}, // x is not converted
		{"I Am Bread", "i am bread"},           // neither is i
		{"Pokémon", "pokemon"},
		{"!!!", ""},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			var got string
			if err := pool.QueryRow(context.Background(), `SELECT search_normalize($1)`, tt.in).Scan(&got); err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("search_normalize(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestClean(t *testing.T) {
	if got := search.Clean("  elden ring \n"); got != "elden ring" {
		t.Errorf("Clean trims: got %q", got)
	}
	long := strings.Repeat("é", search.MaxQueryLength+50)
	got := search.Clean(long)
	if n := len([]rune(got)); n != search.MaxQueryLength {
		t.Errorf("Clean caps at %d characters, got %d", search.MaxQueryLength, n)
	}
	if !strings.HasPrefix(long, got) {
		t.Error("Clean cut a multi-byte character in half")
	}
}
