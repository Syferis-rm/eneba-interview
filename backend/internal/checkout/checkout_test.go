package checkout_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stripe/stripe-go/v87/webhook"

	"github.com/Syferis-rm/eneba-interview/backend/internal/auth"
	"github.com/Syferis-rm/eneba-interview/backend/internal/cart"
	"github.com/Syferis-rm/eneba-interview/backend/internal/checkout"
	"github.com/Syferis-rm/eneba-interview/backend/internal/orders"
	"github.com/Syferis-rm/eneba-interview/backend/internal/testdb"
)

const secret = "whsec_test_secret"

// fakePayments stands in for Stripe. It records every session request so
// tests can check what we'd have charged.
type fakePayments struct {
	mu        sync.Mutex
	created   map[string]checkout.SessionRequest // by session id
	createErr error
	// What ExpireSession reports; "" means expired.
	expireStatus string
	expired      []string
}

func newFake() *fakePayments {
	return &fakePayments{created: map[string]checkout.SessionRequest{}}
}

func (f *fakePayments) CreateSession(_ context.Context, req checkout.SessionRequest) (checkout.Session, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.createErr != nil {
		return checkout.Session{}, f.createErr
	}
	id := fmt.Sprintf("cs_test_%d", len(f.created)+1)
	f.created[id] = req
	return checkout.Session{ID: id, URL: "https://checkout.stripe.test/" + id}, nil
}

func (f *fakePayments) ExpireSession(_ context.Context, id string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.expired = append(f.expired, id)
	if f.expireStatus != "" {
		return f.expireStatus, nil
	}
	return checkout.SessionExpired, nil
}

func (f *fakePayments) session(t *testing.T, id string) checkout.SessionRequest {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	req, ok := f.created[id]
	if !ok {
		t.Fatalf("no stripe session %s was created", id)
	}
	return req
}

type env struct {
	t    *testing.T
	pool *pgxpool.Pool
	srv  *httptest.Server
	pay  *fakePayments
}

func setup(t *testing.T) *env {
	t.Helper()
	pool := testdb.New(t)
	pay := newFake()
	h := checkout.Handlers{DB: pool, Payments: pay, WebhookSecret: secret, FrontendURL: "http://shop.test"}
	// Mounted like server.New does.
	r := chi.NewRouter()
	r.Use(auth.LoadUser(pool))
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireAuth)
		r.Put("/cart/items/{offerID}", cart.SetHandler(pool))
		r.Get("/cart", cart.GetHandler(pool))
		r.Post("/checkout", h.Start)
		r.Get("/orders", orders.ListHandler(pool))
		r.Get("/orders/{id}", orders.GetHandler(pool))
		r.Post("/orders/{id}/cancel", h.Cancel)
	})
	r.Post("/webhooks/stripe", h.Webhook)
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)
	return &env{t, pool, srv, pay}
}

type shopper struct {
	e       *env
	userID  string
	session string
}

func (e *env) shopper(email string) shopper {
	e.t.Helper()
	id := testdb.User(e.t, e.pool, email)
	token, _, err := auth.CreateSession(context.Background(), e.pool, id)
	if err != nil {
		e.t.Fatal(err)
	}
	return shopper{e, id, token}
}

func (s shopper) do(method, path string, body string) *http.Response {
	s.e.t.Helper()
	req, err := http.NewRequest(method, s.e.srv.URL+path, bytes.NewBufferString(body))
	if err != nil {
		s.e.t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if s.session != "" {
		req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: s.session})
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		s.e.t.Fatal(err)
	}
	s.e.t.Cleanup(func() { resp.Body.Close() })
	return resp
}

func (s shopper) add(offerID int64, qty int) {
	s.e.t.Helper()
	resp := s.do("PUT", fmt.Sprintf("/cart/items/%d", offerID), fmt.Sprintf(`{"quantity":%d}`, qty))
	if resp.StatusCode != http.StatusOK {
		s.e.t.Fatalf("add to cart: status %d", resp.StatusCode)
	}
}

// checkout POSTs /checkout and expects success.
func (s shopper) checkout() checkout.Result {
	s.e.t.Helper()
	resp := s.do("POST", "/checkout", "{}")
	if resp.StatusCode != http.StatusOK {
		s.e.t.Fatalf("checkout: status %d, want 200", resp.StatusCode)
	}
	var res checkout.Result
	decode(s.e.t, resp, &res)
	return res
}

