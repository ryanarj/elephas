# Elephas Backend API 🐘

[![Go Version](https://img.shields.io/badge/Go-1.23%2B-blue.svg)](https://golang.org)
[![PostgreSQL](https://img.shields.io/badge/PostgreSQL-16%20%2B%20pgvector-336791.svg)](https://github.com/pgvector/pgvector)
[![Status](https://img.shields.io/badge/Status-Production%20Ready-success.svg)](#)

The dedicated backend microservice powering **TheraPet** — the veterinary-calibrated behavioral medicine and lifetime companion iOS application.

---

## 🏛️ Architecture Overview

Elephas is built with idiomatic Go standard library and decoupled domain layers:

```
elephas/
├── cmd/
│   └── api/                # Application entrypoint (main.go)
├── internal/
│   ├── auth/               # OIDC JWKS, HMAC, and Dev token verification engines
│   ├── config/             # Environment configuration loading & validation
│   ├── database/           # PostgreSQL pool management & migration runner
│   ├── domain/             # Core business models, metrics & lifetime math
│   ├── handler/            # HTTP REST & SSE streaming handlers
│   ├── logger/             # Structured logging (slog) with X-Request-ID
│   ├── metrics/            # APM Prometheus collectors & histograms
│   ├── middleware/         # Auth, Rate limiting, Recovery, Logging, Metrics
│   ├── repository/         # SQL persistence layer with pgvector cosine similarity
│   └── server/             # HTTP router registration & server lifecycle
├── k8s/                    # Production Kubernetes manifests (HPA, Service, Pods)
├── migrations/             # Sequential SQL migration files
├── monitoring/             # Grafana cloud dashboards
└── documentation/          # Architectural plans, schemas, and specifications
```

---

## 🚀 Quickstart

### Prerequisites
- **Go 1.23+**
- **Docker & Docker Compose** (for PostgreSQL + pgvector)

### 1. Start Database & Backend with Docker Compose
```bash
make compose-up
```
This spins up PostgreSQL 16 with `pgvector` enabled and starts the Elephas backend at `http://localhost:8080`.

### 2. Local Native Development
If running PostgreSQL locally or via Docker Compose, run the backend natively:
```bash
# Copy environment configuration
cp .env.example .env

# Run server
make run
```

---

## 🧪 Testing

Elephas features an exhaustive unit test suite using `net/http/httptest` and `go-sqlmock`:

```bash
# Run all unit tests
make test

# Run tests with race detection
make test-race

# Generate HTML test coverage report
make test-coverage
```

---

## 🔑 Authentication Modes

Elephas operates as an **OAuth 2.0 / OIDC Resource Server**:

| Mode | `AUTH_MODE` | Description |
| :--- | :--- | :--- |
| **Local (HMAC)** | `local` | Validates HS256 tokens using `JWT_SECRET`. |
| **OIDC / Supabase** | `oidc` | Verifies asymmetric RS256/ES256 tokens using cached JWKS public keys. |
| **Dev Mode** | `dev` | Permissive token verifier for offline Xcode simulator workflows. |

---

## 📡 API Endpoints Summary

- **System & Observability**:
  - `GET /health` — Liveness & database connectivity probe
  - `GET /metrics` — Prometheus metrics (Basic Auth protected)
- **Pets & Behavioral Tracking**:
  - `GET /api/v1/pets`, `POST /api/v1/pets`, `GET /api/v1/pets/{id}`
  - `POST /api/v1/pets/{id}/check-ins`, `GET /api/v1/pets/{id}/check-ins`
  - `POST /api/v1/pets/{id}/incidents`, `GET /api/v1/pets/{id}/incidents`
  - `POST /api/v1/pets/{id}/training`, `GET /api/v1/pets/{id}/training`
- **Lifetime Behavioral Journey**:
  - `GET /api/v1/pets/{id}/lifetime/summary` — Life stage, human age, 3-3-3 phase, Harmony XP
  - `GET /api/v1/pets/{id}/lifetime/badges` — 16 unlocked/locked achievement badges
  - `POST /api/v1/pets/{id}/lifetime/badges/{badge_id}/unlock` — Manually unlock milestone
  - `GET /api/v1/pets/{id}/lifetime/timeline` — Chronological behavioral milestones
- **Clinical Analytics & Telehealth**:
  - `GET /api/v1/pets/{id}/analytics/fas-trend?range={30d|90d|lifetime}`
  - `GET /api/v1/pets/{id}/analytics/trigger-frequency`
  - `GET /api/v1/pets/{id}/clinical-report`
- **Conversations & Semantic Memory**:
  - `POST /api/v1/pets/{id}/conversations`, `GET /api/v1/conversations/{id}/stream` (SSE)
  - `POST /api/v1/pets/{id}/memories`, `GET /api/v1/pets/{id}/memories/search` (pgvector)
- **Owner Account & Household Dynamics**:
  - `GET /v1/users/me/profile`, `PATCH /v1/users/me/profile` — Handler signalment & display name
  - `GET /v1/users/me/household`, `PUT /v1/users/me/household` — Household living environment & handling rules
  - `GET /v1/users/me/emergency-contacts`, `PUT /v1/users/me/emergency-contacts` — Veterinary quick-triage
  - `GET /v1/users/me/caregivers`, `POST /v1/users/me/caregivers`, `DELETE /v1/users/me/caregivers/{caregiver_id}` — Care team
  - `GET /v1/users/me/aggregate-stats` — Cross-pet check-in streak and session totals
- **Webhooks**:
  - `POST /v1/webhooks/auth` — IdP lifecycle webhook synchronization

---

## 📄 License
Internal proprietary — Developed for TheraPet Companion App.
