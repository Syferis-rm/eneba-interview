# Architecture: Eneba-style marketplace

Eneba Intern Assignment 2027. Stack: React + TypeScript (Vite), Go REST API, PostgreSQL, Stripe (test mode).
Hosting: Vercel (frontend), Render (Go API), Neon (Postgres).

---

## Scope decisions

The brief says *"a few features done extensively beat many fitting minimal requirements."* So I picked two areas to go deep on. Everything else is built to be correct but kept simple.

### Deep
| Area | Why |
|---|---|
| **Search** | It's an entry point to every purchase (see the brief's flow diagram) and has to work from anywhere in the app. Typo and partial-name tolerance is a real ranking problem, solved inside Postgres and measurable with test cases. |
| **Product page with multi-seller offers** | This is what makes a *marketplace* different from a plain shop: one product, many sellers competing on price, rating and stock. The data model (products vs offers vs keys) and the queries behind it are the core of the app. |

### Simple but correct
| Area | What "simple" means here |
|---|---|
| Homepage | Fully backend-driven block registry. No caching layer or admin UI; the layout changes by editing `home_blocks` rows. |
| Checkout | Stripe Checkout + webhook. Key reservation is still lock-safe (no key is ever sold twice). A one-minute sweeper returns abandoned reservations; no recovery for payments that arrive after a reservation was released (needs a human refund). |
| Auth | Email + password with bcrypt, server-side sessions in an httpOnly cookie. No OAuth, email verification or password reset. |
| Catalog filters | Plain SQL filters/sort driven by URL state. |
| Styling | Design tokens + faithful core components (header, product card, offer row, buttons). Not pixel-perfect on every page. |

### Out of scope
Seller dashboard (sellers, offers and keys are seeded), reviews, wishlist, i18n, multi-currency (EUR only), OAuth, password reset.

### Cut order if time runs short
1. Search analytics (`search_queries`)
2. Price-history sparkline
3. ~~Guest cart merge~~ **cut on day 5**: the cart requires sign-in. "Add to cart" while logged out goes to login and back.
4. "Other editions" switcher
5. Stripe → simulated `PaymentProvider` behind the same interface (the brief allows simulated payment)

**Never cut:** public deployment, chat-log export, key-reservation correctness, header search, auth guard on checkout and orders.

---

## 1. Monorepo structure

```
eneba-marketplace/
├── frontend/                 Vite + React + TS
│   ├── src/api/              typed fetch client + response types, one file per domain
│   ├── src/blocks/           homepage block components + BlockRenderer (type → component)
│   ├── src/components/       Header (global SearchBox), ProductCard, OfferRow, Price, Button…
│   ├── src/pages/            Home, Store, Product, Cart, CheckoutSuccess/Cancel, Orders, OrderDetail, Login, Register
│   ├── src/auth/             AuthContext, RequireAuth route guard
│   ├── src/styles/tokens.css Eneba design tokens (colors, type scale, spacing, radii)
│   └── vercel.json           rewrite /api/* → Render API (same-origin cookies)
├── backend/
│   ├── cmd/api/              main: config, DB pool, router
│   ├── cmd/seed/             deterministic demo data
│   ├── migrations/           goose SQL migrations
│   └── internal/
│       ├── config/ db/ httpx/      env config, pgx pool, router + middleware + JSON errors
│       ├── auth/                   register/login/logout, sessions, RequireAuth
│       ├── catalog/                product list, filters, sort, facets
│       ├── search/                 query normalization, trigram search, suggestions
│       ├── product/                product detail, offers, editions, price history
│       ├── cart/  checkout/  orders/
│       └── home/                   registry.go, handler.go, providers/{banner,bestsellers,deals,collection}
├── docs/                     ARCHITECTURE.md, api.md
├── docker-compose.yml        local Postgres 17
└── Makefile
```

**Libraries**
- Go: `chi` (router), `pgx/v5` with hand-written SQL (no ORM, so every query can be explained), `goose` (migrations), `stripe-go`, `x/crypto/bcrypt`.
- Frontend: `react-router`, `@tanstack/react-query`, CSS Modules + tokens.

---

## 2. Data model

