-- Migration: 000009_add_scale_indexes_and_optimizations.up.sql
-- Optimizations for 10,000 active users scale: high-frequency composite queries and pgvector HNSW indexing.

-- 1. Behavior triggers lookup indexes (optimizes incident report analytics joins)
CREATE INDEX IF NOT EXISTS idx_behavior_triggers_pet_name ON behavior_triggers (pet_id, name);
CREATE INDEX IF NOT EXISTS idx_behavior_triggers_pet ON behavior_triggers (pet_id);

-- 2. Scoped conversation lookup by user and pet
CREATE INDEX IF NOT EXISTS idx_conversations_user_pet_updated ON conversations (user_id, pet_id, updated_at DESC);

-- 3. Training sessions chronological index without tool_type filter requirement
CREATE INDEX IF NOT EXISTS idx_training_sessions_pet_timestamp ON training_sessions (pet_id, session_timestamp DESC);

-- 4. Conversation attachments foreign key lookup index
CREATE INDEX IF NOT EXISTS idx_attachments_conversation ON attachments (conversation_id);

-- 5. Pet ownership validation composite index
CREATE INDEX IF NOT EXISTS idx_pets_id_user ON pet_profiles (id, user_id);

-- 6. pgvector HNSW Cosine Distance Index for Semantic Memory Retrieval (O(log N) ANN search)
CREATE INDEX IF NOT EXISTS idx_memories_embedding_hnsw ON memories USING hnsw (embedding vector_cosine_ops);
