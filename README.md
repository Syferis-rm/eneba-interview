# Keymarket: an Eneba-style game-key marketplace

Built for the **Eneba Intern Assignment 2027**. One product, many sellers competing on price; buy a key with a Stripe test card and it's delivered to your order page.

| | |
|---|---|
| **Live app** | https://eneba-interview.vercel.app |
| Test card | `4242 4242 4242 4242`, any future expiry, any CVC (Stripe test mode, no real money) |
| Architecture & every scope decision | [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) |
| Design system (measured from eneba.com) | [docs/DESIGN.md](docs/DESIGN.md) |
| Full AI chat history | [docs/ai-log/](docs/ai-log/) |

**Stack:** React + TypeScript (Vite, React Query) · Go (chi, pgx, hand-written SQL) · PostgreSQL 17 (`pg_trgm`, `unaccent`) · Stripe Checkout · Vercel + Render + Neon

> The API runs on Render's free tier and sleeps after ~15 idle minutes. The first visit after that takes 30–60 s; the page says so while it waits.

## A 3-minute tour

1. **Search with typos.** Type `eldn rng`, `cyberpnk` or `hollow knigt` in the header. Suggestions appear as you type; Enter opens the store with the same ranking.
2. **Store filters.** Platform, region, type and price; everything is in the URL, so a filtered page can be shared or reloaded.
3. **Compare sellers.** Open *Elden Ring*. Four sellers, live stock, one *Best price*. Re-sort by rating or sales; switch to the Xbox or PlayStation edition; check the 90-day price chart.
4. **Buy a key.** Register, add to cart, check out with the test card. Stripe redirects back, the page waits for the payment webhook, then shows the key behind *Reveal* / *Copy*. It stays under *Orders*.

## What's inside

**Deep-dive areas** (where most of the time went):
- **Typo-tolerant search** ([§5](docs/ARCHITECTURE.md#5-search-deep)). Postgres trigram matching on a normalized document (accents, apostrophes, `ii`→`2` numerals, aliases like `gta`), one GIN index, tiered ranking (exact › word prefix › substring › fuzzy) with sales as the tie-breaker, "did you mean" on zero results. 27 ranking cases are pinned in tests.
- **Product page with multi-seller offers** ([§6](docs/ARCHITECTURE.md#6-product-page-with-multi-seller-offers-deep)). Products (what is sold) are separate from offers (who sells it, at what price). Stock is counted live from individual keys, never stored as a counter; sold-out offers sink to the bottom; exactly one offer is *Best price*.

**Simple but correct:**
- **Checkout that never sells a key twice** ([§7](docs/ARCHITECTURE.md#7-checkout--digital-keys-simple-but-correct)). Keys are reserved with `SELECT … FOR UPDATE SKIP LOCKED` in one transaction, the Stripe session closes before the reservation does, webhooks are signature-checked and idempotent, abandoned reservations are swept back on sale. A test races 50 buyers for 10 keys: exactly 10 win.
- **Backend-driven homepage** ([§4](docs/ARCHITECTURE.md#4-backend-driven-homepage-simple)). The page is a list of blocks from the `home_blocks` table; reordering or disabling a row changes the site without a deploy. Blocks load concurrently, and a slow or failing block disappears alone.
- **Auth.** Email + password (bcrypt), random session tokens stored only as hashes, HttpOnly cookie, rate-limited login, JSON-only bodies against CSRF.

## Run locally

Requires Docker, Go ≥ 1.26 and Node ≥ 20.

```bash
cp backend/.env.example backend/.env
(cd frontend && npm install)
make db          # Postgres 17 in Docker (also creates the eneba_test database)
make seed        # migrate + demo catalog: 133 products, 536 offers, ~3.2k keys
make dev         # API on :8080 and frontend on http://localhost:5173 together
```

`make help` lists every target (`make api` / `make web` separately, `make reseed`, `make db-down`).

Everything works without Stripe keys except checkout, which answers "payments are not configured". To pay locally, put your `sk_test_…` key in `backend/.env`, then forward webhooks with the Stripe CLI and copy the `whsec_…` it prints into `STRIPE_WEBHOOK_SECRET`:

```bash
stripe listen --forward-to localhost:8080/api/v1/webhooks/stripe
```

## Tests

```bash
make test        # 39 test functions / 224 cases, against a real Postgres
make vet         # go vet + gofmt
```

Backend tests run against the `eneba_test` database, not mocks, because the interesting behaviour (constraints, row locks, trigram ranking) lives in Postgres. Stripe is replaced by a fake for outgoing calls; webhook tests sign their payloads with stripe-go's own test helper, so signature checking runs for real. Two of the key tests were checked by breaking the code on purpose: without the row lock the 50-buyer race fails (7 winners, 43 errors).

Frontend: `cd frontend && npm run lint && npm run build` (TypeScript strict).

## Deploy (free tier)

```
browser ──► Vercel (frontend) ──/api/*──► Render (Go API) ──► Neon (Postgres)
                                              ▲
                                  Stripe webhooks (direct)
```

Vercel forwards `/api/*` to Render, so the browser talks to one origin: auth cookies stay first-party and the API needs no CORS.

1. **Neon:** create a project in Frankfurt. Use the **direct** connection string (no `-pooler`): the API keeps its own pool and runs migrations on boot. Seed it once from your machine: `cd backend && DATABASE_URL='<neon url>' go run ./cmd/seed`.
2. **Render:** New → Blueprint → this repo (`render.yaml`). Set `DATABASE_URL`, `FRONTEND_URL` (the Vercel URL), `STRIPE_SECRET_KEY`, `STRIPE_WEBHOOK_SECRET`. In production the API refuses to start without the Stripe variables.
3. **Vercel:** import the repo with *Root Directory* = `frontend`. `frontend/vercel.json` holds the Render URL for the `/api` rewrite.
4. **Stripe (test mode):** add a webhook endpoint `https://<render-app>.onrender.com/api/v1/webhooks/stripe` for `checkout.session.completed`, `.expired`, `.async_payment_succeeded` and `.async_payment_failed`; its signing secret is `STRIPE_WEBHOOK_SECRET`.

## Known limitations

Deliberate, and documented where they live:
- **Out of scope:** seller dashboard (sellers, offers and keys are seeded), reviews, wishlist, multi-currency, OAuth, password reset.
- **No guest cart:** adding to cart asks you to sign in first (cut on day 5; see ARCHITECTURE "Cut order").
- **Fuzzy search can over-reach** on short numeric queries: `witcher 3` lists the right game first but a weaker match third. Exact and prefix matches always outrank fuzzy ones.
- **Filter counts are catalog-wide**, not narrowed by the other active filters.
- **Login rate limit** is in memory, per instance, and trusts `X-Forwarded-For`, so a client calling Render directly could rotate fake IPs.
- **A payment that lands after its reservation was released** is logged for a human (refund) rather than recovered. The Stripe session closes 5 minutes before the reservation to make this practically impossible.

## Repository

```
frontend/   React app: api/ (typed client), pages/, components/, blocks/ (homepage), styles/tokens.css
backend/    Go API: cmd/api, cmd/seed, migrations/ (goose), internal/<domain>/ (auth, catalog, search,
            product, home, cart, checkout, orders), each with its own SQL and tests
docs/       ARCHITECTURE.md, DESIGN.md, ai-log/ (exported AI chat sessions)
```

The app's wordmark is "Keymarket"; it copies Eneba's look, not its logo or trademarks.
