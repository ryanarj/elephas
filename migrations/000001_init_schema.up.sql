-- Enable required extensions
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS "pgcrypto";
CREATE EXTENSION IF NOT EXISTS "vector";

-- Enums
DO $$ BEGIN
    CREATE TYPE species_type AS ENUM ('Dog', 'Cat');
EXCEPTION
    WHEN duplicate_object THEN null;
END $$;

DO $$ BEGIN
    CREATE TYPE sleep_quality_type AS ENUM ('Poor', 'Normal', 'Great');
EXCEPTION
    WHEN duplicate_object THEN null;
END $$;

DO $$ BEGIN
    CREATE TYPE trigger_category_type AS ENUM ('Auditory', 'Visual', 'Tactile', 'Resource', 'Environmental');
EXCEPTION
    WHEN duplicate_object THEN null;
END $$;

DO $$ BEGIN
    CREATE TYPE training_tool_type AS ENUM ('departure', 'soundDesensitization', 'clicker');
EXCEPTION
    WHEN duplicate_object THEN null;
END $$;

DO $$ BEGIN
    CREATE TYPE session_outcome_type AS ENUM ('calm', 'alert', 'distressed');
EXCEPTION
    WHEN duplicate_object THEN null;
END $$;

DO $$ BEGIN
    CREATE TYPE user_role AS ENUM ('user', 'assistant', 'system');
EXCEPTION
    WHEN duplicate_object THEN null;
END $$;

DO $$ BEGIN
    CREATE TYPE memory_type AS ENUM ('FACT', 'PREFERENCE', 'GOAL', 'BEHAVIOR', 'CONSTRAINT', 'TEMPORARY_CONTEXT');
EXCEPTION
    WHEN duplicate_object THEN null;
END $$;

DO $$ BEGIN
    CREATE TYPE memory_status AS ENUM ('ACTIVE', 'SUPERSEDED', 'ARCHIVED');
EXCEPTION
    WHEN duplicate_object THEN null;
END $$;

DO $$ BEGIN
    CREATE TYPE conversation_status AS ENUM ('ACTIVE', 'ARCHIVED', 'DELETED');
EXCEPTION
    WHEN duplicate_object THEN null;
END $$;

