# Common tasks. Run `make help` to list them.
APP      := server
BIN      := bin/$(APP)
MODULE   := github.com/raymondsugiarto/point-of-sale-api
VERSION  ?= $(shell git describe --tags --always 2>/dev/null || echo dev)
GOLANGCI := go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@latest

.PHONY: help run build test cover lint fmt tidy docker migrate-create migrate-up migrate-down migrate-version migrate-force
help: ## Show this help
	@grep -E '^[a-z]+:.*## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*## "}{printf "  %-8s %s\n", $$1, $$2}'

run: ## Run locally (config/resources/*.yml + .env + env overrides)
	go run ./cmd/$(APP) serve

build: ## Build a static binary into bin/
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X $(MODULE)/internal/cli.version=$(VERSION)" -o $(BIN) ./cmd/$(APP)

test: ## Run tests with the race detector
	go test -race -count=1 ./...

cover: ## Run tests and open the coverage report
	go test -race -coverprofile=coverage.out ./... && go tool cover -html=coverage.out

lint: ## Run golangci-lint
	$(GOLANGCI) run ./...

fmt: ## Format code (gofmt + goimports via golangci-lint)
	$(GOLANGCI) fmt ./...

tidy: ## Tidy go.mod/go.sum
	go mod tidy

docker: ## Build the container image
	docker build -t $(APP):local .

# ---- Migrations (docs/database-standards.md §4) ------------------------------------------------
# Thin wrappers over `server db migrate …` (internal/cli/migrate.go): same embedded files as the
# server's startup auto-migrate, same config (config/resources/*.yml + .env + env overrides).
# `step` and `schema` are optional; an empty value means "all" / the configured schema.
MIGRATE      ?= migrate
MIGRATIONS   := db/migrations/postgres

migrate-create: ## New up/down pair: make migrate-create name=create_item
	@test -n "$(name)" || (echo "usage: make migrate-create name=<verb>_<scope>" && exit 1)
	$(MIGRATE) create -ext sql -dir $(MIGRATIONS) -seq $(name)

migrate-up: ## Apply pending migrations (step=N for N only, schema=x for another schema)
	@echo "--- running db migration ---"
	@go run ./cmd/$(APP) db migrate up $(step) --schema=$(schema)

migrate-down: ## Roll back one migration (step=N for N, schema=x)
	@echo "--- rolling back db migration ---"
	@go run ./cmd/$(APP) db migrate down $(step) --schema=$(schema)

migrate-version: ## Print the current migration version (schema=x)
	@go run ./cmd/$(APP) db migrate version --schema=$(schema)

migrate-force: ## Recover from a dirty state: make migrate-force version=N
	@test -n "$(version)" || (echo "usage: make migrate-force version=N" && exit 1)
	@go run ./cmd/$(APP) db migrate force $(version) --schema=$(schema)