### Catalog
- `platforms(id, slug, name, icon_url)`: Steam, Xbox, PSN, Nintendo, EA App, …
- `regions(id, slug, name)`: Global, Europe, North America, …
- `products(id, slug, title, description, cover_url, kind, platform_id, region_id, msrp_cents, game_group, search_aliases text[], seed_popularity, release_date, created_at)`
  - One product is one sellable SKU (game + platform + region), as on Eneba: *"Elden Ring Steam Key GLOBAL"*.
  - `game_group` links SKUs of the same game ("other editions").
  - `kind`: game | dlc | gift_card | subscription.
- `sellers(id, name, rating numeric(2,1), sales_count, joined_at)`
- `offers(id, product_id, seller_id, price_cents, currency, is_active, created_at, UNIQUE(product_id, seller_id))`
- `offer_price_history(offer_id, price_cents, recorded_at)`: feeds the product-page sparkline.
- `digital_keys(id, offer_id, code UNIQUE, status, order_id NULL, reserved_until NULL, sold_at)`
  - `status`: available | reserved | sold. Index `(offer_id, status)`.
  - `CHECK ((status = 'available') = (order_id IS NULL))`: a key belongs to at most one order, enforced by the schema.
  - **Stock is derived** (count of available keys), never stored as a counter that could drift.

### Why offers are a separate table from products
A **product** is *what* is sold. Its title, cover, platform, region and description are stored once.
An **offer** is *who* sells it, at what price, with what stock. One product has many offers.

Putting price on `products` would mean one product row per seller. Search would then return five copies of the same game, and there would be no single product page to compare sellers on. Cart items and digital keys reference `offer_id`, because a buyer buys from a specific seller.

### Users & commerce
- `users(id uuid, email citext UNIQUE, password_hash, display_name, created_at)`
- `sessions(token_hash PK, user_id, expires_at, created_at)`
- `carts(id, user_id UNIQUE)`, `cart_items(cart_id, offer_id, quantity, PK(cart_id, offer_id))`
- `orders(id uuid, user_id, status, total_cents, currency, stripe_session_id UNIQUE, created_at, paid_at, expires_at)`
  - `expires_at`: when the key reservation ends (migration 7). Partial index on pending orders, for the sweeper.
  - `status`: pending | fulfilled | expired | failed
- `order_items(id, order_id, offer_id, product_title, seller_name, unit_price_cents, quantity)`: a snapshot, so later price or title edits don't rewrite order history.
- `stripe_events(event_id PK, type, received_at)`: webhook dedupe.

### Homepage
- `home_blocks(id, position, type, title, enabled, config jsonb)`: layout only, e.g. `{"collection": "top-rpg", "limit": 12}`.
- Provider-owned tables:
  - `banners(id, title, subtitle, image_url, cta_label, cta_href, starts_at, ends_at, priority)`
  - `deals(id, offer_id, badge, starts_at, ends_at)`
  - `collections(slug, name)`, `collection_items(collection_slug, product_id, position)`
- Best sellers have no table of their own. They're aggregated from `order_items` over the last N days, falling back to `products.seed_popularity` so the demo isn't empty.

### Search
- `products.search_name`, `products.search_doc`: generated, normalized columns; GIN trigram index on `search_doc` (see §5).
- `search_queries(id, q, normalized, result_count, created_at)`: logs zero-result queries (cuttable).

---

## 3. REST endpoints (`/api/v1`, JSON)

