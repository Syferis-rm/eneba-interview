package cart_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Syferis-rm/eneba-interview/backend/internal/auth"
	"github.com/Syferis-rm/eneba-interview/backend/internal/cart"
	"github.com/Syferis-rm/eneba-interview/backend/internal/httpx"
	"github.com/Syferis-rm/eneba-interview/backend/internal/testdb"
)

func setup(t *testing.T) (*pgxpool.Pool, *httptest.Server) {
	t.Helper()
	pool := testdb.New(t)
	r := chi.NewRouter()
	r.Use(auth.LoadUser(pool))
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireAuth)
		r.Get("/cart", cart.GetHandler(pool))
		r.Put("/cart/items/{offerID}", cart.SetHandler(pool))
		r.Delete("/cart/items/{offerID}", cart.RemoveHandler(pool))
	})
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return pool, srv
}

// login creates a user with a session and returns the session token.
func login(t *testing.T, pool *pgxpool.Pool, email string) string {
	t.Helper()
	token, _, err := auth.CreateSession(context.Background(), pool, testdb.User(t, pool, email))
	if err != nil {
		t.Fatal(err)
	}
	return token
}

type client struct {
	t       *testing.T
	srv     *httptest.Server
	session string
}

func (c client) do(method, path, contentType, body string) *http.Response {
	c.t.Helper()
	req, err := http.NewRequest(method, c.srv.URL+path, bytes.NewBufferString(body))
	if err != nil {
		c.t.Fatal(err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if c.session != "" {
		req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: c.session})
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	c.t.Cleanup(func() { resp.Body.Close() })
	return resp
}

// set PUTs a quantity and returns the response.
func (c client) set(offerID int64, qty int) *http.Response {
	c.t.Helper()
	return c.do("PUT", fmt.Sprintf("/cart/items/%d", offerID), "application/json", fmt.Sprintf(`{"quantity": %d}`, qty))
}

func (c client) cart() cart.Cart {
	c.t.Helper()
	return decodeCart(c.t, c.do("GET", "/cart", "", ""))
}

func decodeCart(t *testing.T, resp *http.Response) cart.Cart {
	t.Helper()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var c cart.Cart
	if err := json.NewDecoder(resp.Body).Decode(&c); err != nil {
		t.Fatal(err)
	}
	return c
}

func errorCode(t *testing.T, resp *http.Response) string {
	t.Helper()
	var body httpx.ErrorBody
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("error body is not JSON: %v", err)
	}
	return body.Error.Code
}

func TestRequiresLogin(t *testing.T) {
	_, srv := setup(t)
	anon := client{t: t, srv: srv}
	for _, tt := range []struct{ method, path string }{
		{"GET", "/cart"}, {"PUT", "/cart/items/1"}, {"DELETE", "/cart/items/1"},
	} {
		if resp := anon.do(tt.method, tt.path, "application/json", `{"quantity":1}`); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s: status = %d, want 401", tt.method, tt.path, resp.StatusCode)
		}
	}
}

func TestAddUpdateRemove(t *testing.T) {
	pool, srv := setup(t)
	c := client{t, srv, login(t, pool, "a@example.com")}
	game := testdb.Offer(t, pool, "Game One", 1500, 5)
	other := testdb.Offer(t, pool, "Game Two", 999, 5)

	empty := c.cart()
	if len(empty.Items) != 0 || empty.CanCheckout || empty.TotalCents != 0 {
		t.Fatalf("new cart = %+v, want empty and not checkout-able", empty)
	}

	got := decodeCart(t, c.set(game, 2))
	if len(got.Items) != 1 || got.Items[0].Quantity != 2 || got.Items[0].LineTotalCents != 3000 {
		t.Fatalf("after add: %+v", got.Items)
	}
	if got.Items[0].Product.Title != "Game One" || got.Items[0].Seller.Name != "Seller of Game One" || got.Items[0].Stock != 5 {
		t.Errorf("item details = %+v", got.Items[0])
	}

	// PUT sets the quantity, it doesn't add to it: repeating is harmless.
	decodeCart(t, c.set(game, 3))
	got = decodeCart(t, c.set(game, 3))
	if got.Items[0].Quantity != 3 {
		t.Errorf("quantity after PUT 3 twice = %d, want 3", got.Items[0].Quantity)
	}

	got = decodeCart(t, c.set(other, 1))
	if got.TotalCents != 3*1500+999 || got.ItemCount != 4 || !got.CanCheckout {
		t.Errorf("total = %d, count = %d, can_checkout = %v; want 5499, 4, true", got.TotalCents, got.ItemCount, got.CanCheckout)
	}
	if got.Items[0].OfferID != game || got.Items[1].OfferID != other {
		t.Errorf("items not in the order they were added")
	}

	got = decodeCart(t, c.do("DELETE", fmt.Sprintf("/cart/items/%d", game), "", ""))
	if len(got.Items) != 1 || got.Items[0].OfferID != other {
		t.Errorf("after delete: %+v", got.Items)
	}
	// Deleting again is fine (idempotent).
	decodeCart(t, c.do("DELETE", fmt.Sprintf("/cart/items/%d", game), "", ""))
}

