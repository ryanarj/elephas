-- 1. Add adoption_date (Gotcha Day) to pet_profiles
ALTER TABLE pet_profiles ADD COLUMN IF NOT EXISTS adoption_date DATE DEFAULT NULL;

-- 2. Create Lifetime Badges Table
CREATE TABLE IF NOT EXISTS pet_lifetime_badges (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pet_id UUID NOT NULL REFERENCES pet_profiles(id) ON DELETE CASCADE,
    badge_id VARCHAR(64) NOT NULL,
    category VARCHAR(32) NOT NULL,
    unlocked_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    metadata JSONB DEFAULT '{}'::jsonb,
    CONSTRAINT uq_pet_badge UNIQUE (pet_id, badge_id)
);

CREATE INDEX IF NOT EXISTS idx_pet_badges_pet_id ON pet_lifetime_badges(pet_id);

-- 3. Create Harmony Events Table (Audit log for Bond XP)
CREATE TABLE IF NOT EXISTS pet_harmony_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pet_id UUID NOT NULL REFERENCES pet_profiles(id) ON DELETE CASCADE,
    event_type VARCHAR(64) NOT NULL,
    xp_awarded INT NOT NULL CHECK (xp_awarded > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_harmony_events_pet_id ON pet_harmony_events(pet_id);