-- 1. Users Table
CREATE TABLE IF NOT EXISTS users (
    user_id VARCHAR(36) PRIMARY KEY,
    email VARCHAR(255) UNIQUE NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. Pet Profiles Table
CREATE TABLE IF NOT EXISTS pet_profiles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id VARCHAR(36) NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    species species_type NOT NULL DEFAULT 'Dog',
    breed VARCHAR(100) NOT NULL,
    birth_date DATE,
    age INT,
    weight_lbs NUMERIC(5, 2) NOT NULL CHECK (weight_lbs > 0),
    is_rescue BOOLEAN NOT NULL DEFAULT TRUE,
    baseline_fas INT NOT NULL CHECK (baseline_fas BETWEEN 0 AND 5) DEFAULT 2,
    dunbar_bite_level INT NOT NULL CHECK (dunbar_bite_level BETWEEN 0 AND 6) DEFAULT 0,
    known_behaviors JSONB DEFAULT '[]'::jsonb,
    notes TEXT DEFAULT '',
    photo_data BYTEA DEFAULT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 3. Behavior Triggers Table
CREATE TABLE IF NOT EXISTS behavior_triggers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pet_id UUID NOT NULL REFERENCES pet_profiles(id) ON DELETE CASCADE,
    name VARCHAR(150) NOT NULL,
    category trigger_category_type NOT NULL,
    severity_score INT NOT NULL CHECK (severity_score BETWEEN 1 AND 5) DEFAULT 3,
    threshold_distance_meters NUMERIC(6, 2) CHECK (threshold_distance_meters >= 0),
    notes TEXT DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 4. Daily Check-Ins Table
CREATE TABLE IF NOT EXISTS daily_check_ins (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pet_id UUID NOT NULL REFERENCES pet_profiles(id) ON DELETE CASCADE,
    check_in_date DATE NOT NULL,
    fas_score INT NOT NULL CHECK (fas_score BETWEEN 0 AND 5),
    exercise_minutes INT NOT NULL CHECK (exercise_minutes >= 0) DEFAULT 30,
    mental_enrichment_minutes INT NOT NULL CHECK (mental_enrichment_minutes >= 0) DEFAULT 15,
    sleep_quality sleep_quality_type NOT NULL DEFAULT 'Normal',
    raw_tags VARCHAR(500) DEFAULT '',
    notes TEXT DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT unique_pet_checkin_per_day UNIQUE (pet_id, check_in_date)
);

-- 5. Trigger Incidents Table
CREATE TABLE IF NOT EXISTS trigger_incidents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pet_id UUID NOT NULL REFERENCES pet_profiles(id) ON DELETE CASCADE,
    incident_timestamp TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    trigger_name VARCHAR(150) NOT NULL,
    reaction_severity INT NOT NULL CHECK (reaction_severity BETWEEN 1 AND 5),
    distance_meters NUMERIC(6, 2) CHECK (distance_meters >= 0),
    recovery_minutes INT NOT NULL CHECK (recovery_minutes >= 0) DEFAULT 5,
    deescalation_strategy VARCHAR(255) DEFAULT 'Scatter feed & U-turn',
    notes TEXT DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 6. Training Sessions Table
CREATE TABLE IF NOT EXISTS training_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pet_id UUID NOT NULL REFERENCES pet_profiles(id) ON DELETE CASCADE,
    session_timestamp TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    tool_type training_tool_type NOT NULL DEFAULT 'departure',
    title VARCHAR(150) NOT NULL,
    target_duration_seconds INT NOT NULL CHECK (target_duration_seconds > 0),
    actual_duration_seconds INT NOT NULL CHECK (actual_duration_seconds >= 0),
    outcome_rating session_outcome_type NOT NULL DEFAULT 'calm',
    sound_trigger_name VARCHAR(150) DEFAULT NULL,
    starting_volume NUMERIC(3, 2) CHECK (starting_volume BETWEEN 0.0 AND 1.0),
    ending_volume NUMERIC(3, 2) CHECK (ending_volume BETWEEN 0.0 AND 1.0),
    click_count INT CHECK (click_count >= 0),
    treats_count INT CHECK (treats_count >= 0),
    raw_tags VARCHAR(500) DEFAULT '',
    notes TEXT DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 7. Pet Medications Table
CREATE TABLE IF NOT EXISTS pet_medications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pet_id UUID NOT NULL REFERENCES pet_profiles(id) ON DELETE CASCADE,
    name VARCHAR(150) NOT NULL,
    dosage VARCHAR(100) NOT NULL,
    frequency VARCHAR(100) NOT NULL,
    notes TEXT DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 8. Conversations Table
CREATE TABLE IF NOT EXISTS conversations (
    conversation_id VARCHAR(36) PRIMARY KEY,
    user_id VARCHAR(36) NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    pet_id UUID NOT NULL REFERENCES pet_profiles(id) ON DELETE CASCADE,
    title VARCHAR(255) NOT NULL,
    summary TEXT DEFAULT '',
    status conversation_status NOT NULL DEFAULT 'ACTIVE',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 9. Messages Table
CREATE TABLE IF NOT EXISTS messages (
    message_id VARCHAR(36) PRIMARY KEY,
    conversation_id VARCHAR(36) NOT NULL REFERENCES conversations(conversation_id) ON DELETE CASCADE,
    user_id VARCHAR(36) NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    pet_id UUID NOT NULL REFERENCES pet_profiles(id) ON DELETE CASCADE,
    role user_role NOT NULL,
    content TEXT NOT NULL,
    token_count INT NOT NULL DEFAULT 0,
    sequence_number INT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_conversation_sequence UNIQUE (conversation_id, sequence_number)
);

-- 10. Long-Term Semantic Memories Table
CREATE TABLE IF NOT EXISTS memories (
    memory_id VARCHAR(36) PRIMARY KEY,
    user_id VARCHAR(36) NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    pet_id UUID NOT NULL REFERENCES pet_profiles(id) ON DELETE CASCADE,
    type memory_type NOT NULL,
    value TEXT NOT NULL,
    status memory_status NOT NULL DEFAULT 'ACTIVE',
    importance REAL NOT NULL CHECK (importance BETWEEN 0.0 AND 1.0),
    confidence REAL NOT NULL CHECK (confidence BETWEEN 0.0 AND 1.0),
    source_conversation_id VARCHAR(36) REFERENCES conversations(conversation_id) ON DELETE SET NULL,
    source_message_id VARCHAR(36) REFERENCES messages(message_id) ON DELETE SET NULL,
    expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    embedding vector(1536)
);

-- 11. Attachments Table
CREATE TABLE IF NOT EXISTS attachments (
    attachment_id VARCHAR(36) PRIMARY KEY,
    conversation_id VARCHAR(36) NOT NULL REFERENCES conversations(conversation_id) ON DELETE CASCADE,
    message_id VARCHAR(36) REFERENCES messages(message_id) ON DELETE SET NULL,
    s3_key VARCHAR(1024) NOT NULL,
    mime_type VARCHAR(100) NOT NULL,
    file_size_bytes BIGINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 12. Idempotency Table
CREATE TABLE IF NOT EXISTS idempotency_keys (
    user_id VARCHAR(36) NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    idempotency_key VARCHAR(128) NOT NULL,
    response_payload JSONB,
    status VARCHAR(20) NOT NULL DEFAULT 'PROCESSING',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, idempotency_key)
);

-- Indexes
CREATE INDEX IF NOT EXISTS idx_daily_check_ins_pet_date ON daily_check_ins (pet_id, check_in_date DESC);
CREATE INDEX IF NOT EXISTS idx_trigger_incidents_pet_time ON trigger_incidents (pet_id, incident_timestamp DESC);
CREATE INDEX IF NOT EXISTS idx_training_sessions_pet_time ON training_sessions (pet_id, tool_type, session_timestamp DESC);
CREATE INDEX IF NOT EXISTS idx_messages_conversation_seq ON messages(conversation_id, sequence_number DESC);
CREATE INDEX IF NOT EXISTS idx_conversations_user_updated ON conversations(user_id, updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_pets_user ON pet_profiles(user_id);
CREATE INDEX IF NOT EXISTS idx_memories_scoped_lookup ON memories(user_id, pet_id, status);
