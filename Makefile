SHELL := /bin/zsh
.DEFAULT_GOAL := help

-include .env
export

DATABASE_URL ?= postgres://aurelia:aurelia_dev_password@localhost:5432/aurelia?sslmode=disable
MIGRATIONS_DIR := backend/internal/db/migrations

.PHONY: help check-tools up up-all down ps logs \
        migrate-up migrate-down migrate-create sqlc \
        test-be test-be-int test-fe test-e2e lint

help: ## Show available Makefile targets
	@grep -E '^[a-zA-Z0-9_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

check-tools: ## Verify local development tools are installed
	@for cmd in docker go node pnpm migrate sqlc; do \
		if command -v $$cmd >/dev/null 2>&1; then \
			echo "[OK]      $$cmd"; \
		else \
			echo "[MISSING] $$cmd"; \
		fi; \
	done

# --- Docker Infrastructure ---
up: ## Start PostgreSQL 16 and Redis 7 containers for local development
	docker compose up -d postgres redis

up-all: ## Build and start full stack (postgres, redis, backend, frontend, caddy)
	docker compose --profile app up -d --build

down: ## Stop all containers
	docker compose --profile app down

ps: ## Show container status
	docker compose --profile app ps

logs: ## Tail container logs
	docker compose --profile app logs -f

# --- Database & Code Generation ---
migrate-up: ## Apply all up database migrations
	migrate -path $(MIGRATIONS_DIR) -database "$(DATABASE_URL)" up

migrate-down: ## Rollback 1 database migration
	migrate -path $(MIGRATIONS_DIR) -database "$(DATABASE_URL)" down 1

migrate-create: ## Create a new migration (usage: make migrate-create name=init_schema)
	@test -n "$(name)" || (echo "Usage: make migrate-create name=<migration_name>" && exit 1)
	migrate create -ext sql -dir $(MIGRATIONS_DIR) -seq $(name)

sqlc: ## Regenerate type-safe Go SQL code via sqlc
	cd backend && sqlc generate

# --- Testing & Quality ---
test-be: ## Run Go unit & edge-case tests with race detector
	cd backend && go test -race -coverprofile=coverage.out ./internal/...

test-be-int: ## Run Go integration tests (requires Docker / PG16 + Redis7)
	cd backend && go test -race -tags=integration ./...

test-fe: ## Run Frontend typecheck, lint, and Vitest unit tests
	cd frontend && pnpm typecheck && pnpm lint && pnpm test:unit

test-e2e: ## Run Playwright E2E tests
	cd frontend && pnpm test:e2e

lint: ## Run Go vet and Frontend lint
	cd backend && go vet ./...
	cd frontend && pnpm lint
