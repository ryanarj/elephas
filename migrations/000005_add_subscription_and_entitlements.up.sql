-- 000005_add_subscription_and_entitlements.up.sql
-- Adds tables and enums for StoreKit 2 transactions, subscription state machine,
-- App Store server notifications inbox, atomic usage quotas, and user app_account_tokens.

-- 1. Ensure extensions
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

-- 2. User App Account Token & Timezone
ALTER TABLE users ADD COLUMN IF NOT EXISTS app_account_token UUID NOT NULL DEFAULT gen_random_uuid();
ALTER TABLE users ADD COLUMN IF NOT EXISTS timezone VARCHAR(64) NOT NULL DEFAULT 'UTC';
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_app_account_token ON users(app_account_token);

-- 3. Entitlement & Subscription Enums
DO $$ BEGIN
    CREATE TYPE limit_kind_type AS ENUM (
        'feature_access',
        'usage_quota',
        'capacity',
        'retention',
        'product_capability'
    );
EXCEPTION WHEN duplicate_object THEN null; END $$;

DO $$ BEGIN
    CREATE TYPE subscription_source_type AS ENUM (
        'appstore',
        'comp',
        'test_account'
    );
EXCEPTION WHEN duplicate_object THEN null; END $$;

DO $$ BEGIN
    CREATE TYPE subscription_status_type AS ENUM (
        'active',
        'in_trial',
        'cancelled',
        'in_billing_retry',
        'in_grace_period',
        'expired',
        'refunded',
        'revoked'
    );
EXCEPTION WHEN duplicate_object THEN null; END $$;

DO $$ BEGIN
    CREATE TYPE notification_status_type AS ENUM (
        'received',
        'processing',
        'processed',
        'failed'
    );
EXCEPTION WHEN duplicate_object THEN null; END $$;

-- 4. Tiers Catalog Table
CREATE TABLE IF NOT EXISTS tiers (
    tier_id VARCHAR(32) PRIMARY KEY,
    name VARCHAR(64) NOT NULL,
    rank INT NOT NULL UNIQUE,
    description TEXT DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 5. Tier Limits & Feature Catalog Table
CREATE TABLE IF NOT EXISTS tier_limits (
    tier_id VARCHAR(32) NOT NULL REFERENCES tiers(tier_id) ON DELETE CASCADE,
    feature_key VARCHAR(64) NOT NULL,
    limit_kind limit_kind_type NOT NULL,
    limit_value INT NOT NULL, -- 0/1 for bools, N for quota/capacity, -1 for unlimited
    window_type VARCHAR(16) NOT NULL DEFAULT 'none', -- 'daily', 'weekly', 'monthly', 'none'
    description TEXT DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (tier_id, feature_key)
);
CREATE INDEX IF NOT EXISTS idx_tier_limits_kind ON tier_limits(feature_key, limit_kind);

-- 6. Subscriptions Table (Authoritative State Machine)
CREATE TABLE IF NOT EXISTS subscriptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id VARCHAR(36) NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    source subscription_source_type NOT NULL,
    tier VARCHAR(32) NOT NULL REFERENCES tiers(tier_id),
    product_id VARCHAR(128) DEFAULT NULL,
    original_transaction_id VARCHAR(128) DEFAULT NULL,
    status subscription_status_type NOT NULL,
    starts_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ DEFAULT NULL,
    grace_period_expires_at TIMESTAMPTZ DEFAULT NULL,
    cancelled_at TIMESTAMPTZ DEFAULT NULL,
    comp_reason VARCHAR(64) DEFAULT NULL,
    campaign_id VARCHAR(64) DEFAULT NULL,
    environment VARCHAR(32) NOT NULL DEFAULT 'production', -- 'local', 'sandbox', 'production'
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_subs_user_status ON subscriptions(user_id, status);
CREATE INDEX IF NOT EXISTS idx_subs_orig_tx ON subscriptions(original_transaction_id);
CREATE INDEX IF NOT EXISTS idx_subs_expiry ON subscriptions(expires_at) WHERE status IN ('active', 'in_trial', 'cancelled', 'in_grace_period');

-- 7. App Store Verified Transactions Ledger (Auditable Lineage)
CREATE TABLE IF NOT EXISTS appstore_transactions (
    transaction_id VARCHAR(128) PRIMARY KEY,
    original_transaction_id VARCHAR(128) NOT NULL,
    user_id VARCHAR(36) NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    product_id VARCHAR(128) NOT NULL,
    purchase_date TIMESTAMPTZ NOT NULL,
    expires_date TIMESTAMPTZ DEFAULT NULL,
    app_account_token UUID DEFAULT NULL,
    environment VARCHAR(32) NOT NULL DEFAULT 'production',
    raw_jws TEXT NOT NULL,
    verified_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_appstore_tx_orig ON appstore_transactions(original_transaction_id);
CREATE INDEX IF NOT EXISTS idx_appstore_tx_user ON appstore_transactions(user_id);

-- 8. App Store Server Notifications Inbox (Durable Webhook Queue)
CREATE TABLE IF NOT EXISTS appstore_notifications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    notification_uuid VARCHAR(128) UNIQUE NOT NULL,
    notification_type VARCHAR(64) NOT NULL,
    subtype VARCHAR(64) DEFAULT NULL,
    status notification_status_type NOT NULL DEFAULT 'received',
    retry_count INT NOT NULL DEFAULT 0,
    error_message TEXT DEFAULT NULL,
    payload JSONB NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    processed_at TIMESTAMPTZ DEFAULT NULL
);
CREATE INDEX IF NOT EXISTS idx_asn_status ON appstore_notifications(status, received_at);

-- 9. Usage Counters Table (Atomic Quota Tracking)
CREATE TABLE IF NOT EXISTS usage_counters (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id VARCHAR(36) NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    feature_key VARCHAR(64) NOT NULL,
    resource_id VARCHAR(64) NOT NULL DEFAULT '', -- pet_id for per-pet quotas, empty for user-wide
    window_start TIMESTAMPTZ NOT NULL,
    window_end TIMESTAMPTZ NOT NULL,
    count INT NOT NULL DEFAULT 0,
    reserved INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_usage_counter UNIQUE (user_id, feature_key, resource_id, window_start)
);
CREATE INDEX IF NOT EXISTS idx_usage_user_window ON usage_counters(user_id, feature_key, window_start, window_end);
