package catalog

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Syferis-rm/eneba-interview/backend/internal/seed"
	"github.com/Syferis-rm/eneba-interview/backend/internal/testdb"
)

// seeded returns a test database loaded with the deterministic demo
// catalog, plus a test server exposing this package's handlers.
//
// The routes are mounted here rather than through server.New so this
// package's tests don't import the server package (which imports catalog).
func seeded(t *testing.T) (*pgxpool.Pool, *httptest.Server) {
	t.Helper()
	pool := testdb.New(t)
	if _, err := seed.Run(context.Background(), pool, seed.Options{}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	r := chi.NewRouter()
	r.Get("/products", ListHandler(pool))
	r.Get("/facets", FacetsHandler(pool))
	r.Get("/search/suggest", SuggestHandler(pool))
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return pool, srv
}

// getJSON GETs path, checks the status and decodes the body into out.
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
