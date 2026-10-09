# Elephas Backend — Repository Setup, Quality Gates & DX Master Plan

> **Engineering Roadmap for Developer Experience, Quality Gates, CI/CD, and OpenAPI Contracts**  
> Companion Service to `theraPet` iOS Client (`/Users/ryanarj/iosApps/theraPet`).

---

## 1. Executive Summary

The `elephas` microservice provides high-performance clinical analytics, semantic memory vectors (`pgvector`), lifetime developmental engines, and real-time LLM chat streaming for the `theraPet` native iOS application. While the core domain architecture, database schemas, and unit test suites are mature, the repository needs developer experience (DX), automation, and contract definition tooling.

This plan establishes four sequential execution phases:
1. **Phase 1: Repository Hygiene & Developer Experience (Immediate)**
   - Strict version control exclusions (`.gitignore`)
   - Deletion of legacy/orphan initialization artifacts (`main.go` at root)
   - Canonical environment configuration template (`.env.example`)
   - Comprehensive onboarding documentation (`README.md`)
2. **Phase 2: CI/CD Pipeline & Static Analysis (Automated Quality Gates)**
   - GitHub Actions CI workflow (`.github/workflows/ci.yml`)
   - Linter configuration (`.golangci.yml`) and Makefile target (`make lint`)
   - Test coverage reporting (`make test-coverage`) and race detection (`make test-race`)
3. **Phase 3: Database Migration CLI & Local Development Seeding**
   - Independent schema migration targets (`make migrate-up`, `make migrate-down`, `make migrate-status`)
   - Clinical mock seed dataset (`migrations/seed.sql`) for local development and simulator testing
4. **Phase 4: OpenAPI 3.0 Contract & Sibling iOS Synchronization**
   - Formal OpenAPI 3.0 specification (`openapi.yaml`)
   - Swift client type contract alignment with `theraPet`

---

## 2. Phase 1: Repository Hygiene & Developer Experience (DX)

### 2.1 Root `.gitignore`
Establish standard rules preventing accidental check-ins of:
- macOS system files (`.DS_Store`, `._*`)
- Go compilation outputs (`bin/`, `*.exe`, `*.test`, `coverage.out`, `coverage.html`)
- Local secrets & environment files (`.env`, `.env.local`, `*.pem`, `*.key`)
- IDE workspaces (`.idea/`, `.vscode/`, `*.swp`)
- Temporary runtimes (`tmp/`, `*.log`)

### 2.2 Orphan Root Cleanup
- Delete legacy `./main.go` (contains dead "Hello, World!" code from repository initialization).
- Ensure canonical entry point remains `./cmd/api/main.go`.

### 2.3 Canonical `.env.example`
Document all runtime configuration environment variables defined in `internal/config/config.go`:
```bash
# Server Port & Binding
PORT=8080

# PostgreSQL Connection String (requires pgvector 0.8+)
DATABASE_URL=postgres://elephas:elephas_password@localhost:5432/elephas_db?sslmode=disable

# Authentication Strategy: "local" (HMAC), "oidc" (Supabase RS256), or "dev" (Permissive)
AUTH_MODE=local
JWT_SECRET=dev-jwt-secret-elephas-local
AUTH_DEV_MODE=true

# Supabase / External OIDC Configuration (when AUTH_MODE=oidc)
AUTH_ISSUER=https://<your-project>.supabase.co/auth/v1
AUTH_AUDIENCE=authenticated
AUTH_JWKS_URL=https://<your-project>.supabase.co/auth/v1/.well-known/jwks.json
AUTH_WEBHOOK_SECRET=your-supabase-webhook-hmac-secret

# Telemetry & Observability
LOG_LEVEL=debug
LOG_FORMAT=text
METRICS_PATH=/metrics
METRICS_USER=elephas_admin
METRICS_PASSWORD=elephas_metrics_password

# Abuse Prevention & Connection Pool
RATE_LIMIT_PER_MIN=120
RATE_LIMIT_CAPACITY=60
DB_MAX_OPEN_CONNS=25
DB_MAX_IDLE_CONNS=10
```

### 2.4 Root `README.md`
Provide a quickstart manual:
- Service architecture diagram
- Prerequisites (`Go 1.23+`, `Docker Compose`, `pgvector`)
- Getting started in under 60 seconds (`make compose-up` vs `make run`)
- Testing commands (`make test`, `make test-coverage`)
- API endpoints quick reference

