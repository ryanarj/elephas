.PHONY: help build build-linux test test-race test-coverage fmt lint run docker-build docker-run compose-up compose-down compose-logs compose-prod-up compose-prod-down compose-prod-logs hetzner-provision hetzner-deploy hetzner-backup clean

IMAGE_NAME ?= elephas:latest
PORT ?= 8080

help: ## Display available commands
	@echo "Elephas Backend Management"
	@echo "Usage: make <target>"
	@echo ""
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}'

build: ## Build local binary for current OS
	go build -ldflags="-s -w" -o bin/elephas ./cmd/api

build-linux: ## Cross-compile static Linux binary (same as Docker container)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o bin/elephas-linux-amd64 ./cmd/api

test: ## Run all unit tests
	go test -v ./internal/...

test-race: ## Run all tests with Go race detector
	go test -v -race ./internal/...

test-coverage: ## Generate test coverage profile and HTML report
	go test -coverprofile=coverage.out ./internal/...
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report written to coverage.html"

fmt: ## Format Go code according to standard style
	gofmt -s -w .

lint: ## Run go vet and golangci-lint
	go vet ./...
	@which golangci-lint > /dev/null && golangci-lint run ./... || echo "golangci-lint not installed, skipped."

run: ## Run application locally using default configuration
	PORT=$(PORT) go run ./cmd/api

docker-build: ## Build Docker container image locally
	docker build -t $(IMAGE_NAME) .

docker-run: ## Run Docker container locally with standalone defaults
	docker run --rm -p $(PORT):$(PORT) -e PORT=$(PORT) -e LOG_LEVEL=debug $(IMAGE_NAME)

compose-up: ## Start PostgreSQL + pgvector and Elephas backend via Docker Compose
	docker compose up --build -d

compose-down: ## Stop Docker Compose services and clean up containers
	docker compose down

compose-logs: ## Tail logs from all Docker Compose services
	docker compose logs -f

seed: ## Seed local PostgreSQL database with development dataset
	@which psql > /dev/null && psql "$(DATABASE_URL)" -f migrations/seed.sql || echo "psql CLI not found. Try 'make seed-docker' if using docker-compose."

seed-docker: ## Seed database inside docker compose container
	docker compose exec -T postgres psql -U elephas -d elephas_db -f - < migrations/seed.sql

compose-prod-up: ## Start production stack (Caddy + Elephas + Postgres) via docker-compose.prod.yml
	docker compose -f docker-compose.prod.yml --env-file .env up --build -d

compose-prod-down: ## Stop production Docker Compose stack
	docker compose -f docker-compose.prod.yml down

compose-prod-logs: ## Tail logs from production Docker Compose stack
	docker compose -f docker-compose.prod.yml logs -f

hetzner-provision: ## Provision Hetzner Cloud firewall, VPC, volume, and server via hcloud CLI
	./deploy/hetzner/provision.sh

hetzner-deploy: ## Deploy Elephas production stack to Hetzner server (set HETZNER_HOST=<ip>)
	./deploy/hetzner/deploy.sh $(HETZNER_HOST)

hetzner-backup: ## Run PostgreSQL + pgvector compressed backup snapshot
	./deploy/hetzner/backup.sh

clean: ## Clean built binaries, coverage artifacts and temporary files
	rm -rf bin/ coverage.out coverage.html