func TestInvalidRequests(t *testing.T) {
	pool, srv := setup(t)
	c := client{t, srv, login(t, pool, "a@example.com")}
	game := testdb.Offer(t, pool, "Game One", 1500, 2)
	paused := testdb.Offer(t, pool, "Paused Game", 1500, 2)
	if _, err := pool.Exec(context.Background(), `UPDATE offers SET is_active = false WHERE id = $1`, paused); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		resp       *http.Response
		wantStatus int
		wantCode   string
	}{
		{"zero", c.set(game, 0), 400, "invalid_input"},
		{"too many", c.set(game, cart.MaxQuantity+1), 400, "invalid_input"},
		{"more than in stock", c.set(game, 3), 409, "insufficient_stock"},
		{"unknown offer", c.set(999999, 1), 404, "not_found"},
		{"paused offer", c.set(paused, 1), 404, "not_found"},
		{"bad id", c.do("PUT", "/cart/items/abc", "application/json", `{"quantity":1}`), 400, "invalid_param"},
		{"not JSON", c.do("PUT", fmt.Sprintf("/cart/items/%d", game), "text/plain", `{"quantity":1}`), 415, "unsupported_media_type"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.resp.StatusCode != tt.wantStatus {
				t.Fatalf("status = %d, want %d", tt.resp.StatusCode, tt.wantStatus)
			}
			if code := errorCode(t, tt.resp); code != tt.wantCode {
				t.Errorf("code = %q, want %q", code, tt.wantCode)
			}
		})
	}
	if n := len(c.cart().Items); n != 0 {
		t.Errorf("failed requests left %d items in the cart", n)
	}
}

// The cart always shows the offer's current price and stock; the price at
// add time is only used for the "price changed" notice.
func TestCartReflectsCurrentOffer(t *testing.T) {
	pool, srv := setup(t)
	ctx := context.Background()
	c := client{t, srv, login(t, pool, "a@example.com")}
	game := testdb.Offer(t, pool, "Game One", 1500, 3)
	decodeCart(t, c.set(game, 2))

	if _, err := pool.Exec(ctx, `UPDATE offers SET price_cents = 1200 WHERE id = $1`, game); err != nil {
		t.Fatal(err)
	}
	got := c.cart()
	if it := got.Items[0]; !it.PriceChanged || it.UnitPriceCents != 1200 || got.TotalCents != 2400 {
		t.Errorf("after price drop: %+v total %d; want price_changed, 1200, 2400", it, got.TotalCents)
	}

	// Keys go elsewhere: now only 1 left for a line of 2.
	if _, err := pool.Exec(ctx, `DELETE FROM digital_keys WHERE id IN (
		SELECT id FROM digital_keys WHERE offer_id = $1 LIMIT 2)`, game); err != nil {
		t.Fatal(err)
	}
	got = c.cart()
	if got.CanCheckout || got.TotalCents != 0 || got.Items[0].Stock != 1 {
		t.Errorf("short line: can_checkout = %v, total = %d, stock = %d; want false, 0, 1",
			got.CanCheckout, got.TotalCents, got.Items[0].Stock)
	}
}

func TestCartsAreSeparate(t *testing.T) {
	pool, srv := setup(t)
	alice := client{t, srv, login(t, pool, "alice@example.com")}
	bob := client{t, srv, login(t, pool, "bob@example.com")}
	game := testdb.Offer(t, pool, "Game One", 1500, 3)

	decodeCart(t, alice.set(game, 1))
	if n := len(bob.cart().Items); n != 0 {
		t.Errorf("bob sees %d items from alice's cart", n)
	}
	// Bob deleting the same offer must not touch alice's cart.
	bob.do("DELETE", fmt.Sprintf("/cart/items/%d", game), "", "")
	if n := len(alice.cart().Items); n != 1 {
		t.Errorf("alice's cart has %d items after bob's delete, want 1", n)
	}
}
