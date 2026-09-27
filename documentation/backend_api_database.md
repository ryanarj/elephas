AI Pet Behavior Chat Application — API & Database Deep Dive
1. Relational Database Schema (PostgreSQL + pgvector)
The database design uses standard relational tables for entity state and pgvector for long-term semantic memory retrieval.
Data Model & Indexing Strategies



SQL
-- Enable required extensions
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS "vector";

-- Enums
CREATE TYPE user_role AS ENUM ('user', 'assistant', 'system');
CREATE TYPE memory_type AS ENUM ('FACT', 'PREFERENCE', 'GOAL', 'BEHAVIOR', 'CONSTRAINT', 'TEMPORARY_CONTEXT');
CREATE TYPE memory_status AS ENUM ('ACTIVE', 'SUPERSEDED', 'ARCHIVED');
CREATE TYPE conversation_status AS ENUM ('ACTIVE', 'ARCHIVED', 'DELETED');

-- 1. Users Table
CREATE TABLE users (
    user_id VARCHAR(32) PRIMARY KEY,
    email VARCHAR(255) UNIQUE NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. Pets Table
CREATE TABLE pets (
    pet_id VARCHAR(32) PRIMARY KEY,
    user_id VARCHAR(32) NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    species VARCHAR(50) NOT NULL,
    breed VARCHAR(100),
    age INT,
    weight_lbs NUMERIC(5, 2),
    known_behaviors JSONB DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 3. Conversations Table
CREATE TABLE conversations (
    conversation_id VARCHAR(32) PRIMARY KEY,
    user_id VARCHAR(32) NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    pet_id VARCHAR(32) NOT NULL REFERENCES pets(pet_id) ON DELETE CASCADE,
    title VARCHAR(255) NOT NULL,
    summary TEXT DEFAULT '',
    status conversation_status NOT NULL DEFAULT 'ACTIVE',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 4. Messages Table
CREATE TABLE messages (
    message_id VARCHAR(32) PRIMARY KEY,
    conversation_id VARCHAR(32) NOT NULL REFERENCES conversations(conversation_id) ON DELETE CASCADE,
    user_id VARCHAR(32) NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    pet_id VARCHAR(32) NOT NULL REFERENCES pets(pet_id) ON DELETE CASCADE,
    role user_role NOT NULL,
    content TEXT NOT NULL,
    token_count INT NOT NULL DEFAULT 0,
    sequence_number INT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_conversation_sequence UNIQUE (conversation_id, sequence_number)
);

-- 5. Long-Term Semantic Memories Table
CREATE TABLE memories (
    memory_id VARCHAR(32) PRIMARY KEY,
    user_id VARCHAR(32) NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    pet_id VARCHAR(32) NOT NULL REFERENCES pets(pet_id) ON DELETE CASCADE,
    type memory_type NOT NULL,
    value TEXT NOT NULL,
    status memory_status NOT NULL DEFAULT 'ACTIVE',
    importance REAL NOT NULL CHECK (importance BETWEEN 0.0 AND 1.0),
    confidence REAL NOT NULL CHECK (confidence BETWEEN 0.0 AND 1.0),
    source_conversation_id VARCHAR(32) REFERENCES conversations(conversation_id) ON DELETE SET NULL,
    source_message_id VARCHAR(32) REFERENCES messages(message_id) ON DELETE SET NULL,
    expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    embedding vector(1536) -- Standard embedding dimension
);

-- 6. Attachments Table
CREATE TABLE attachments (
    attachment_id VARCHAR(32) PRIMARY KEY,
    conversation_id VARCHAR(32) NOT NULL REFERENCES conversations(conversation_id) ON DELETE CASCADE,
    message_id VARCHAR(32) REFERENCES messages(message_id) ON DELETE SET NULL,
    s3_key VARCHAR(1024) NOT NULL,
    mime_type VARCHAR(100) NOT NULL,
    file_size_bytes BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 7. Idempotency Table
CREATE TABLE idempotency_keys (
    user_id VARCHAR(32) NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    idempotency_key VARCHAR(128) NOT NULL,
    response_payload JSONB,
    status VARCHAR(20) NOT NULL DEFAULT 'PROCESSING',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, idempotency_key)
);


Critical Performance Indexes



SQL
-- Fast message pagination & chat history retrieval
CREATE INDEX idx_messages_conversation_seq 
ON messages(conversation_id, sequence_number DESC);

-- Fast user dashboard / conversation listing
CREATE INDEX idx_conversations_user_updated 
ON conversations(user_id, updated_at DESC);

-- Fast pet profile resolution
CREATE INDEX idx_pets_user 
ON pets(user_id);

-- Partitioned Index for Data Isolation & Memory Lookup
CREATE INDEX idx_memories_scoped_lookup 
ON memories(user_id, pet_id, status);

-- HNSW Vector Similarity Index (Cosine Distance)
CREATE INDEX idx_memories_vector_hnsw 
ON memories 
USING hnsw (embedding vector_cosine_ops)
WHERE status = 'ACTIVE';


2. Optimized SQL & Vector Query Access Patterns
Query 1: Pet-Scoped Vector Search with Hybrid Filtering
When a user sends a message, context search runs only against active, non-expired memories for that specific pet and user.



SQL
SELECT 
    memory_id,
    type,
    value,
    importance,
    confidence,
    -- Calculate cosine similarity score (1 - cosine distance)
    (1 - (embedding <=> :query_embedding::vector)) AS similarity_score
FROM memories
WHERE user_id = :current_user_id
  AND pet_id = :current_pet_id
  AND status = 'ACTIVE'
  AND (expires_at IS NULL OR expires_at > NOW())
ORDER BY embedding <=> :query_embedding::vector
LIMIT :top_k;


Query 2: Paginated Chat History Fetch
Retrieves recent messages up to a specific token threshold or batch size without scanning full tables.



SQL
SELECT 
    message_id,
    role,
    content,
    token_count,
    sequence_number,
    created_at
FROM messages
WHERE conversation_id = :conversation_id
  AND user_id = :current_user_id
ORDER BY sequence_number DESC
LIMIT :page_size;


Query 3: Atomic Message Insertion & Sequence Increment
Calculates and inserts the next sequence number within an isolated transaction.



SQL
INSERT INTO messages (
    message_id, 
    conversation_id, 
    user_id, 
    pet_id, 
    role, 
    content, 
    token_count, 
    sequence_number
)
VALUES (
    :message_id, 
    :conversation_id, 
    :user_id, 
    :pet_id, 
    :role, 
    :content, 
    :token_count,
    COALESCE(
        (SELECT MAX(sequence_number) + 1 
         FROM messages 
         WHERE conversation_id = :conversation_id), 
        1
    )
);


3. Frontend client API documentation

This is the contract a mobile or web client should implement against the running Go API (`cmd/api/main.go`). Field names and status codes below match the current handlers, not the older schema sketches in sections 1–2.

Base URL and conventions

- Local default: `http://localhost:8080` (`PORT` env overrides).
- JSON request bodies: `Content-Type: application/json`.
- JSON responses: `Content-Type: application/json`.
- Chat completions: `POST .../messages` returns `text/event-stream` (SSE), not JSON.
- There are two path prefixes. Use them exactly as listed:
  - `/v1/...` pets, conversations, memories, attachments
  - `/api/v1/...` check-ins, incidents, training, analytics
- There is no CORS middleware. Native iOS/Android clients are fine. A browser app on another origin needs a same-origin proxy or CORS added later.
- There is no `PATCH /v1/pets/{pet_id}` and no signup/login route. Users are implied by the auth header.

Authentication

Every route (including `/health`) runs through auth middleware.

```
Authorization: Bearer <user_id>
```

Current development behavior: the Bearer value is used as the `user_id` string. It is not JWT-validated. If the header is omitted, the server uses:

`usr_99XBYZ000000000000000000`

`POST /v1/pets` upserts that user (`email` = `{user_id}@elephas.app`) before inserting the pet. Send a stable per-device or per-account id so pets stay scoped to one client.

Errors

Failed JSON handlers return:

```json
{ "error": "Missing pet_id" }
```

Typical codes: `400` bad body/params, `404` missing resource, `500` server/database error. `204` responses have an empty body.

Health

`GET /health`

```json
{ "status": "ok", "time": "2026-09-27T18:45:00Z" }
```

`status` is `ok` (DB ping succeeded), `db_unreachable` (handle is open but ping failed), or `no_db` (API started without Postgres).

Enums (exact strings)

| Field | Values |
| --- | --- |
| `species` | `Dog`, `Cat` |
| `sleep_quality` / analytics `sleepQuality` | `Poor`, `Normal`, `Great` |
| `outcome_rating` | `calm`, `alert`, `distressed` |
| `tool_type` | `departure`, `soundDesensitization`, `clicker` |
| `role` | `user`, `assistant`, `system` |
| `status` (conversation) | `ACTIVE`, `ARCHIVED`, `DELETED` |
| `type` (memory) | `FACT`, `PREFERENCE`, `GOAL`, `BEHAVIOR`, `CONSTRAINT`, `TEMPORARY_CONTEXT` |
| `status` (memory) | `ACTIVE`, `SUPERSEDED`, `ARCHIVED` |

JSON naming is mixed: pets/chat/memory use snake_case; metrics/analytics use camelCase. Copy the examples.

Endpoint index

| Method | Path | Success |
| --- | --- | --- |
| GET | `/health` | 200 |
| POST | `/v1/pets` | 201 |
| GET | `/v1/pets` | 200 |
| GET | `/v1/pets/{pet_id}` | 200 |
| DELETE | `/v1/pets/{pet_id}` | 204 |
| POST | `/api/v1/check-ins` | 201 |
| POST | `/api/v1/incidents` | 201 |
| POST | `/api/v1/training-sessions` | 201 |
| GET | `/api/v1/pets/{pet_id}/metrics/summary` | 200 |
| GET | `/api/v1/pets/{pet_id}/analytics/fas-trend` | 200 |
| GET | `/api/v1/pets/{pet_id}/analytics/trigger-frequency` | 200 |
| GET | `/api/v1/pets/{pet_id}/clinical-report` | 200 |
| POST | `/v1/conversations` | 201 |
| GET | `/v1/conversations` | 200 |
| DELETE | `/v1/conversations/{conversation_id}` | 204 |
| GET | `/v1/conversations/{conversation_id}/messages` | 200 |
| POST | `/v1/conversations/{conversation_id}/messages` | 200 SSE |
| POST | `/v1/conversations/{conversation_id}/attachments` | 200 |
| GET | `/v1/pets/{pet_id}/memories` | 200 |
| PUT | `/v1/memories/{memory_id}` | 200 |
| DELETE | `/v1/memories/{memory_id}` | 204 |

Suggested client flow

1. `GET /health` until `status` is `ok`.
2. Create or list pets (`POST`/`GET /v1/pets`). Persist `pet_id` (UUID from Postgres).
3. Log daily check-ins, incidents, and training against that `pet_id`.
4. Drive dashboards from the `/api/v1/pets/{pet_id}/...` analytics routes.
5. Open a conversation with `pet_id`, then `POST` messages and consume SSE; reload history with `GET` messages.

Pets

`POST /v1/pets` — create. Sets `user_id` from auth. Defaults: `species` = `Dog`, `baseline_fas` = `2` if omitted or 0.

```json
{
  "name": "Max",
  "species": "Dog",
  "breed": "Border Collie",
  "birth_date": "2022-03-15",
  "age": 4,
  "weight_lbs": 45.0,
  "is_rescue": false,
  "baseline_fas": 2,
  "dunbar_bite_level": 0,
  "known_behaviors": ["barking", "separation anxiety"],
  "notes": "Reacts to doorbell"
}
```

Response `201`:

```json
{
  "pet_id": "3fa85f64-5717-4562-b3fc-2c963f66afa6",
  "user_id": "usr_99XBYZ000000000000000000",
  "name": "Max",
  "species": "Dog",
  "breed": "Border Collie",
  "birth_date": "2022-03-15",
  "age": 4,
  "weight_lbs": 45.0,
  "is_rescue": false,
  "baseline_fas": 2,
  "dunbar_bite_level": 0,
  "known_behaviors": ["barking", "separation anxiety"],
  "notes": "Reacts to doorbell",
  "created_at": "2026-09-27T18:45:00Z",
  "updated_at": "2026-09-27T18:45:00Z"
}
```

`GET /v1/pets` — `{ "pets": [ ... ] }` (`pets` is `[]` when empty).

`GET /v1/pets/{pet_id}` — one pet object. `404` if missing.

`DELETE /v1/pets/{pet_id}` — `204`. No JSON body.

Daily check-ins

`POST /api/v1/check-ins`

Required: `pet_id`. If `check_in_date` is omitted, the server uses today (`YYYY-MM-DD`). Upserts on `(pet_id, check_in_date)`.

```json
{
  "pet_id": "3fa85f64-5717-4562-b3fc-2c963f66afa6",
  "check_in_date": "2026-09-27",
  "fas_score": 2,
  "exercise_minutes": 40,
  "mental_enrichment_minutes": 15,
  "sleep_quality": "Normal",
  "raw_tags": "walk,park",
  "notes": "Slight startle at bikes"
}
```

Response `201` is the same object plus `id` and `created_at`.

Trigger incidents

`POST /api/v1/incidents`

Required: `pet_id`, `trigger_name`. Zero `incident_timestamp` becomes `now`.

```json
{
  "pet_id": "3fa85f64-5717-4562-b3fc-2c963f66afa6",
  "incident_timestamp": "2026-09-27T14:12:00Z",
  "trigger_name": "doorbell",
  "reaction_severity": 4,
  "distance_meters": 3.0,
  "recovery_minutes": 8,
  "deescalation_strategy": "moved to backyard, treat scatter",
  "notes": "Delivery driver"
}
```

Response `201` includes `id` and `created_at`.

Training sessions

`POST /api/v1/training-sessions`

Required: `pet_id`. Zero `session_timestamp` becomes `now`. Tool-specific fields are optional.

```json
{
  "pet_id": "3fa85f64-5717-4562-b3fc-2c963f66afa6",
  "session_timestamp": "2026-09-27T15:00:00Z",
  "tool_type": "departure",
  "title": "Crate departure 30s",
  "target_duration_seconds": 30,
  "actual_duration_seconds": 30,
  "outcome_rating": "calm",
  "sound_trigger_name": null,
  "starting_volume": null,
  "ending_volume": null,
  "click_count": null,
  "treats_count": 4,
  "raw_tags": "crate",
  "notes": ""
}
```

Response `201` (camelCase):

```json
{
  "sessionId": "3fa85f64-5717-4562-b3fc-2c963f66afa6",
  "status": "success",
  "updatedAdaptiveMetrics": {
    "consecutiveCalmDepartures": 4,
    "nextSuggestedDurationSeconds": 45
  }
}
```

Analytics (camelCase)

`GET /api/v1/pets/{pet_id}/metrics/summary` → `404` if pet missing.

```json
{
  "petId": "3fa85f64-5717-4562-b3fc-2c963f66afa6",
  "petName": "Max",
  "metrics": {
    "checkInStreakDays": 12,
    "weeklyAverageFAS": 1.8,
    "weeklyEnrichmentMinutes": 105,
    "weeklyIncidentCount": 1,
    "calmSuccessRatePercentage": 85.7,
    "consecutiveCalmDepartures": 4,
    "suggestedDepartureDurationSeconds": 45,
    "isHighRiskBiteHistory": false,
    "baselineFAS": 2,
    "dunbarBiteLevel": 0
  }
}
```

`GET /api/v1/pets/{pet_id}/analytics/fas-trend?days=30`

`days` defaults to `30`. Response:

```json
{
  "petId": "3fa85f64-5717-4562-b3fc-2c963f66afa6",
  "timeframeDays": 30,
  "summary": {
    "averageFAS": 1.8,
    "trendDirection": "improving",
    "trendMessage": "...",
    "totalCheckIns": 14
  },
  "dataPoints": [
    {
      "date": "2026-09-20",
      "fasScore": 2,
      "exerciseMinutes": 40,
      "mentalEnrichmentMinutes": 15,
      "sleepQuality": "Normal"
    }
  ]
}
```

`GET /api/v1/pets/{pet_id}/analytics/trigger-frequency`

```json
{
  "petId": "3fa85f64-5717-4562-b3fc-2c963f66afa6",
  "totalIncidentsLogged": 9,
  "topTriggers": [
    {
      "triggerName": "doorbell",
      "category": "Auditory",
      "incidentCount": 4,
      "avgReactionSeverity": 3.5,
      "avgRecoveryMinutes": 7.2
    }
  ]
}
```

`GET /api/v1/pets/{pet_id}/clinical-report` → `404` if pet missing.

```json
{
  "generatedAt": "2026-09-27T18:45:00Z",
  "petProfile": { "pet_id": "...", "name": "Max" },
  "longitudinal30DaySummary": {
    "averageFAS": 1.8,
    "trendDirection": "improving",
    "trendMessage": "...",
    "totalCheckIns": 14
  },
  "triggerIncidentOverview": {
    "totalIncidentsLogged": 9,
    "topTriggers": []
  },
  "trainingPerformance": {
    "totalSessions": 6,
    "calmSuccessRate": 85.7
  }
}
```

`petProfile` is the full snake_case pet object.

Conversations

`POST /v1/conversations` — required `pet_id`. `title` optional (may be empty).

```json
{ "pet_id": "3fa85f64-5717-4562-b3fc-2c963f66afa6", "title": "Doorbell barking" }
```

Response `201`:

```json
{
  "conversation_id": "cnv_1758980000000000000",
  "user_id": "usr_99XBYZ000000000000000000",
  "pet_id": "3fa85f64-5717-4562-b3fc-2c963f66afa6",
  "title": "Doorbell barking",
  "summary": "",
  "status": "ACTIVE",
  "created_at": "2026-09-27T18:45:00Z",
  "updated_at": "2026-09-27T18:45:00Z"
}
```

`GET /v1/conversations?pet_id={pet_id}&limit=20`

`pet_id` optional filter. `limit` default `20`. Response: `{ "conversations": [...], "has_more": false }`. `has_more` is true when the page length equals `limit`.

`DELETE /v1/conversations/{conversation_id}` — `204`.

Messages

`GET /v1/conversations/{conversation_id}/messages?limit=50&before_id={message_id}`

Default `limit` is `50`. Response: `{ "messages": [...], "has_more": false }`.

Message object:

```json
{
  "message_id": "msg_1758980000000000000_u",
  "conversation_id": "cnv_1758980000000000000",
  "user_id": "usr_99XBYZ000000000000000000",
  "pet_id": "3fa85f64-5717-4562-b3fc-2c963f66afa6",
  "role": "user",
  "content": "How do I stop doorbell barking?",
  "token_count": 8,
  "sequence_number": 1,
  "created_at": "2026-09-27T18:45:00Z"
}
```

`POST /v1/conversations/{conversation_id}/messages` — persist the user turn, then stream the assistant turn.

Request:

```json
{ "content": "How do I stop doorbell barking?" }
```

Headers: `Content-Type: application/json`. `Accept: text/event-stream` is recommended. `Idempotency-Key` is not enforced yet.

Success is SSE (`200`), not a JSON body. Parse `event:` / `data:` frames. Concatenate `delta` strings for the live assistant message. After `message_stop`, the assistant message is stored; refresh with GET history if needed.

```
event: message_start
data: {"message_id":"msg_..._a","role":"assistant","created_at":"2026-09-27T18:45:01Z"}

event: content_block_delta
data: {"delta":"We "}

event: content_block_delta
data: {"delta":"can work on desensitization "}

event: content_block_delta
data: {"delta":"and positive reinforcement to help address this behavior."}

event: message_stop
data: {"message_id":"msg_..._a","total_tokens":20,"stop_reason":"end_turn"}
```

Current assistant text is a stub stream, not a live LLM. Client protocol is still the contract to implement.

Attachments

`POST /v1/conversations/{conversation_id}/attachments`

```json
{
  "filename": "doorbell_incident.mp4",
  "mime_type": "video/mp4",
  "file_size_bytes": 15420000
}
```

Response `200`:

```json
{
  "attachment_id": "att_1758980000000000000",
  "upload_url": "https://pet-app-media.s3.amazonaws.com/uploads/att_...?expires=1700000000",
  "expires_at": "2026-09-27T19:00:00Z"
}
```

`upload_url` is a placeholder. PUT-to-S3 is not wired to real credentials yet.

Memories

`GET /v1/pets/{pet_id}/memories?status=ACTIVE&type=BEHAVIOR`

Both query params optional. Response: `{ "memories": [ ... ] }`.

```json
{
  "memory_id": "mem_1758980000000000000",
  "user_id": "usr_99XBYZ000000000000000000",
  "pet_id": "3fa85f64-5717-4562-b3fc-2c963f66afa6",
  "type": "BEHAVIOR",
  "value": "Barks at doorbell visitors",
  "status": "ACTIVE",
  "importance": 0.85,
  "confidence": 0.92,
  "source_conversation_id": "cnv_1758980000000000000",
  "source_message_id": "msg_1758980000000000000_u",
  "expires_at": null,
  "created_at": "2026-09-27T18:45:00Z",
  "updated_at": "2026-09-27T18:45:00Z"
}
```

`PUT /v1/memories/{memory_id}` — upsert. Auth supplies `user_id`. Defaults: `status` = `ACTIVE`, `type` = `BEHAVIOR`. Include `pet_id` and `value` on create. `pet_id` must match an existing pet UUID (FK).

```json
{
  "pet_id": "3fa85f64-5717-4562-b3fc-2c963f66afa6",
  "type": "BEHAVIOR",
  "value": "Barks at doorbell only when the chime rings",
  "status": "ACTIVE",
  "importance": 0.9,
  "confidence": 0.8
}
```

Response `200` is the saved memory.

`DELETE /v1/memories/{memory_id}` — archives (`status` = `ARCHIVED`), returns `204`.

iOS / URLSession notes

- Use `JSONEncoder`/`JSONDecoder` with `convertFromSnakeCase` only on snake_case routes. Analytics DTOs are already camelCase; mixing strategies will fail.
- SSE: `URLSession` bytes stream or `EventSource` equivalent; do not `JSONDecoder` the whole response.
- Time fields are RFC3339. Check-in dates are `YYYY-MM-DD` strings, not timestamps.
- Keep `Authorization` on every call so pets and conversations stay on the same `user_id`.





