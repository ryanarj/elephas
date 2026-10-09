-- 000004_add_household_and_owner_profile.up.sql
-- Household Dynamics, Caregiver Teams, Emergency Veterinary Contacts, and Handler Signalment

-- Handler Experience & Household Environment Enums
DO $$ BEGIN
    CREATE TYPE handler_experience_type AS ENUM (
        'first_time', 
        'intermediate', 
        'rescue_experienced', 
        'professional'
    );
EXCEPTION WHEN duplicate_object THEN null; END $$;

DO $$ BEGIN
    CREATE TYPE household_environment_type AS ENUM (
        'quiet_suburban', 
        'busy_urban_apartment', 
        'home_with_kids', 
        'multi_pet_home', 
        'rural_farm'
    );
EXCEPTION WHEN duplicate_object THEN null; END $$;

-- Alter users table with handler experience level
ALTER TABLE users ADD COLUMN IF NOT EXISTS handler_experience handler_experience_type DEFAULT 'intermediate';

-- Household Profile Table
CREATE TABLE IF NOT EXISTS user_households (
    user_id VARCHAR(64) PRIMARY KEY REFERENCES users(user_id) ON DELETE CASCADE,
    environment household_environment_type NOT NULL DEFAULT 'quiet_suburban',
    has_children BOOLEAN NOT NULL DEFAULT FALSE,
    yard_access BOOLEAN NOT NULL DEFAULT FALSE,
    noise_level_rating INT NOT NULL DEFAULT 2 CHECK (noise_level_rating BETWEEN 1 AND 5),
    handling_rules TEXT DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Emergency Contacts Table (Veterinary & Poison Control Quick-Triage)
CREATE TABLE IF NOT EXISTS emergency_contacts (
    user_id VARCHAR(64) PRIMARY KEY REFERENCES users(user_id) ON DELETE CASCADE,
    primary_clinic_name VARCHAR(120) DEFAULT '',
    primary_clinic_phone VARCHAR(32) DEFAULT '',
    primary_clinic_address VARCHAR(255) DEFAULT '',
    emergency_hospital_name VARCHAR(120) DEFAULT '',
    emergency_hospital_phone VARCHAR(32) DEFAULT '',
    emergency_hospital_address VARCHAR(255) DEFAULT '',
    assigned_specialist_name VARCHAR(120) DEFAULT '',
    assigned_specialist_phone VARCHAR(32) DEFAULT '',
    poison_control_phone VARCHAR(32) DEFAULT '888-426-4435',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Household Caregivers Table (Partners, Walkers, Sitters)
CREATE TABLE IF NOT EXISTS household_caregivers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id VARCHAR(64) NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    role VARCHAR(50) NOT NULL,
    phone VARCHAR(32) DEFAULT '',
    email VARCHAR(120) DEFAULT '',
    can_log_incidents BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_caregivers_user ON household_caregivers(user_id);