---

## 3. Phase 2: Automated Quality Gates & CI/CD

### 3.1 GitHub Actions Workflow (`.github/workflows/ci.yml`)
Run on every push and pull request targeting `main`:
- Setup Go 1.23 environment with caching for Go modules and build cache.
- Run `gofmt` style check (`gofmt -s -l .`).
- Execute `go vet ./...`.
- Run all unit and mock tests with race detection: `go test -v -race ./...`.
- Build container via Dockerfile: `docker build -t elephas:ci .`.

### 3.2 Linter Configuration (`.golangci.yml`)
Configure high-value linters:
- `errcheck`: Ensure unchecked errors are identified.
- `govet`: Standard compiler warnings.
- `revive`: Modern replacement for `golint`.
- `gosec`: Inspect common security pitfalls.
- `staticcheck`: Advanced static bug analysis.

### 3.3 Enhanced `Makefile`
Expand `Makefile` with targets:
- `make lint`: Run `golangci-lint run ./...`.
- `make test-coverage`: Generate and open `coverage.html`.
- `make test-race`: Run `go test -race ./...`.
- `make fmt`: Format all Go files with `gofmt -w -s .`.

---

## 4. Phase 3: Database Migration CLI & Seeding Tooling

### 4.1 Standalone Migration Runner
Support running, rolling back, and checking migration status independently of starting the web service:
- Provide `make migrate-up` and `make migrate-down` invoking `golang-migrate` CLI or an in-tree runner script.

### 4.2 Local Development Seeding (`migrations/seed.sql`)
Populate local Postgres with realistic test data for iOS simulator testing:
- Demo user (`usr_therapet_ios_client`)
- Sample dog (Golden Retriever, 3.5 yrs, 68 lbs) and rescue cat (Domestic Shorthair, 1.2 yrs, 9.5 lbs)
- Daily check-ins spanning 30 days demonstrating longitudinal FAS trends
- Trigger incidents (Thunderstorm, Vacuum Cleaner)
- Training sessions with subthreshold outcomes
- Pre-unlocked lifetime harmony badges

---

## 5. Phase 4: OpenAPI 3.0 Specification & iOS Client Sync

### 5.1 OpenAPI Specification (`openapi.yaml`)
Document all 21 REST API endpoints, query parameters, request schemas, and responses:
- `/health`, `/metrics`
- Pets CRUD (`/api/v1/pets`, `/api/v1/pets/{id}`)
- Daily Check-ins (`/api/v1/pets/{id}/check-ins`)
- Incidents (`/api/v1/pets/{id}/incidents`)
- Training Sessions (`/api/v1/pets/{id}/training`)
- Lifetime Behavioral APIs:
  - `/api/v1/pets/{id}/lifetime/summary`
  - `/api/v1/pets/{id}/lifetime/badges`
  - `/api/v1/pets/{id}/lifetime/badges/{badge_id}/unlock`
  - `/api/v1/pets/{id}/lifetime/timeline`
- Analytics & Clinical Reports:
  - `/api/v1/pets/{id}/analytics/fas-trend`
  - `/api/v1/pets/{id}/analytics/trigger-frequency`
  - `/api/v1/pets/{id}/clinical-report`
- Conversations & SSE Chat Streaming:
  - `/api/v1/pets/{id}/conversations`
  - `/api/v1/conversations/{id}/stream`
- Semantic Memory Vectors:
  - `/api/v1/pets/{id}/memories`
- Auth Webhooks:
  - `/v1/webhooks/auth`

---

## 6. Execution Roadmap & Checklist

| Phase | Milestone | Status |
| :--- | :--- | :--- |
| **Phase 1** | Add `.gitignore` | ✅ Completed |
| **Phase 1** | Remove orphan root `main.go` | ✅ Completed |
| **Phase 1** | Add `.env.example` | ✅ Completed |
| **Phase 1** | Create comprehensive root `README.md` | ✅ Completed |
| **Phase 2** | Add `.github/workflows/ci.yml` | ✅ Completed |
| **Phase 2** | Add `.golangci.yml` & `make lint`, `make test-coverage` | ✅ Completed |
| **Phase 3** | Add `migrations/seed.sql` & migration Makefile targets | ✅ Completed |
| **Phase 4** | Generate OpenAPI 3.0 spec (`openapi.yaml`) | ✅ Completed |