func (s shopper) order(id string) orders.Order {
	s.e.t.Helper()
	resp := s.do("GET", "/orders/"+id, "")
	if resp.StatusCode != http.StatusOK {
		s.e.t.Fatalf("get order: status %d", resp.StatusCode)
	}
	var o orders.Order
	decode(s.e.t, resp, &o)
	return o
}

func decode(t *testing.T, resp *http.Response, v any) {
	t.Helper()
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		t.Fatal(err)
	}
}

// sessionID returns the Stripe session saved on an order.
func (e *env) sessionID(orderID string) string {
	e.t.Helper()
	var id string
	if err := e.pool.QueryRow(context.Background(),
		`SELECT stripe_session_id FROM orders WHERE id = $1`, orderID).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) status(orderID string) string {
	e.t.Helper()
	var s string
	if err := e.pool.QueryRow(context.Background(), `SELECT status FROM orders WHERE id = $1`, orderID).Scan(&s); err != nil {
		e.t.Fatal(err)
	}
	return s
}

func (e *env) keysByStatus(orderID string) map[string]int {
	e.t.Helper()
	rows, err := e.pool.Query(context.Background(),
		`SELECT status, count(*) FROM digital_keys WHERE order_id = $1 GROUP BY status`, orderID)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var s string
		var n int
		if err := rows.Scan(&s, &n); err != nil {
			e.t.Fatal(err)
		}
		out[s] = n
	}
	return out
}

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatal(err)
	}
}

// event is a checkout.session.* webhook body, the way Stripe sends it.
type event struct {
	id, typ, orderID, sessionID, paymentStatus string
	amount                                     int
	currency                                   string
}

// webhook signs and POSTs the event, like Stripe does.
func (e *env) webhook(ev event) *http.Response {
	e.t.Helper()
	if ev.paymentStatus == "" {
		ev.paymentStatus = "paid"
	}
	if ev.currency == "" {
		ev.currency = "eur"
	}
	payload, _ := json.Marshal(map[string]any{
		"id": ev.id, "object": "event", "type": ev.typ,
		"data": map[string]any{"object": map[string]any{
			"id": ev.sessionID, "object": "checkout.session",
			"client_reference_id": ev.orderID, "payment_status": ev.paymentStatus,
			"amount_total": ev.amount, "currency": ev.currency,
		}},
	})
	signed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{
		Payload: payload, Secret: secret, Timestamp: time.Now(), Scheme: "v1",
	})
	return e.postWebhook(payload, signed.Header)
}