| Area | Endpoint | Notes |
|---|---|---|
| Auth | `POST /auth/register`, `POST /auth/login`, `POST /auth/logout`, `GET /auth/me` | JSON bodies only; sets / clears the session cookie; login+register rate-limited |
| Home | `GET /home` | `{blocks: [{id, component, source, title, status, data}]}` |
| Catalog | `GET /products?q=&platform=&region=&kind=&min_price=&max_price=&sort=&page=&limit=` | `sort`: relevance (default with `q`), bestselling (default without), price_asc, price_desc, newest. Multi-value filters repeat the key (`platform=steam&platform=xbox`). Prices in cents; price filters use the lowest in-stock offer, so sold-out products drop out. `limit` ≤ 48, `page` ≤ 500. Invalid values → 400 `invalid_param`. |
| | `GET /facets` | platforms, regions, kinds (with product counts), sort options, price range. The filter UI and sort dropdown are backend-driven too. Counts are catalog-wide, not per current filter. |
| Product | `GET /products/{slug}` | details + offers + `editions` (same `game_group`, other platform/region) |
| | `GET /products/{slug}/offers?sort=price\|rating\|sales&in_stock=1` | active offers only, live stock, sold-out last, one `is_best`; includes sort options |
| | `GET /products/{slug}/price-history` | lowest price per day, last 90 days |
| Search | `GET /search/suggest?q=` | top 6 hits for header autocomplete |
| Cart (auth) | `GET /cart`, `PUT /cart/items/{offerId}` `{"quantity": n}`, `DELETE /cart/items/{offerId}` | every call returns the whole cart at current prices and stock; PUT sets (not adds) the quantity, 1–10, ≤ stock (409 otherwise) |
| Checkout (auth) | `POST /checkout` | `{order_id, checkout_url}`; 409 `insufficient_stock` with the short lines; 400 empty cart; 503 if Stripe isn't configured |
| | `POST /orders/{id}/cancel` | Stripe's cancel page: closes the session, releases the keys; 409 if it was paid meanwhile |
| Webhook | `POST /webhooks/stripe` | signature-verified; called directly on Render |
| Orders (auth) | `GET /orders`, `GET /orders/{id}` | own orders only (others are 404); keys only when fulfilled; `Cache-Control: no-store` |
| Ops | `GET /healthz` | |

---

## 4. Backend-driven homepage (simple)

**Backend (`internal/home`)**
- `type Provider interface { Type() string; Component() string; Fetch(ctx, config json.RawMessage) (any, error) }`.
  - `Type` matches `home_blocks.type`. `Component` names the frontend component that renders the data, so several providers can share one (best sellers and collections are both `product_rail`).
- One package per provider under `home/providers/`, each owning its tables. Providers don't import each other; product cards come from `catalog.ByIDs` / `catalog.List`, so a homepage card has exactly the store card's price and stock.

| `home_blocks.type` | Component | Data |
|---|---|---|
| `hero_banner` | `hero_banner` | banners inside their `starts_at`/`ends_at` window, by priority |
| `bestsellers` | `product_rail` | the catalog's best-selling sort (30-day units sold, then `seed_popularity`) |
| `collection` | `product_rail` | `collection_items` in curated order; config `{"collection": slug, "limit": n}` |
| `deals` | `deal_grid` | running deals whose offer is active **and in stock**, with that offer's price |

- `GET /home` → `{blocks: [{id, component, source, title, status, data}]}`:
  1. Reads enabled `home_blocks` ordered by `position`.
  2. Fetches all blocks concurrently (a `sync.WaitGroup`; each goroutine writes its own slot, so the layout order is kept). Each block has its own 2 s timeout.
  3. A block that errors, panics or times out comes back as `status: "error"` with no data; the rest of the page still renders. Unknown types are skipped and logged.
  4. Config `limit` defaults per provider and is capped at 48.
- Tests: seeded layout and order; render-ready payloads; collection order; disabling, reordering and adding rows change the page with no code change; a bad-config block fails alone; fake providers that error, panic and hang (the hang is cut off at the timeout); sold-out, expired and paused deals disappear.

**Frontend**
- `BlockRenderer` maps `component` → `HeroBanner`, `ProductRail`, `DealGrid`. Error blocks and unknown components render nothing.
- There are **no** product IDs, titles, ordering, URLs or copy in the frontend.
- The hero carousel uses manual dots, not auto-rotation (moving content is hard to read and an accessibility problem).

---

## 5. Search (deep)

**Normalization** is one Postgres function, `search_normalize` (migration 00006). It lowercases, strips accents (`unaccent`), drops apostrophes (`baldur's` → `baldurs`, matching our slugs), turns other punctuation into spaces, and converts roman numerals ii–ix to digits (`gta v` → `gta 5`; `i` and `x` are skipped because in titles they are usually a word or a letter, e.g. "Xbox Series X|S").
- The same function builds the stored, generated columns **and** normalizes the query, so the two sides can never drift apart. (The original plan was normalization in Go; doing it in SQL removed the duplicate.)
- Go only trims the query and caps it at 100 characters.
- The output only contains `[a-z0-9 ]`, so it can go inside a `LIKE` pattern without escaping.

