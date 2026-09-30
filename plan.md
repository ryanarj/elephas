# Comprehensive Testing Plan: All Endpoints & Database Calls

## Goal Description
Implement an exhaustive, robust testing suite for the Elephas backend API and PostgreSQL database layer. The plan covers:
1. **HTTP Endpoint & Routing Testing**: Every endpoint (Pets, Daily Check-Ins, Incidents, Training Sessions, Analytics & Clinical Reports, Conversations, SSE Message Streaming, Attachments, Memories, Health) using Go's standard library `net/http/httptest`.
2. **Database & Repository Testing**: Every SQL query, transaction, row scan, and error branch across all repositories (`PetRepository`, `CheckInRepository`, `IncidentRepository`, `TrainingRepository`, `ConversationRepository`, `MemoryRepository`, including pgvector search) using `DATA-DOG/go-sqlmock` for fast, zero-dependency unit tests.
3. **Live Database Integration Testing**: Real database verification tests against the local PostgreSQL (`elephas_db` with `pgvector` 0.8.1 enabled) to guarantee syntax validity, constraint adherence, foreign key cascading, and JSONB handling.
4. **Middleware & Server Integration Testing**: `AuthMiddleware` token parsing, fallback behaviors, and full request-response lifecycle testing.

---

## User Review Required
> [!IMPORTANT]
> **Router Decoupling (`internal/server` or `internal/handler.NewRouter`)**:
> Currently, route registration is hardcoded directly inside `cmd/api/main.go`'s `main()` function. To allow clean HTTP testing via `httptest.NewServer` and `httptest.NewRecorder` without port binding or background processes, we will extract a `NewRouter(db *sql.DB) http.Handler` function (or `SetupRouter`). `cmd/api/main.go` will simply call this function. This is non-breaking and follows Go best practices.

> [!NOTE]
> **Dependency Addition**:
> We will add `github.com/DATA-DOG/go-sqlmock v1.5.2` as a test dependency in `go.mod`. It requires no external binaries or Docker containers and executes repository tests in milliseconds.

---

## Architecture & Test Coverage Overview

```mermaid
flowchart TD
    subgraph HTTP_Layer ["HTTP Endpoint Testing (httptest)"]
        A[httptest.NewRequest / httptest.NewRecorder]
        M[AuthMiddleware]
        H[Handler Stack]
        A --> M --> H
        H -->|Pets / CheckIns / Incidents| H1[CRUD Endpoints]
        H -->|Analytics / Trends / Reports| H2[Calculations & Aggregations]
        H -->|Conversations & Streaming| H3[SSE Stream & Attachments]
        H -->|Memories| H4[Semantic & Behavior State]
    end

    subgraph DB_Layer ["Database Testing Strategy"]
        S[Unit Tests: go-sqlmock]
        I[Integration Tests: Real PostgreSQL]
        H1 & H2 & H3 & H4 --> S
        H1 & H2 & H3 & H4 --> I
        S -->|Zero DB Dependency| S1[Query Matching, Scans, Errors, Tx Rollback]
        I -->|elephas_db| I1[Foreign Keys, pgvector Cosine ops, Constraints]
    end
```

---

## Proposed Changes

### Component 1: Architecture Refactoring for Router Testing

#### [NEW] `internal/server/router.go`
Create a dedicated router factory:
- `NewRouter(db *sql.DB) http.Handler`
- Registers all 21 endpoints, health check, and wraps with `middleware.AuthMiddleware`.

#### [MODIFY] `cmd/api/main.go`
- Delegate router instantiation to `server.NewRouter(db)`.
- Eliminates duplicated routing code and allows unit/integration tests to instantiate the exact router used in production.

---

### Component 2: HTTP Endpoint Tests (`net/http/httptest`)

All handler tests will test:
1. Status codes (200, 201, 204, 400, 404, 500)
2. Path parameters (`r.PathValue(...)`)
3. Query string handling (defaults and overrides)
4. Valid & invalid JSON bodies
5. Response payload structure and headers (`Content-Type: application/json`, `text/event-stream`)