func (e *env) postWebhook(payload []byte, signature string) *http.Response {
	e.t.Helper()
	req, _ := http.NewRequest("POST", e.srv.URL+"/webhooks/stripe", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Stripe-Signature", signature)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { resp.Body.Close() })
	return resp
}

// paid delivers checkout.session.completed for an order and expects 200.
func (e *env) paid(eventID, orderID string, amount int) {
	e.t.Helper()
	resp := e.webhook(event{id: eventID, typ: "checkout.session.completed", orderID: orderID,
		sessionID: e.sessionID(orderID), amount: amount})
	if resp.StatusCode != http.StatusOK {
		e.t.Fatalf("webhook: status %d, want 200", resp.StatusCode)
	}
}

// The whole happy path: cart → checkout → Stripe → webhook → keys.
func TestCheckoutToKeys(t *testing.T) {
	e := setup(t)
	buyer := e.shopper("buyer@example.com")
	game := testdb.Offer(t, e.pool, "Game One", 1500, 5)
	dlc := testdb.Offer(t, e.pool, "Game Two", 499, 2)
	buyer.add(game, 2)
	buyer.add(dlc, 1)

	// The seller cuts the price after it was added: checkout must charge
	// the current database price, not the one stored in the cart.
	e.exec(`UPDATE offers SET price_cents = 1400 WHERE id = $1`, game)
	wantTotal := 2*1400 + 499

	res := buyer.checkout()
	sessID := e.sessionID(res.OrderID)
	if res.CheckoutURL != "https://checkout.stripe.test/"+sessID {
		t.Errorf("checkout_url = %q", res.CheckoutURL)
	}

	t.Run("pending order holds reserved keys", func(t *testing.T) {
		var total int
		var expiresAt time.Time
		if err := e.pool.QueryRow(context.Background(),
			`SELECT total_cents, expires_at FROM orders WHERE id = $1`, res.OrderID).Scan(&total, &expiresAt); err != nil {
			t.Fatal(err)
		}
		if total != wantTotal {
			t.Errorf("order total = %d, want %d", total, wantTotal)
		}
		if got := e.keysByStatus(res.OrderID); got["reserved"] != 3 || len(got) != 1 {
			t.Errorf("order keys = %v, want 3 reserved", got)
		}
		if testdb.AvailableKeys(t, e.pool, game) != 3 || testdb.AvailableKeys(t, e.pool, dlc) != 1 {
			t.Error("reserved keys still count as stock")
		}
		if remaining := time.Until(expiresAt); remaining < checkout.ReservationTTL-time.Minute || remaining > checkout.ReservationTTL {
			t.Errorf("reservation ends in %v, want about %v", remaining, checkout.ReservationTTL)
		}

		// What Stripe was asked to charge.
		req := e.pay.session(t, sessID)
		sum := 0
		for _, it := range req.Items {
			sum += it.UnitPriceCents * it.Quantity
		}
		if sum != wantTotal || len(req.Items) != 2 {
			t.Errorf("stripe line items = %+v (sum %d), want 2 lines summing to %d", req.Items, sum, wantTotal)
		}
		// The payment page closes before the keys are released.
		if gap := expiresAt.Sub(req.ExpiresAt); gap != checkout.SessionMargin {
			t.Errorf("session expires %v before the reservation, want %v", gap, checkout.SessionMargin)
		}
		if req.SuccessURL != "http://shop.test/checkout/success?order="+res.OrderID ||
			req.CancelURL != "http://shop.test/checkout/cancel?order="+res.OrderID {
			t.Errorf("return URLs = %q, %q", req.SuccessURL, req.CancelURL)
		}

		// No keys shown before payment.
		o := buyer.order(res.OrderID)
		if o.Status != "pending" || len(o.Items[0].Keys) != 0 {
			t.Errorf("pending order shows status %q with %d keys", o.Status, len(o.Items[0].Keys))
		}
	})

	var salesBefore int
	if err := e.pool.QueryRow(context.Background(),
		`SELECT sales_count FROM sellers s JOIN offers o ON o.seller_id = s.id WHERE o.id = $1`, game).Scan(&salesBefore); err != nil {
		t.Fatal(err)
	}

	e.paid("evt_paid", res.OrderID, wantTotal)

	t.Run("payment fulfils the order", func(t *testing.T) {
		if s := e.status(res.OrderID); s != "fulfilled" {
			t.Fatalf("status = %q, want fulfilled", s)
		}
		if got := e.keysByStatus(res.OrderID); got["sold"] != 3 || len(got) != 1 {
			t.Errorf("order keys = %v, want 3 sold", got)
		}
		o := buyer.order(res.OrderID)
		if o.PaidAt == nil || len(o.Items) != 2 || len(o.Items[0].Keys) != 2 || len(o.Items[1].Keys) != 1 {
			t.Fatalf("order = %+v, want paid with 2 + 1 keys", o)
		}
		// Snapshot price, not today's.
		if o.Items[0].UnitPriceCents != 1400 {
			t.Errorf("order item price = %d, want 1400", o.Items[0].UnitPriceCents)
		}
		if n := len(buyerCart(t, buyer).Items); n != 0 {
			t.Errorf("cart still has %d items after purchase", n)
		}
	})

	t.Run("duplicate webhook is a no-op", func(t *testing.T) {
		e.paid("evt_paid", res.OrderID, wantTotal)
		var sales int
		if err := e.pool.QueryRow(context.Background(),
			`SELECT sales_count FROM sellers s JOIN offers o ON o.seller_id = s.id WHERE o.id = $1`, game).Scan(&sales); err != nil {
			t.Fatal(err)
		}
		if sales != salesBefore+2 {
			t.Errorf("seller sales = %d, want %d (counted once)", sales, salesBefore+2)
		}
	})

	t.Run("order detail is private and uncached", func(t *testing.T) {
		resp := buyer.do("GET", "/orders/"+res.OrderID, "")
		if cc := resp.Header.Get("Cache-Control"); cc != "no-store" {
			t.Errorf("Cache-Control = %q, want no-store", cc)
		}
		other := e.shopper("other@example.com")
		if resp := other.do("GET", "/orders/"+res.OrderID, ""); resp.StatusCode != http.StatusNotFound {
			t.Errorf("another user's order: status %d, want 404", resp.StatusCode)
		}
		if resp := buyer.do("GET", "/orders/not-a-uuid", ""); resp.StatusCode != http.StatusNotFound {
			t.Errorf("malformed id: status %d, want 404", resp.StatusCode)
		}
		var list struct{ Orders []orders.Summary }
		decode(t, other.do("GET", "/orders", ""), &list)
		if len(list.Orders) != 0 {
			t.Errorf("other user lists %d orders, want 0", len(list.Orders))
		}
		decode(t, buyer.do("GET", "/orders", ""), &list)
		if len(list.Orders) != 1 || list.Orders[0].ItemCount != 3 || list.Orders[0].TotalCents != wantTotal {
			t.Errorf("buyer's orders = %+v", list.Orders)
		}
	})
}

func buyerCart(t *testing.T, s shopper) cart.Cart {
	t.Helper()
	var c cart.Cart
	decode(t, s.do("GET", "/cart", ""), &c)
	return c
}

func TestCheckoutRejections(t *testing.T) {
	e := setup(t)

	t.Run("not logged in", func(t *testing.T) {
		anon := shopper{e: e}
		if resp := anon.do("POST", "/checkout", "{}"); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("status %d, want 401", resp.StatusCode)
		}
	})

	t.Run("empty cart", func(t *testing.T) {
		s := e.shopper("empty@example.com")
		if resp := s.do("POST", "/checkout", "{}"); resp.StatusCode != http.StatusBadRequest {
			t.Errorf("status %d, want 400", resp.StatusCode)
		}
	})

	t.Run("not enough keys", func(t *testing.T) {
		s := e.shopper("short@example.com")
		plenty := testdb.Offer(t, e.pool, "Plenty", 1000, 5)
		scarce := testdb.Offer(t, e.pool, "Scarce", 1000, 3)
		s.add(plenty, 1)
		s.add(scarce, 3)
		// Two keys go to someone else after it was added to the cart.
		e.exec(`DELETE FROM digital_keys WHERE id IN (SELECT id FROM digital_keys WHERE offer_id = $1 LIMIT 2)`, scarce)

		resp := s.do("POST", "/checkout", "{}")
		if resp.StatusCode != http.StatusConflict {
			t.Fatalf("status %d, want 409", resp.StatusCode)
		}
		var body struct {
			Error struct {
				Code  string
				Items []checkout.Shortage
			}
		}
		decode(t, resp, &body)
		if body.Error.Code != "insufficient_stock" || len(body.Error.Items) != 1 ||
			body.Error.Items[0] != (checkout.Shortage{OfferID: scarce, Title: "Scarce", Requested: 3, Available: 1}) {
			t.Errorf("409 body = %+v", body.Error)
		}
		// All or nothing: the line that was fine reserved nothing either.
		if testdb.AvailableKeys(t, e.pool, plenty) != 5 || testdb.AvailableKeys(t, e.pool, scarce) != 1 {
			t.Error("a failed checkout reserved keys")
		}
		var n int
		e.pool.QueryRow(context.Background(), `SELECT count(*) FROM orders WHERE user_id = $1`, s.userID).Scan(&n)
		if n != 0 {
			t.Errorf("a failed checkout created %d orders", n)
		}
	})

	t.Run("paused offer", func(t *testing.T) {
		s := e.shopper("paused@example.com")
		o := testdb.Offer(t, e.pool, "Paused", 1000, 5)
		s.add(o, 1)
		e.exec(`UPDATE offers SET is_active = false WHERE id = $1`, o)
		if resp := s.do("POST", "/checkout", "{}"); resp.StatusCode != http.StatusConflict {
			t.Errorf("status %d, want 409", resp.StatusCode)
		}
	})

	t.Run("stripe down releases the keys", func(t *testing.T) {
		s := e.shopper("stripe-down@example.com")
		o := testdb.Offer(t, e.pool, "Stripe Down", 1000, 2)
		s.add(o, 2)
		e.pay.createErr = errors.New("stripe unavailable")
		defer func() { e.pay.createErr = nil }()

		if resp := s.do("POST", "/checkout", "{}"); resp.StatusCode != http.StatusBadGateway {
			t.Fatalf("status %d, want 502", resp.StatusCode)
		}
		if testdb.AvailableKeys(t, e.pool, o) != 2 {
			t.Error("keys stayed reserved after Stripe failed")
		}
		var status string
		e.pool.QueryRow(context.Background(), `SELECT status FROM orders WHERE user_id = $1`, s.userID).Scan(&status)
		if status != "failed" {
			t.Errorf("order status = %q, want failed", status)
		}
	})

	t.Run("payments not configured", func(t *testing.T) {
		h := checkout.Handlers{DB: e.pool}
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "/checkout", bytes.NewBufferString("{}"))
		r.Header.Set("Content-Type", "application/json")
		h.Start(w, r)
		if w.Code != http.StatusServiceUnavailable {
			t.Errorf("status %d, want 503", w.Code)
		}
	})
}

