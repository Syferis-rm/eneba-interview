// Package server wires every domain's handlers into one router.
// It is the only package that knows about all the others.
package server

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Syferis-rm/eneba-interview/backend/internal/catalog"
	"github.com/Syferis-rm/eneba-interview/backend/internal/health"
	"github.com/Syferis-rm/eneba-interview/backend/internal/httpx"
	"github.com/Syferis-rm/eneba-interview/backend/internal/product"
)

type Deps struct {
	DB *pgxpool.Pool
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
	r.Route("/api/v1", func(r chi.Router) {
		r.NotFound(httpx.NotFound)
		r.Get("/healthz", health.Handler(deps.DB))

		r.Get("/products", catalog.ListHandler(deps.DB))
		r.Get("/products/{slug}", product.DetailHandler(deps.DB))
		r.Get("/products/{slug}/offers", product.OffersHandler(deps.DB))
		r.Get("/products/{slug}/price-history", product.HistoryHandler(deps.DB))
		r.Get("/facets", catalog.FacetsHandler(deps.DB))
		r.Get("/search/suggest", catalog.SuggestHandler(deps.DB))
	})

	return r
}