#### [MODIFY] `internal/handler/pet_handler_test.go`
- Replace dummy route mock with real `PetHandler` and mock-backed `PetRepository`:
  - `TestCreatePet`: Valid pet profile, defaults (`species="Dog"`, `baseline_fas=2`), invalid JSON, DB error.
  - `TestListPets`: User-scoped listing, empty list fallback `[]`.
  - `TestGetPet`: Success 200 with full fields, missing ID 400, not found 404.
  - `TestDeletePet`: Success 204 No Content, missing ID 400, DB failure 500.

#### [NEW] `internal/handler/checkin_handler_test.go`
- `TestPostCheckIn`:
  - Success 201 with returned ID and timestamps.
  - Defaulting `check_in_date` to today (`time.Now().Format("2006-01-02")`) if omitted.
  - Missing `pet_id` validation (400).
  - Malformed JSON body (400).
  - Repository upsert failure (500).

#### [NEW] `internal/handler/incident_handler_test.go`
- `TestPostIncident`:
  - Success 201 with generated UUID.
  - Validation: missing `pet_id` or `trigger_name` (400).
  - Malformed JSON (400).
  - Repository failure (500).

#### [NEW] `internal/handler/training_handler_test.go`
- `TestPostTrainingSession`:
  - Success 201 with `TrainingSessionResponse`.
  - Verification of adaptive metrics computation (`consecutiveCalmDepartures`, `nextSuggestedDurationSeconds`).
  - Missing `pet_id` validation (400).
  - Malformed JSON (400).

#### [MODIFY] `internal/handler/analytics_handler_test.go`
- Replace dummy route mock with real `AnalyticsHandler`:
  - `TestGetMetricsSummary`: Calculation of check-in streak, weekly average FAS, mental enrichment minutes sum, weekly incident count, calm success rate, high-risk bite history (`dunbar_bite_level >= 3`), and 404 for missing pet.
  - `TestGetFASTrend`: Default `days=30`, custom `?days=14`, trend calculation (`improving`, `worsening`, `stable`), data points mapping.
  - `TestGetTriggerFrequency`: Aggregated triggers, incident count, empty triggers fallback `[]`.
  - `TestGetClinicalReport`: Complete report assembly matching client specification.

#### [NEW] `internal/handler/conversation_handler_test.go`
- `TestCreateConversation`: Success 201, missing `pet_id` (400), invalid JSON (400).
- `TestListConversations`: Query parameter filters (`pet_id`, `limit`), `has_more` calculation.
- `TestDeleteConversation`: Success 204 No Content.
- `TestGetMessages`: Pagination with `limit` and `before_id`.
- `TestPostMessageStream_SSE`:
  - Validates `Content-Type: text/event-stream`, `Cache-Control: no-cache`.
  - Verifies event frames: `event: message_start`, `event: content_block_delta`, `event: message_stop`.
  - Confirms assistant response message persistence.
- `TestGenerateAttachmentURL`: S3 presigned URL generation and 15-minute expiration calculation.

#### [NEW] `internal/handler/memory_handler_test.go`
- `TestGetMemories`: Filter by `status` and `type`, empty fallback `[]`.
- `TestPutMemory`: Upsert memory, default type `BEHAVIOR`, default status `ACTIVE`, auto-generated `memory_id` when absent.
- `TestDeleteMemory`: Archive memory (soft delete) returning 204 No Content.

#### [NEW] `internal/handler/health_test.go`
- `TestHealthEndpoint`:
  - DB connected and responsive -> `status: "ok"`.
  - DB handle open but ping failing -> `status: "db_unreachable"`.
  - DB nil -> `status: "no_db"`.

---

### Component 3: Middleware Testing

#### [NEW] `internal/middleware/auth_test.go`
- `TestAuthMiddleware_WithBearerToken`: Extracts user ID from `Authorization: Bearer <user_id>`.
- `TestAuthMiddleware_MissingToken`: Falls back to default development user `usr_99XBYZ000000000000000000`.
- `TestGetUserID`: Verifies context extraction.

---