func TestWebhook(t *testing.T) {
	e := setup(t)

	// Each case gets a fresh pending order for 2 keys at 1000.
	newOrder := func(t *testing.T, name string) (string, int64) {
		t.Helper()
		s := e.shopper(name + "@example.com")
		o := testdb.Offer(t, e.pool, name, 1000, 2)
		s.add(o, 2)
		return s.checkout().OrderID, o
	}

	t.Run("bad signature", func(t *testing.T) {
		resp := e.postWebhook([]byte(`{"id":"evt_x","type":"checkout.session.completed"}`), "t=1,v1=deadbeef")
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("status %d, want 400", resp.StatusCode)
		}
	})

	t.Run("not configured", func(t *testing.T) {
		h := checkout.Handlers{DB: e.pool}
		w := httptest.NewRecorder()
		h.Webhook(w, httptest.NewRequest("POST", "/webhooks/stripe", nil))
		if w.Code != http.StatusServiceUnavailable {
			t.Errorf("status %d, want 503", w.Code)
		}
	})

	t.Run("expired session releases keys, a late payment can't revive it", func(t *testing.T) {
		orderID, offer := newOrder(t, "Expiring")
		resp := e.webhook(event{id: "evt_exp", typ: "checkout.session.expired", orderID: orderID, sessionID: e.sessionID(orderID)})
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status %d", resp.StatusCode)
		}
		if e.status(orderID) != "expired" || testdb.AvailableKeys(t, e.pool, offer) != 2 {
			t.Fatalf("after expiry: status %q, %d available", e.status(orderID), testdb.AvailableKeys(t, e.pool, offer))
		}
		e.paid("evt_late", orderID, 2000)
		if e.status(orderID) != "expired" || testdb.AvailableKeys(t, e.pool, offer) != 2 {
			t.Error("a payment after expiry changed the order or its keys")
		}
	})

	t.Run("wrong amount is not fulfilled", func(t *testing.T) {
		orderID, _ := newOrder(t, "Wrong Amount")
		e.paid("evt_wrong", orderID, 1)
		if s := e.status(orderID); s != "pending" {
			t.Errorf("status = %q, want pending", s)
		}
	})

	t.Run("async payment waits for the money", func(t *testing.T) {
		orderID, offer := newOrder(t, "Async")
		sess := e.sessionID(orderID)
		e.webhook(event{id: "evt_async1", typ: "checkout.session.completed", orderID: orderID, sessionID: sess, paymentStatus: "unpaid", amount: 2000})
		if s := e.status(orderID); s != "pending" {
			t.Fatalf("unpaid completion: status %q, want pending", s)
		}
		e.webhook(event{id: "evt_async2", typ: "checkout.session.async_payment_succeeded", orderID: orderID, sessionID: sess, amount: 2000})
		if s := e.status(orderID); s != "fulfilled" {
			t.Errorf("after async success: status %q, want fulfilled", s)
		}
		if testdb.AvailableKeys(t, e.pool, offer) != 0 {
			t.Error("keys went back on sale")
		}
	})

	t.Run("async failure releases keys", func(t *testing.T) {
		orderID, offer := newOrder(t, "Async Fail")
		e.webhook(event{id: "evt_asyncf", typ: "checkout.session.async_payment_failed", orderID: orderID, sessionID: e.sessionID(orderID)})
		if e.status(orderID) != "failed" || testdb.AvailableKeys(t, e.pool, offer) != 2 {
			t.Error("failed async payment kept the keys")
		}
	})

	t.Run("unknown order and other events are acknowledged", func(t *testing.T) {
		for _, ev := range []event{
			{id: "evt_foreign", typ: "checkout.session.completed", orderID: "not-ours", amount: 100},
			{id: "evt_ghost", typ: "checkout.session.completed", orderID: "00000000-0000-0000-0000-000000000000", amount: 100},
			{id: "evt_other", typ: "invoice.paid"},
		} {
			if resp := e.webhook(ev); resp.StatusCode != http.StatusOK {
				t.Errorf("%s: status %d, want 200 (or Stripe retries forever)", ev.id, resp.StatusCode)
			}
		}
	})

	// Stripe can deliver the same event twice at once. The primary key on
	// stripe_events makes exactly one of them do the work.
	t.Run("concurrent duplicates fulfil once", func(t *testing.T) {
		orderID, offer := newOrder(t, "Concurrent")
		var sellerID int
		e.pool.QueryRow(context.Background(), `SELECT seller_id FROM offers WHERE id = $1`, offer).Scan(&sellerID)
		var wg sync.WaitGroup
		for range 5 {
			wg.Go(func() {
				e.webhook(event{id: "evt_dup", typ: "checkout.session.completed", orderID: orderID,
					sessionID: e.sessionID(orderID), amount: 2000})
			})
		}
		wg.Wait()
		var sales int
		e.pool.QueryRow(context.Background(), `SELECT sales_count FROM sellers WHERE id = $1`, sellerID).Scan(&sales)
		if e.status(orderID) != "fulfilled" || sales != 2 {
			t.Errorf("status %q, seller sales %d; want fulfilled, 2", e.status(orderID), sales)
		}
	})
}

