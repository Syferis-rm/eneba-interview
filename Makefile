# Load backend/.env (if present) and export it to every recipe.
-include backend/.env
export

.PHONY: help dev db db-down migrate seed reseed api web test vet build

help: ## list targets
	@grep -hE '^[a-z-]+:.*##' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-10s %s\n", $$1, $$2}'

# -j2 runs both in parallel in one terminal; Ctrl+C stops both.
dev: db ## start Postgres, then the API and the frontend together
	$(MAKE) -j2 api web

db: ## start local Postgres (docker) and wait until it's ready
	docker compose up -d --wait db

db-down: ## stop local Postgres (data is kept in a volume)
	docker compose down

migrate: ## apply database migrations
	cd backend && go run ./cmd/migrate

seed: ## load demo data into an empty database
	cd backend && go run ./cmd/seed

reseed: ## wipe catalog/orders/homepage and load demo data again
	cd backend && go run ./cmd/seed -reset

api: ## run the Go API on :8080
	cd backend && go run ./cmd/api

web: ## run the Vite dev server on :5173 (proxies /api to :8080)
	cd frontend && npm run dev

# -p 1: packages share one test database, so run them one at a time.
test: ## run backend tests against the eneba_test database
	cd backend && go test -p 1 -count=1 ./...

vet: ## static checks
	cd backend && go vet ./... && test -z "$$(gofmt -l .)"

build: ## production builds of both apps
	cd backend && go build -o bin/api ./cmd/api
	cd frontend && npm run build
