-- Migration: 000009_add_scale_indexes_and_optimizations.down.sql

DROP INDEX IF EXISTS idx_memories_embedding_hnsw;
DROP INDEX IF EXISTS idx_pets_id_user;
DROP INDEX IF EXISTS idx_attachments_conversation;
DROP INDEX IF EXISTS idx_training_sessions_pet_timestamp;
DROP INDEX IF EXISTS idx_conversations_user_pet_updated;
DROP INDEX IF EXISTS idx_behavior_triggers_pet;
DROP INDEX IF EXISTS idx_behavior_triggers_pet_name;