func TestCancel(t *testing.T) {
	e := setup(t)

	t.Run("cancel releases keys", func(t *testing.T) {
		s := e.shopper("cancel@example.com")
		o := testdb.Offer(t, e.pool, "Cancel Me", 1000, 1)
		s.add(o, 1)
		res := s.checkout()
		if resp := s.do("POST", "/orders/"+res.OrderID+"/cancel", "{}"); resp.StatusCode != http.StatusNoContent {
			t.Fatalf("status %d, want 204", resp.StatusCode)
		}
		if e.status(res.OrderID) != "expired" || testdb.AvailableKeys(t, e.pool, o) != 1 {
			t.Error("cancel didn't release the key")
		}
		// Repeating it is harmless.
		if resp := s.do("POST", "/orders/"+res.OrderID+"/cancel", "{}"); resp.StatusCode != http.StatusNoContent {
			t.Errorf("second cancel: status %d, want 204", resp.StatusCode)
		}
	})

	t.Run("paid in another tab: keep the keys", func(t *testing.T) {
		s := e.shopper("raced@example.com")
		o := testdb.Offer(t, e.pool, "Raced", 1000, 1)
		s.add(o, 1)
		res := s.checkout()
		e.pay.expireStatus = checkout.SessionComplete
		defer func() { e.pay.expireStatus = "" }()
		if resp := s.do("POST", "/orders/"+res.OrderID+"/cancel", "{}"); resp.StatusCode != http.StatusConflict {
			t.Fatalf("status %d, want 409", resp.StatusCode)
		}
		if e.status(res.OrderID) != "pending" || e.keysByStatus(res.OrderID)["reserved"] != 1 {
			t.Error("keys were released for an order Stripe says is paid")
		}
	})

	t.Run("someone else's order", func(t *testing.T) {
		owner := e.shopper("owner@example.com")
		o := testdb.Offer(t, e.pool, "Owned", 1000, 1)
		owner.add(o, 1)
		res := owner.checkout()
		thief := e.shopper("thief@example.com")
		if resp := thief.do("POST", "/orders/"+res.OrderID+"/cancel", "{}"); resp.StatusCode != http.StatusNotFound {
			t.Errorf("status %d, want 404", resp.StatusCode)
		}
		if e.status(res.OrderID) != "pending" {
			t.Error("another user cancelled the order")
		}
	})

	// Back button from Stripe, then checkout again: the first attempt's
	// keys must not block the second ("out of stock" for your own key).
	t.Run("checking out again replaces the open order", func(t *testing.T) {
		s := e.shopper("again@example.com")
		o := testdb.Offer(t, e.pool, "Last Key", 1000, 1)
		s.add(o, 1)
		first := s.checkout()
		second := s.checkout()
		if e.status(first.OrderID) != "expired" || e.status(second.OrderID) != "pending" {
			t.Errorf("statuses = %q, %q; want expired, pending", e.status(first.OrderID), e.status(second.OrderID))
		}
		if e.keysByStatus(second.OrderID)["reserved"] != 1 {
			t.Error("second checkout didn't get the key")
		}
	})
}

