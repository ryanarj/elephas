-- 000003_upgrade_users_auth.up.sql
-- Adds auth provider metadata, verification flags, and indexes to support external IdPs and high-scale queries

ALTER TABLE users ADD COLUMN IF NOT EXISTS display_name VARCHAR(100) DEFAULT '';
ALTER TABLE users ADD COLUMN IF NOT EXISTS auth_provider VARCHAR(32) NOT NULL DEFAULT 'local';
ALTER TABLE users ADD COLUMN IF NOT EXISTS email_verified BOOLEAN NOT NULL DEFAULT FALSE;
ALTER TABLE users ADD COLUMN IF NOT EXISTS is_active BOOLEAN NOT NULL DEFAULT TRUE;

CREATE INDEX IF NOT EXISTS idx_users_provider ON users(auth_provider, user_id);
CREATE INDEX IF NOT EXISTS idx_users_active ON users(user_id) WHERE is_active = TRUE;
