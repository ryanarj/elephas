-- 000003_upgrade_users_auth.down.sql

DROP INDEX IF EXISTS idx_users_active;
DROP INDEX IF EXISTS idx_users_provider;
ALTER TABLE users DROP COLUMN IF EXISTS is_active;
ALTER TABLE users DROP COLUMN IF EXISTS email_verified;
ALTER TABLE users DROP COLUMN IF EXISTS auth_provider;
ALTER TABLE users DROP COLUMN IF EXISTS display_name;