// Abandoned reservations (no expiry webhook ever arrives) are given back
// by the sweeper.
func TestReleaseExpired(t *testing.T) {
	e := setup(t)
	s := e.shopper("abandon@example.com")
	o := testdb.Offer(t, e.pool, "Abandoned", 1000, 1)
	s.add(o, 1)
	res := s.checkout()

	if err := checkout.ReleaseExpired(context.Background(), e.pool); err != nil {
		t.Fatal(err)
	}
	if e.status(res.OrderID) != "pending" {
		t.Fatal("a live reservation was released")
	}

	e.exec(`UPDATE orders SET expires_at = now() - interval '1 second' WHERE id = $1`, res.OrderID)
	if err := checkout.ReleaseExpired(context.Background(), e.pool); err != nil {
		t.Fatal(err)
	}
	if e.status(res.OrderID) != "expired" || testdb.AvailableKeys(t, e.pool, o) != 1 {
		t.Fatalf("abandoned order: status %q, %d available", e.status(res.OrderID), testdb.AvailableKeys(t, e.pool, o))
	}
	// The key is back on sale: another shopper can buy it.
	next := e.shopper("next@example.com")
	next.add(o, 1)
	if got := e.keysByStatus(next.checkout().OrderID); got["reserved"] != 1 {
		t.Errorf("next order keys = %v, want 1 reserved", got)
	}
}

