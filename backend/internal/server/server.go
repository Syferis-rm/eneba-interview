// Package server wires every domain's handlers into one router.
// It is the only package that knows about all the others.
package server

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Syferis-rm/eneba-interview/backend/internal/auth"
	"github.com/Syferis-rm/eneba-interview/backend/internal/catalog"
	"github.com/Syferis-rm/eneba-interview/backend/internal/health"
	"github.com/Syferis-rm/eneba-interview/backend/internal/home"
	"github.com/Syferis-rm/eneba-interview/backend/internal/home/providers/banner"
	"github.com/Syferis-rm/eneba-interview/backend/internal/home/providers/bestsellers"
	"github.com/Syferis-rm/eneba-interview/backend/internal/home/providers/collection"
	"github.com/Syferis-rm/eneba-interview/backend/internal/home/providers/deals"
	"github.com/Syferis-rm/eneba-interview/backend/internal/httpx"
	"github.com/Syferis-rm/eneba-interview/backend/internal/product"
)

type Deps struct {
	DB *pgxpool.Pool
	// SecureCookies marks the session cookie Secure (HTTPS only). True in
	// production; false locally, where the app runs on http://localhost.
	SecureCookies bool
}

func New(deps Deps) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	// Render (and Vercel's rewrite) sit in front of us, so the client IP
	// arrives in X-Forwarded-For. Needed later for the login rate limit.
	r.Use(middleware.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)

	r.NotFound(httpx.NotFound)

	// No CORS middleware on purpose: in production the browser only ever
	// talks to the frontend's origin, and Vercel forwards /api/* to us.
	authHandlers := auth.Handlers{
		DB:     deps.DB,
		Secure: deps.SecureCookies,
		// 10 login/register attempts per IP per 15 minutes: plenty for a
		// person mistyping, far too few for password guessing.
		Limiter: auth.NewRateLimiter(10, 15*time.Minute),
	}

	r.Route("/api/v1", func(r chi.Router) {
		r.NotFound(httpx.NotFound)
		// Every API request knows its user (if any); routes that require
		// one add RequireAuth.
		r.Use(auth.LoadUser(deps.DB))

		r.Post("/auth/register", authHandlers.Register)
		r.Post("/auth/login", authHandlers.Login)
		r.Post("/auth/logout", authHandlers.Logout)
		r.With(auth.RequireAuth).Get("/auth/me", authHandlers.Me)
		r.Get("/healthz", health.Handler(deps.DB))

		// Every homepage block type this server can render. Adding a type
		// means a new provider package plus one line here.
		r.Get("/home", home.Handler(deps.DB, home.NewRegistry(
			banner.Provider{DB: deps.DB},
			bestsellers.Provider{DB: deps.DB},
			collection.Provider{DB: deps.DB},
			deals.Provider{DB: deps.DB},
		)))

		r.Get("/products", catalog.ListHandler(deps.DB))
		r.Get("/products/{slug}", product.DetailHandler(deps.DB))
		r.Get("/products/{slug}/offers", product.OffersHandler(deps.DB))
		r.Get("/products/{slug}/price-history", product.HistoryHandler(deps.DB))
		r.Get("/facets", catalog.FacetsHandler(deps.DB))
		r.Get("/search/suggest", catalog.SuggestHandler(deps.DB))
	})

	return r
}
