# CLAUDE.md

## Project
An Eneba-style digital-key marketplace built for the Eneba Intern Assignment 2027 (7-day deadline). Parts:
- store with filters and search
- backend-driven homepage blocks
- typo-tolerant search
- product page with multi-seller offers
- cart → Stripe test checkout → digital key delivery
- auth
- Eneba styling

**`docs/ARCHITECTURE.md` is the source of truth** for the data model, endpoints and scope decisions. Read it before adding features, and update it when a decision changes.
**`docs/DESIGN.md` is the design system** (palette, type, components). Its "Confidence" section lists which values are still guesses.

Deep-dive areas: **search** and the **product page with multi-seller offers**. Everything else stays simple but correct.

## Stack
- **Frontend:** React + TypeScript (Vite), react-router, @tanstack/react-query, CSS Modules + `src/styles/tokens.css`
- **Backend:** Go, chi, pgx/v5 (hand-written SQL), goose migrations, stripe-go, bcrypt
- **Database:** PostgreSQL 17 with `pg_trgm` and `unaccent`
- **Payments:** Stripe test mode (Checkout + webhook)
- **Hosting:** Vercel (frontend, rewrites `/api/*` to the API), Render (Go API), Neon (Postgres)

## Folder structure
```
frontend/src/api/         typed API client + response types (one file per domain)
frontend/src/blocks/      homepage block components + BlockRenderer
frontend/src/components/  shared UI (Header/SearchBox, ProductCard, OfferRow, …)
frontend/src/pages/       route-level pages
frontend/src/auth/        AuthContext + RequireAuth
frontend/src/cart/        useCart (the one cart cache, shared by header, product page and cart page)
frontend/src/styles/      tokens.css (all colors, type, spacing, radii)
backend/cmd/api/          API entrypoint
backend/cmd/seed/         demo data seeder
backend/migrations/       goose SQL migrations
backend/internal/<domain> one package per domain: auth, catalog, search, product, cart, checkout, orders, home
backend/internal/home/providers/  one package per homepage block type
docs/                     ARCHITECTURE.md, DESIGN.md, api.md
```

## How to run
```bash
cp backend/.env.example backend/.env   # once; the Makefile loads it
make db                      # local Postgres on :5432 (docker compose)
make db-down                 # stop local Postgres (data is kept in the docker volume)
make migrate                 # apply goose migrations (the API also does this on boot)
make seed                    # load demo data (make reseed = wipe + reload)
make dev                     # db + API + frontend together (Ctrl+C stops both)
make api                     # Go API on :8080
make web                     # Vite on :5173 (proxies /api to :8080)
make test                    # Go tests, run with -p 1 against eneba_test (needs `make db`)
make vet                     # go vet + gofmt check
stripe listen --forward-to localhost:8080/api/v1/webhooks/stripe   # local webhooks
```
Required env vars (backend): `DATABASE_URL`, `STRIPE_SECRET_KEY`, `STRIPE_WEBHOOK_SECRET`, `FRONTEND_URL`. Locally the Stripe keys may be empty (checkout then answers 503); in production the API refuses to start without them. (No session secret: tokens are random and stored hashed, nothing is signed.)
Never commit `.env` files or real keys. Keep `.env.example` up to date.

## Code style
**Go**
- Prefer plain, readable code over clever abstractions. No ORM, no reflection-heavy helpers.
- SQL lives in the package that owns the table, as hand-written queries.
- Handlers stay thin: parse input → call a package function → write JSON. Business logic goes in package functions.
- Wrap errors with context (`fmt.Errorf("reserve keys: %w", err)`). Return consistent JSON errors via `httpx`.
- `gofmt` and `go vet` clean.

**Frontend**
- Functional components and hooks. All server calls go through the typed client in `src/api`.
- Nothing hardcoded that should come from the backend: homepage content, filter options, prices, copy from data.
- Design values only via tokens in `tokens.css`; no magic colors or pixel values scattered in components.
- Styles: one `Component.module.css` per component. `global.css` holds only the reset and the `.container` helper.
- Don't copy Eneba's logo or trademarks. The app's placeholder wordmark is "Keymarket".
- Store/search state lives in the URL query string.

**General**
- Small, focused commits.

## Rules
- **Always write tests for backend handlers.** Use `net/http/httptest` against a real test Postgres (docker-compose), and table-driven tests where it fits.
- **Explain non-obvious decisions in comments.** Comment the *why*, not the *what*, e.g. locking (`FOR UPDATE SKIP LOCKED`), search ranking weights, webhook idempotency, price snapshots.
- Prices are integer cents (EUR). Server-side prices are always authoritative; never trust a price from the client.
- Every digital-key status change must be conditional (`WHERE status = …`) and checked for rows affected.
- Never log digital-key codes, passwords, session tokens or Stripe secrets.
- The author must be able to explain every line. Prefer the simpler solution, and point out anything non-obvious when proposing it.
- The local database is started with `make db` and stopped with `make db-down`. Don't start or stop it without being asked; if it's down, say so and wait.
- Agent chat exports (`/export`) are saved to `docs/ai-log/` in the repo. The full chat history is a required deliverable, so they are committed. Check them for secrets before committing.