// The core promise: N keys are never sold to more than N buyers. 50
// shoppers race for the last 10 keys of one offer.
func TestNoKeySoldTwice(t *testing.T) {
	e := setup(t)
	const buyers, keys = 50, 10
	offer := testdb.Offer(t, e.pool, "Hot Game", 1000, keys)
	shoppers := make([]shopper, buyers)
	for i := range shoppers {
		shoppers[i] = e.shopper(fmt.Sprintf("racer%d@example.com", i))
		shoppers[i].add(offer, 1)
	}

	var mu sync.Mutex
	var won []string
	var lost, other int
	var wg sync.WaitGroup
	start := make(chan struct{})
	for _, s := range shoppers {
		wg.Go(func() {
			<-start // release everyone at once
			res, err := checkout.Start(context.Background(), e.pool, e.pay, s.userID, "http://shop.test")
			mu.Lock()
			defer mu.Unlock()
			var se checkout.ShortError
			switch {
			case err == nil:
				won = append(won, res.OrderID)
			case errors.As(err, &se):
				lost++
			default:
				other++
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
	close(start)
	wg.Wait()

	if len(won) != keys || lost != buyers-keys || other != 0 {
		t.Fatalf("won %d, lost %d, errors %d; want %d, %d, 0", len(won), lost, other, keys, buyers-keys)
	}
	// Every key went to exactly one of the winning orders.
	var reserved, distinctOrders int
	err := e.pool.QueryRow(context.Background(), `
		SELECT count(*), count(DISTINCT order_id) FROM digital_keys
		WHERE offer_id = $1 AND status = 'reserved'`, offer).Scan(&reserved, &distinctOrders)
	if err != nil {
		t.Fatal(err)
	}
	if reserved != keys || distinctOrders != keys {
		t.Errorf("%d keys reserved across %d orders, want %d and %d", reserved, distinctOrders, keys, keys)
	}
}