**Stored columns** on `products` (generated, so they can't go stale):
- `search_name`: the game's name without platform/region (`elden ring`), from `game_group`. Used for exact matches and "did you mean".
- `search_doc`: SKU title + aliases (`elden ring pc steam key global er`). Everything we match against, so `elden ring xbox` narrows to the Xbox SKU.
- One GIN trigram index on `search_doc` serves both matching rules.

**Matching:** a product matches if `search_doc LIKE '%q%'` (prefixes, partial names, aliases) **or** `q <% search_doc` (pg_trgm word similarity ≥ 0.3, for typos such as `eldn rign`, `cyberpnk`).
- The threshold is set with `set_config(..., true)` (= `SET LOCAL`) inside a read-only transaction. It has to be the `<%` operator rather than `word_similarity() > 0.3`, because only the operator can use the index, and `SET LOCAL` keeps the setting from leaking to other requests on the pooled connection.

**Ranking** is one score expression: a tier (integer part) plus word similarity (fractional part, 0–1).
| Tier | Rule |
|---|---|
| 3 | exact: the game name or an alias equals the query |
| 2 | some word starts with the query |
| 1 | substring anywhere |
| 0 | fuzzy only |

Tiers come first, so a typo-level match can never beat a product whose name was typed exactly. Ties: units sold in the last 30 days, then `seed_popularity`, then `id` (so paging is stable).

**One query for both endpoints.** `catalog.List` builds the SQL. `/products?q=` (store, with filters) and `/search/suggest` (6 hits for the header) both call it, so the dropdown and the store can't disagree; a test checks this. The suggest handler therefore lives in `catalog`; `search` only provides SQL fragments, "did you mean" and logging (`catalog` imports `search`, never the reverse).

**Zero results**
- "Did you mean" returns the closest `search_name` by `similarity()` ≥ 0.15, only when a text search found nothing. It is skipped when the closest name equals the query (the filters excluded it, not a typo).
- In practice it rarely fires: fuzzy matching already catches most typos. It's for heavier ones like `hllw knght`. Known limit: trigram similarity is spelling-based, so `hedis 2` suggests "helldivers 2", not "hades 2".
- Zero-result full searches (not autocomplete keystrokes) are logged to `search_queries`.

**Known weakness:** short queries with a number match loosely. `gta 5` also returns *Forza Horizon 5* as a tier-0 fuzzy hit (shared " 5" trigrams). It ranks below the real hits, so it's tolerated rather than tuned.

**Frontend**
- `SearchBox` in the global header (ARIA combobox), available on every page.
- 200 ms debounce. Stale requests are cancelled through React Query's `AbortSignal` when the query key changes.
- Keyboard navigation (↑ ↓ Enter Esc). The typed substring is highlighted; typo matches show no highlight, because those letters aren't in the title.
- Enter goes to `/store?q=…`. All store state (q, filters, sort, page) lives in the URL, and the store's URL query string is passed to `/products` unchanged.

**Tests**
- `catalog/search_test.go`: 27 table-driven queries (typos, partials, aliases, numerals, apostrophes, accents, gift cards) asserting the top result; zero-result, gibberish and "did you mean" cases; suggest and store return the same order.
- `search/search_test.go`: `search_normalize` cases run in the real database.
- `EXPLAIN` check that the trigram index is used. It needs **~100k** products (inserted in a rolled-back transaction): below ~50k Postgres correctly prefers a sequential scan, which is cheaper on a table that small. The original plan said ~5k; measuring showed that was wrong. Skipped with `go test -short`.

---

## 6. Product page with multi-seller offers (deep)

Three endpoints in `internal/product`, loaded in parallel by the page, so the offers table re-sorts without reloading the rest and a failing chart never blocks buying.

**`GET /products/{slug}`**
- Product fields, platform, region with its activation note ("Can be activated in Europe only.").
- Price summary with the same definition as the store card: the lowest price among active offers with an available key, the number of such offers, and "You save X%" vs MSRP. The discount rule lives in `internal/pricing`, shared with the store grid, so the two can't show different numbers.
- `editions`: every SKU with the same `game_group` (the current one marked), each with its own lowest price. The Elden Ring DLC shares the slug prefix but not the `game_group`, so it is correctly not an edition.

**`GET /products/{slug}/offers?sort=price|rating|sales&in_stock=1`**
- Inactive (paused) offers are never returned.
- Stock is counted live from `digital_keys` (`status = 'available'`) in the same query as the offers, via the partial index. Reserved keys don't count, so two shoppers can't both see "1 in stock" for one key.
- Sold-out offers are always listed after every buyable offer, whatever the sort. `in_stock=1` hides them.
- Ties end in price then id, so the order is deterministic.
- `is_best`: exactly one offer, the cheapest in stock (then best-rated). It is chosen from all in-stock offers, not from the sorted/filtered list, so the badge stays on the same offer whichever way the table is sorted.
- The response includes the sort options and labels, so the dropdown is backend-driven like the store's.

**`GET /products/{slug}/price-history`**
- Lowest price per day over the last 90 days, across currently active offers. This was planned per offer (`/offers/{id}/price-history`); per product fits the question the chart answers ("is now a good time to buy?").
- We don't record stock over time, so a past low may have come from an offer that was sold out that day. Fine for a trend line.

**Frontend (`/product/:slug`)**
- Header: cover, title, platform and region badges, activation note, editions switcher (links with `replace`, so flipping editions doesn't fill the back button), and price chart.
- Buy box: "From" price, struck-through MSRP and saving, the best offer's seller. Add to cart adds the best offer and opens the cart.
- Offers table: seller, rating, sales, stock, price, Add to cart per offer. The best offer has a yellow left border and badge; sold-out rows are dimmed. Sort and the in-stock toggle live in the URL (`replace`, so re-sorting adds no history entries).
- The price chart is a hand-written SVG polyline; one small series doesn't need a chart library.

**Tests (`product/product_test.go`)**
- 404 on an unknown slug for all three endpoints.
- Price summary equals the cheapest in-stock offer; editions are the same game with exactly one current.
- Each sort orders correctly within the in-stock and sold-out groups; sold-out always last; exactly one best, the cheapest in stock, identical across sorts; `in_stock=1`; stock equals available keys; paused offers hidden; invalid sort is 400.
- Stock is live: reserving a key lowers stock by one; when the best offer sells out, the next cheapest becomes best and the product's price follows.
- Price history is ascending, within 90 days, and its last point is today's lowest active price.
- Checked the tests can fail: removing the "sold-out last" ordering from the SQL makes two of them fail.

---

## 7. Checkout & digital keys (simple but correct)

Packages: `cart` (lines point at an offer, i.e. a chosen seller), `checkout` (every order and key status change), `orders` (read-only history and keys).

**Cart.** Server-side, signed-in only. It never stores what to charge: reads join the offer's current price and live stock, and `price_changed` compares with the price at add time. PUT checks stock as a courtesy ("only 2 left"), but that is not a reservation.

**`POST /checkout`**
1. Cancel the user's own earlier pending orders (Back from Stripe, then checkout again). Otherwise their own reservation would make the last key look sold out to them.
2. One transaction:
   - Lock the user's `carts` row (`FOR UPDATE`), so a double click runs twice in sequence instead of reserving twice.
   - Re-read the lines with **current prices** and `is_active`.
   - For each line:
     ```sql
     SELECT id FROM digital_keys
     WHERE offer_id = $1 AND status = 'available'
     ORDER BY id LIMIT $2
     FOR UPDATE SKIP LOCKED
     ```
   - If any line is short or paused, roll back and return **409** naming each short line. Nothing is reserved; it's all or nothing.
   - Insert the `pending` order with `expires_at = now() + 40 min`.
   - `UPDATE … SET status='reserved', order_id, reserved_until WHERE id = ANY($ids) AND status='available'`, and check the row count.
   - Insert the snapshot `order_items`.
3. **After commit**, create the Stripe Checkout Session: inline `price_data` from the prices just read, `client_reference_id` = order id, idempotency key = order id, and `expires_at` = reservation end − 5 min. Stripe is called outside the transaction so row locks aren't held during a network call. If Stripe fails, the order becomes `failed` and its keys are released at once.

**`POST /webhooks/stripe`**
- Verify the signature over the raw body (stripe-go `webhook`, with the API-version check off because only stable session fields are read).
- One transaction: `INSERT INTO stripe_events … ON CONFLICT DO NOTHING` (already seen → 200, done), then the work. Recording the event in the *same* transaction matters. If the work fails, the insert rolls back too, we return 500, and Stripe's retry gets a clean attempt. A separate insert would make that retry look like a duplicate, and the order would be lost.
- `checkout.session.completed` with `payment_status=paid`, or `async_payment_succeeded`:
  - Lock the order.
  - Check that it's pending and that the amount and currency match.
  - Order → `fulfilled`; keys `reserved → sold`, with the count checked (on a mismatch, roll back and let Stripe retry).
  - Seller `sales_count` += quantity; the bought offers are removed from the cart.
- `checkout.session.expired` → order `expired`, keys released. `async_payment_failed` → `failed`, keys released.
- Unknown orders and unrelated event types → 200, so Stripe doesn't retry forever.

**Sweeper.** `checkout.RunSweeper` runs `ReleaseExpired` every minute in the API process. It is one statement: pending orders past `expires_at` become `expired` and their keys go back on sale. This is the fallback when the expiry webhook never arrives (locally without `stripe listen`, or a misconfigured endpoint). Without it, those keys would show as out of stock forever, because nobody could put them in a cart to trigger anything. It's safe because the Stripe session closed 5 minutes before the reservation ended.

**How a key is never sold twice**
1. **Row locks:** `FOR UPDATE` on the chosen keys means two checkouts can't hold the same key. `SKIP LOCKED` is for speed, not correctness: a concurrent buyer takes the next free keys instead of queueing behind us. (Checked: with no lock the race test fails, with 7 wins and 43 errors. With plain `FOR UPDATE` it passes, just serialized.)
2. **Conditional transitions:** every status change checks the state it expects (`WHERE status = …`) and verifies how many rows changed.
3. **Schema:** a single `order_id` column plus the CHECK constraint means a key structurally can't belong to two orders. `code` is UNIQUE.
4. **Idempotent webhooks, two layers:** the `stripe_events` primary key, plus `WHERE status='pending'` on the order. Either alone makes a duplicate harmless. (Checked: disabling the dedupe check leaves the tests green, because the status guard catches the duplicate.)
5. **Expiry order:** the Stripe session closes 5 min *before* the reservation ends (Stripe's minimum session life is 30 min, so 40 − 5 = 35). Nobody can pay for keys that are being released.
6. **Cancel asks Stripe first:** `POST /orders/{id}/cancel` expires the session. If Stripe says the session is `complete` (paid in another tab), the keys are kept and the API answers 409.
7. **Proven by a test:** 50 goroutines race to buy the last 10 keys; exactly 10 must succeed, holding 10 distinct keys across 10 orders.

**Tests** (`cart/cart_test.go`, `checkout/checkout_test.go`, with a fake `Payments` and real signed webhook payloads):
- the full path: the cart price was changed, and checkout charges the new one;
- reserved keys don't count as stock; the line items sent to Stripe, the session expiry and the return URLs;
- the webhook fulfils the order: keys appear, the cart empties, the seller's sales go up once even across duplicate deliveries;
- 409 is all-or-nothing; paused offers; empty cart; Stripe down releases the keys; 503 when Stripe isn't configured;
- bad signature; an expired session can't be revived by a late payment; a wrong amount isn't fulfilled; async success and failure;
- five concurrent duplicate webhooks fulfil once;
- cancel, including "paid meanwhile", another user's order, and Back → checkout again;
- the sweeper, and the 50-buyer race.

**Frontend.**
- Add to cart (product page buy box and offer rows) → `/cart`. If logged out, it goes to login and comes back.
- The cart shows server totals, flags paused, short and price-changed lines, and the 409 shortage list.
- Checkout goes to the Stripe-hosted page. `/checkout/success?order=…` redirects to `/orders/:id`, which polls every 2 s while the order is `pending` (the webhook can lag the redirect), then shows the keys behind Reveal and Copy.
- `/checkout/cancel` calls cancel. Order history is at `/orders`, and every buying route is behind `RequireAuth`.

---

## 8. Authentication (simple but secure)

`internal/auth`, endpoints `POST /auth/register`, `POST /auth/login`, `POST /auth/logout`, `GET /auth/me`.

- **Passwords:** bcrypt cost 12. 8+ characters, at most 72 bytes (bcrypt ignores the rest, and Go's bcrypt rejects longer input, so it's an explicit error).
- **Email:** `citext`, so uniqueness and login are case-insensitive. Sign-up relies on the UNIQUE constraint (no check-then-insert race) and maps the violation to 409.
- **No user enumeration on login:** "no such email" and "wrong password" return the same 401 body, and an unknown email is still compared against a dummy bcrypt hash so both take the same time. Sign-up can't hide that an email exists (the user needs to know to log in); the rate limit keeps that from being used in bulk.
- **Sessions:** a 32-byte random token (base64url) in an `HttpOnly; SameSite=Lax` cookie, `Secure` in production. Only its SHA-256 is stored in `sessions` (SHA-256, not bcrypt: the token has 256 bits of entropy, nothing to brute-force). 30-day expiry; expired sessions of a user are cleaned up at login. Logout deletes the row, so revocation is instant.
- **No session secret:** nothing is signed, so `SESSION_SECRET` was removed from the config.
- **Middleware:** `LoadUser` on every `/api/v1` request puts the user (if any) in the context; `RequireAuth` returns 401 on routes that need one.
- **CSRF:** `SameSite=Lax` blocks cross-site POSTs carrying the cookie, and auth endpoints only accept `application/json` (415 otherwise), which a plain HTML form on another site can't send.
- **Rate limit:** 10 login/register attempts per IP per 15 minutes (429 + `Retry-After`). In memory with a fixed window: resets on restart and counts per instance, fine for one Render instance. Known limit: chi's `RealIP` trusts `X-Forwarded-For`, so a client hitting the Render URL directly could rotate fake IPs.
- **Same-origin:** Vercel rewrites `/api/*` to Render, so there's no CORS setup and no third-party-cookie problem.
- **Why not JWT:** revocation, refresh tokens and localStorage XSS exposure add moving parts with no benefit at this scale.
- **Frontend:** `AuthProvider` asks `GET /auth/me` (the cookie is unreadable to JS) and caches the user; login/logout write into that cache, and logout drops all other cached queries. `RequireAuth` redirects to `/login?next=…`; `next` must be a same-site path (`/…`, not `//…`) so a crafted link can't redirect off-site. `/account` is the first protected page.
- Tests: cookie flags; bcrypt hash and SHA-256 token storage checked in the database; case-insensitive uniqueness; validation cases; identical errors for wrong password and unknown email; me / logout / revoked / expired / made-up sessions; 415 for form bodies; Secure flag in production; 429 after the limit; the limiter's window with a fake clock.

---

## 9. Seven-day schedule

| Day | Work |
|---|---|
| 1 | Repo skeleton, docker-compose Postgres, migrations, seed. Deploy a hello-world through Vercel → Render → Neon to remove deploy risk early. |
| 2 | Catalog + **search** (deep) |
| 3 | **Product page + offers** (deep) |
| 4 | Homepage blocks + auth |
| 5 | Cart + checkout + keys |
| 6 | Eneba styling pass, responsive layout, empty and error states |
| 7 | Hardening, README / docs, final chat-log export (kept in `docs/ai-log/`) |

---

## Verification checklist

Checked on day 7 (2026-11-29) against the deployed site unless noted.

- [x] `make dev` starts Postgres, the API and the frontend together (target added on day 7); `make test` passes: 39 test functions, 224 cases; `make vet` clean.
- [x] Search: `eldn` → Elden Ring, `cyberpnk` → Cyberpunk 2077, `gta 5` → Grand Theft Auto V, each first. (Known weakness: `witcher 3` shows a weak fuzzy match third.)
- [x] Product page: offers sort correctly by price, rating and sales; the editions switcher lists all four Elden Ring SKUs.
- [x] A Stripe test card bought a key end-to-end on the deployed URL (2026-11-28): webhook received, order fulfilled, key in order history. A cancelled checkout released its keys through the real `checkout.session.expired` webhook.
- [x] Editing `home_blocks` changes the homepage with no frontend deploy: covered by `home/home_test.go` (disable, reorder, add a row, unknown type, bad config). Not repeated on production data.
