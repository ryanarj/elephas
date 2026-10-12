-- 000005_add_subscription_and_entitlements.down.sql

DROP TABLE IF EXISTS usage_counters CASCADE;
DROP TABLE IF EXISTS appstore_notifications CASCADE;
DROP TABLE IF EXISTS appstore_transactions CASCADE;
DROP TABLE IF EXISTS subscriptions CASCADE;
DROP TABLE IF EXISTS tier_limits CASCADE;
DROP TABLE IF EXISTS tiers CASCADE;

DROP TYPE IF EXISTS notification_status_type;
DROP TYPE IF EXISTS subscription_status_type;
DROP TYPE IF EXISTS subscription_source_type;
DROP TYPE IF EXISTS limit_kind_type;

DROP INDEX IF EXISTS idx_users_app_account_token;
ALTER TABLE users DROP COLUMN IF EXISTS timezone;
ALTER TABLE users DROP COLUMN IF EXISTS app_account_token;
