# Eneba-style marketplace (Eneba Intern Assignment 2027)

A digital game-key marketplace with:
- a backend-driven homepage
- typo-tolerant search
- product pages comparing multiple sellers' offers
- Stripe (test mode) checkout that delivers a digital key

| | |
|---|---|
| Live app | _added after first deploy_ |
| Architecture & scope decisions | [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) |
| Design system | [docs/DESIGN.md](docs/DESIGN.md) |

**Stack:** React + TypeScript (Vite) · Go (chi, pgx) · PostgreSQL · Stripe test mode · Vercel + Render + Neon

## Run locally

Requires Docker, Go ≥ 1.26 and Node ≥ 20.

```bash
cp backend/.env.example backend/.env
make db          # Postgres in Docker (also creates the eneba_test database)
make seed        # migrate + load demo catalog (~130 products, ~540 offers, ~3.2k keys)
make api         # Go API on http://localhost:8080
make web         # frontend on http://localhost:5173  (cd frontend && npm install first)
make test        # backend tests against a real Postgres
```

`make help` lists every target. `make reseed` wipes and reloads the demo data.

## Deploy (free tier)

```
browser ──► Vercel (frontend) ──/api/*──► Render (Go API) ──► Neon (Postgres)
```

Vercel forwards `/api/*` to Render, so the browser only talks to one origin. That keeps auth cookies first-party and means the API needs no CORS.

1. **Neon:** create a project (region *Frankfurt / eu-central-1*). Copy the *pooled* connection string.
2. **Render:** New → Blueprint → this repo (uses `render.yaml`). Set:
   - `DATABASE_URL` = the Neon string
   - `FRONTEND_URL` = your Vercel URL (fill it in after step 3)

   The API runs migrations on startup.
3. **Seed production once**, from your laptop:
   `DATABASE_URL='<neon url>' go run ./backend/cmd/seed` (run from `backend/`)
4. **Vercel:** import the repo and set *Root Directory* = `frontend`. In `frontend/vercel.json`, replace `RENDER_SERVICE_NAME` with your Render service name.
5. Open the Vercel URL. The status page should show **Frontend / API / Database: ok**.

The free Render instance sleeps after ~15 min idle, so the first request after that takes ~30–60 s.
