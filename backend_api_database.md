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


3. Complete REST & SSE API Specification
All endpoints require:
Authorization: Bearer <jwt_token>
Pet Profiles API
POST /v1/pets
Creates a pet record.
Request Body:
JSON
{
  "name": "Max",
  "species": "dog",
  "breed": "Border Collie",
  "age": 4,
  "weight_lbs": 45.0,
  "known_behaviors": ["barking", "separation anxiety"]
}


Response (201 Created):
JSON
{
  "pet_id": "pet_01HGBX1234567890ABCDEFGH",
  "user_id": "usr_99XBYZ000000000000000000",
  "name": "Max",
  "species": "dog",
  "breed": "Border Collie",
  "age": 4,
  "weight_lbs": 45.0,
  "known_behaviors": ["barking", "separation anxiety"],
  "created_at": "2026-09-26T14:30:00Z",
  "updated_at": "2026-09-26T14:30:00Z"
}


GET /v1/pets
Lists all pet profiles for the authenticated user.
Response (200 OK):
JSON
{
  "pets": [
    {
      "pet_id": "pet_01HGBX1234567890ABCDEFGH",
      "name": "Max",
      "species": "dog",
      "breed": "Border Collie",
      "age": 4,
      "weight_lbs": 45.0,
      "known_behaviors": ["barking", "separation anxiety"],
      "created_at": "2026-09-26T14:30:00Z"
    }
  ]
}


GET /v1/pets/{pet_id}
Retrieves a specific pet profile.
PATCH /v1/pets/{pet_id}
Updates individual fields of a pet profile.
Request Body:
JSON
{
  "weight_lbs": 46.5,
  "known_behaviors": ["barking", "separation anxiety", "leash pulling"]
}


Response (200 OK): Returns updated Pet Object.
DELETE /v1/pets/{pet_id}
Deletes a pet and cascades deletion to associated conversations and memories.
Response (204 No Content)
Conversations & Messages API
POST /v1/conversations
Starts a chat thread tied to a pet.
Request Body:
JSON
{
  "pet_id": "pet_01HGBX1234567890ABCDEFGH",
  "title": "Doorbell Barking Resolution"
}


Response (201 Created):
JSON
{
  "conversation_id": "cnv_01HGBX999999999999999999",
  "pet_id": "pet_01HGBX1234567890ABCDEFGH",
  "user_id": "usr_99XBYZ000000000000000000",
  "title": "Doorbell Barking Resolution",
  "summary": "",
  "status": "ACTIVE",
  "created_at": "2026-09-26T14:35:00Z"
}


GET /v1/conversations
Retrieves conversations for the authenticated user.
Query Parameters: pet_id=pet_01HGBX1234567890ABCDEFGH&limit=20
Response (200 OK):
JSON
{
  "conversations": [
    {
      "conversation_id": "cnv_01HGBX999999999999999999",
      "pet_id": "pet_01HGBX1234567890ABCDEFGH",
      "title": "Doorbell Barking Resolution",
      "summary": "Working on desensitization tactics for front door visitors.",
      "status": "ACTIVE",
      "updated_at": "2026-09-26T14:36:00Z"
    }
  ],
  "has_more": false
}


POST /v1/conversations/{conversation_id}/messages
Sends a message and streams the AI response via Server-Sent Events (SSE).
Headers:
Content-Type: application/json
Accept: text/event-stream
Idempotency-Key: 8c7b8d4e-1b5f-4a6c-9c3a-2e1f4a5b6c7d
Request Body:
JSON
{
  "content": "My dog keeps barking whenever someone comes to the door. How can I stop it?"
}


SSE Response Stream (200 OK - text/event-stream):
HTTP
HTTP/1.1 200 OK
Content-Type: text/event-stream
Cache-Control: no-cache
Connection: keep-alive

event: message_start
data: {"message_id": "msg_01HGBXA1B2C3D4E5F6G7H8I9", "role": "assistant", "created_at": "2026-09-26T14:35:01Z"}

event: content_block_delta
data: {"delta": "We "}

event: content_block_delta
data: {"delta": "can work on desensitization "}

event: content_block_delta
data: {"delta": "and positive reinforcement."}

event: message_stop
data: {"message_id": "msg_01HGBXA1B2C3D4E5F6G7H8I9", "total_tokens": 142, "stop_reason": "end_turn"}


GET /v1/conversations/{conversation_id}/messages
Fetches message history for pagination.
Query Parameters: limit=50&before_id=msg_01HGBXA1B2C3D4E5F6G7H8I9
Response (200 OK):
JSON
{
  "messages": [
    {
      "message_id": "msg_01HGBXA1B2C3D4E5F6G7H8I0",
      "conversation_id": "cnv_01HGBX999999999999999999",
      "role": "user",
      "content": "My dog keeps barking whenever someone comes to the door. How can I stop it?",
      "sequence_number": 1,
      "created_at": "2026-09-26T14:35:00Z"
    },
    {
      "message_id": "msg_01HGBXA1B2C3D4E5F6G7H8I9",
      "conversation_id": "cnv_01HGBX999999999999999999",
      "role": "assistant",
      "content": "We can work on desensitization and positive reinforcement.",
      "sequence_number": 2,
      "created_at": "2026-09-26T14:35:01Z"
    }
  ],
  "has_more": false
}


DELETE /v1/conversations/{conversation_id}
Soft-deletes or purges a conversation and its messages.
Response (204 No Content)
Long-Term Memory API
GET /v1/pets/{pet_id}/memories
Fetches extracted memories for a pet.
Query Parameters: status=ACTIVE&type=BEHAVIOR
Response (200 OK):
JSON
{
  "memories": [
    {
      "memory_id": "mem_01HGBXZZZZZZZZZZZZZZZZ",
      "pet_id": "pet_01HGBX1234567890ABCDEFGH",
      "type": "BEHAVIOR",
      "value": "Max reacts strongly and barks at front door visitors",
      "status": "ACTIVE",
      "importance": 0.85,
      "confidence": 0.92,
      "source_conversation_id": "cnv_01HGBX999999999999999999",
      "source_message_id": "msg_01HGBXA1B2C3D4E5F6G7H8I0",
      "expires_at": null,
      "created_at": "2026-09-26T10:00:00Z"
    }
  ]
}


PUT /v1/memories/{memory_id}
Manually creates or overrides a memory record.
Request Body:
JSON
{
  "value": "Max barks at door visitors only when the chime rings",
  "status": "ACTIVE",
  "importance": 0.90
}


Response (200 OK): Returns updated Memory Object.
DELETE /v1/memories/{memory_id}
Marks a specific memory as ARCHIVED or deletes it.
Response (204 No Content)
File & Media Attachments API
POST /v1/conversations/{conversation_id}/attachments
Generates a pre-signed URL to upload files (photos, videos, training logs) directly to S3.
Request Body:
JSON
{
  "filename": "doorbell_incident.mp4",
  "mime_type": "video/mp4",
  "file_size_bytes": 15420000
}


Response (200 OK):
JSON
{
  "attachment_id": "att_01HGBX888888888888888888",
  "upload_url": "https://pet-app-media.s3.amazonaws.com/uploads/att_01HGBX888888888888888888?AWSAccessKeyId=AKIAIOSFODNN7EXAMPLE&Expires=1700000000&Signature=vj22898...",
  "expires_at": "2026-09-26T14:50:00Z"
}




