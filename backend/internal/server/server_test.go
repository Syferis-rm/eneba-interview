package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Syferis-rm/eneba-interview/backend/internal/httpx"
	"github.com/Syferis-rm/eneba-interview/backend/internal/server"
	"github.com/Syferis-rm/eneba-interview/backend/internal/testdb"
)

// Tests the wiring: routes are mounted under /api/v1 and unknown paths get
// the shared JSON error shape, not chi's plain-text 404.
func TestRouter(t *testing.T) {
	srv := httptest.NewServer(server.New(server.Deps{DB: testdb.New(t)}))
	t.Cleanup(srv.Close)

	tests := []struct {
		path       string
		wantStatus int
	}{
		{"/api/v1/healthz", http.StatusOK},
		{"/api/v1/products", http.StatusOK},
		{"/api/v1/facets", http.StatusOK},
		{"/api/v1/search/suggest?q=elden", http.StatusOK},
		{"/api/v1/products?sort=nope", http.StatusBadRequest},
		{"/api/v1/products/no-such-game", http.StatusNotFound},
		{"/api/v1/products/no-such-game/offers", http.StatusNotFound},
		{"/api/v1/home", http.StatusOK},
		{"/api/v1/auth/me", http.StatusUnauthorized}, // RequireAuth is applied
		{"/api/v1/cart", http.StatusUnauthorized},
		{"/api/v1/orders", http.StatusUnauthorized},
		{"/api/v1/orders/00000000-0000-0000-0000-000000000000", http.StatusUnauthorized},
		{"/api/v1/does-not-exist", http.StatusNotFound},
		{"/healthz", http.StatusNotFound}, // only mounted under /api/v1
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			resp, err := http.Get(srv.URL + tt.path)
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tt.wantStatus)
			}
			if tt.wantStatus == http.StatusNotFound {
				var body httpx.ErrorBody
				if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
					t.Fatalf("404 is not JSON: %v", err)
				}
				if body.Error.Code != "not_found" {
					t.Errorf("error code = %q, want not_found", body.Error.Code)
				}
			}
		})
	}
}