### Component 4: Database & Repository Unit Tests (`DATA-DOG/go-sqlmock`)

Test exact SQL matching, parameter binding, row scanning, null handling, and transaction lifecycle.

#### [NEW] `internal/repository/pet_repo_test.go`
- `TestCreateUser`: Tests `INSERT ... ON CONFLICT DO NOTHING`.
- `TestCreatePet`: Tests insert with explicit ID and auto-generated UUID, RETURNING scan, JSON behavior serialization.
- `TestGetPetByID`: Tests scanning full row with nullable `birth_date` and `age`, JSON unmarshal of behaviors, and `sql.ErrNoRows` returning `"pet not found"`.
- `TestListPetsByUser`: Tests multi-row scanning ordered by `created_at DESC`.
- `TestDeletePet`: Tests deletion query and execution errors.

#### [NEW] `internal/repository/checkin_repo_test.go`
- `TestUpsertCheckIn`: Tests conflict update query and RETURNING scan.
- `TestGetCheckInsByPetID`: Tests date-filtered query (`days > 0`) and all-time query (`days = 0`), verifies timestamp-to-date formatting.
- `TestGetCheckInDatesDescending`: Tests row iteration and date string slice generation.

#### [NEW] `internal/repository/incident_repo_test.go`
- `TestCreateIncident`: Tests insertion with custom and default timestamps.
- `TestGetIncidentCount`: Tests count query with and without timeframe filter.
- `TestGetTopTriggers`: Tests left join with `behavior_triggers`, category coalescing, and average metric calculations.

#### [NEW] `internal/repository/training_repo_test.go`
- `TestCreateTrainingSession`: Tests insert with nullable sound/volume/clicks/treats columns.
- `TestGetSessionsByPetID`: Tests scan with null handling into struct pointers.

#### [NEW] `internal/repository/conversation_repo_test.go`
- `TestCreateConversation`: Tests insert with default status `ACTIVE`.
- `TestGetConversationsByUser`: Tests filtering by `pet_id` and limit.
- `TestGetConversationByID`: Tests single-row scan and not found error.
- `TestDeleteConversation`: Tests update to `DELETED` status.
- `TestInsertMessageTx`:
  - **Transaction test**: Tests `tx.Begin()`, sequence calculation `MAX(sequence_number) + 1`, message insert, conversation `updated_at` touch, and `tx.Commit()`.
  - Tests rollback scenario on failure.
- `TestGetMessagesByConversation`: Tests pagination with `before_id` subquery vs standard limit.

#### [NEW] `internal/repository/memory_repo_test.go`
- `TestGetMemoriesByPet`: Tests dynamic query generation with variable argument positioning (`$1`, `$2`, `$3`).
- `TestSaveMemory`: Tests upsert query with conflict resolution.
- `TestDeleteMemory`: Tests soft-delete (`UPDATE ... SET status = 'ARCHIVED'`).
- `TestVectorSearch`: Tests cosine similarity query using pgvector operator `<=>`.

#### [NEW] `internal/database/db_test.go`
- `TestConnect_InvalidDSN`: Tests connection failure handling and descriptive error wrapping.

---

### Component 5: Live Database Integration Tests (`-tags=integration`)

#### [NEW] `internal/repository/integration_test.go`
- Integration tests using build tag `//go:build integration`.
- Connects to local PostgreSQL (`elephas_db`).
- Creates a test sandbox user and pet, runs real database queries through all 6 repositories, verifies `pgvector` index queries and transaction isolation, and cleans up after completion.

---

## Verification Plan

### Automated Tests
Run unit tests (handlers, middleware, repositories with sqlmock):
```bash
go test -v -race ./internal/...
```

Run integration tests against real PostgreSQL:
```bash
go test -v -tags=integration ./internal/repository/...
```

Check test coverage across the codebase:
```bash
go test -coverprofile=coverage.out ./...
go tool cover -func=coverage.out
```

### Manual Verification
1. Verify `go test ./...` completes with 0 errors and high coverage across handlers, repos, middleware, domain, and server.
2. Verify that running `cmd/api` compiles and starts cleanly without any regression.
