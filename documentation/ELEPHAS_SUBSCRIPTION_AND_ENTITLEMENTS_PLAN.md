# Elephas — Subscription Lifecycle, StoreKit 2 & Entitlement Engine Backend Plan

> **Author:** Antigravity Engineering  
> **Target Service:** `elephas` (Go 1.23+ Backend @ `/Users/ryanarj/iosApps/elephas`)  
> **Client Companion:** `theraPet` (iOS StoreKit 2 Client)  
> **Canonical Reference:** `theraPet/Documentation/SUBSCRIPTION_TIERS_PLAN.md` (v3 Canonical Revisions)  
> **Status:** Approved Architecture & Implementation Specification  

---

## 1. Executive Summary & Architectural Scope

This specification defines the production backend architecture for subscriptions, Apple StoreKit 2 receipt and JWS verification, App Store Server Notifications V2 (ASSN V2), atomic quota meters, concurrency-safe capacity enforcement, and compensation lifecycle management in `elephas`.

### 1.1 Core Objectives
1. **Canonical Gating Contract:** Fully implement the v3 tier matrix:
   - **Calm (Tier 1):** Full access to standard clinical report viewing AND clinical PDF export (watermark and export block removed).
   - **Thrive (Tier 2):** Full access to standard clinical tools plus advanced behavioral reports (Specialist intake dossier, Medication efficacy report, Cross-pet behavioral report, CSV export).
   - **Essentials (Free):** 1 check-in per day (authoritatively replacing any legacy weekly references); standard clinical reports and PDF exports locked.
2. **Server-Authoritative Security:** Client claims of tier status are never trusted. All access is resolved server-side from cryptographically verified Apple transactions or valid compensation grants.
3. **StoreKit Environment Separation:** Clear separation across Local StoreKit testing (development mock adapter), Apple Sandbox, and Production (strict Apple Root CA verification, rejection of mock certificates).
4. **Resilient Data Separation:** Strict decoupling between verified purchase lineages (`appstore_transactions`), subscription states (`subscriptions`), webhook notifications (`appstore_notifications`), atomic usage counters (`usage_counters`), and tier feature rules (`tier_limits`).
5. **Zero-Trust Quota & Capacity:** Atomic consumption with timezone-aware reset windows, multi-dimensional quota keys (`user_id`, `feature_key`, `resource_id`, `window_start`), and transactional row-locking for capacity-limited resources (pets, medications, caregivers).

```mermaid
flowchart TD
    subgraph iOSClient["iOS Client (theraPet)"]
        SK2["StoreKit 2 Purchase Flow\n(appAccountToken bound)"]
        APIClient["TheraPet APIClient\n• POST /v1/subscriptions/verify\n• GET /v1/users/me/entitlements\n• API requests with Bearer JWT"]
    end

    subgraph AppleEcosystem["Apple Ecosystem"]
        AppleStore["App Store Commerce Engine"]
        AppleASN["App Store Server Notifications V2\n(ASSN Webhook: signedPayload JWS)"]
        AppleRootCA["Apple Public Key / Root CA"]
    end

    subgraph ElephasBackend["Go Backend (elephas @ :8080)"]
        Router["server/router.go"]
        
        subgraph Middlewares["Middleware Pipeline"]
            AuthMW["middleware/auth.go (UserID)"]
            FeatureMW["middleware/feature_guard.go\n(RequireFeature / RequireQuota)"]
        end

        subgraph Handlers["HTTP Handlers"]
            SubHandler["handler/subscription_handler.go\n• VerifyTransaction\n• GetEntitlements\n• GetHistory"]
            ASNHandler["handler/appstore_webhook_handler.go\n• HandleNotification"]
            ExistingHandlers["handler/analytics_handler.go\nhandler/checkin_handler.go\nhandler/pet_handler.go"]
        end

        subgraph CoreEngine["Subscription & Entitlement Engine"]
            Resolver["service/EntitlementResolver\n• MaxTier resolution\n• Comp vs AppStore reconciliation\n• Fail-closed validation"]
            QuotaSvc["service/QuotaService\n• CheckQuota / ConsumeQuota / FinalizeQuota\n• IANA Timezone window computation"]
            Verifier["service/StoreKitVerifier\n• AppleStoreKitVerifier (x5c Root CA)\n• DevMockStoreKitVerifier (Dev only)"]
            ASNProcessor["service/NotificationProcessor\n• Durable inbox idempotency\n• Lineage state machine"]
        end
    end

    subgraph PostgreSQL["PostgreSQL Storage (elephas DB)"]
        T_Users["users (+ app_account_token, timezone)"]
        T_Tiers["tiers & tier_limits (Catalog)"]
        T_Subs["subscriptions (State Machine)"]
        T_Trans["appstore_transactions (Verified Lineage)"]
        T_ASN["appstore_notifications (Durable Inbox)"]
        T_Usage["usage_counters (Atomic Quotas)"]
    end

    SK2 -->|Signed JWS| APIClient
    APIClient -->|Verify Request| Router
    AppleASN -->|POST /v1/webhooks/appstore| Router
    Router --> AuthMW
    AuthMW --> FeatureMW
    FeatureMW --> Handlers
    SubHandler --> Verifier
    SubHandler --> Resolver
    ASNHandler --> ASNProcessor
    ASNProcessor --> Verifier
    Verifier -.-> AppleRootCA
    Resolver --> T_Subs
    Resolver --> T_Tiers
    QuotaSvc --> T_Usage
    ExistingHandlers --> QuotaSvc
```

---

## 2. Canonical Tier, Product & Entitlement Matrix

### 2.1 Canonical Products & Tiers
| Tier ID | Display Name | Product Identifier | Billing Period | Proposed Pricing |
| :--- | :--- | :--- | :--- | :--- |
| `free` | Essentials | *None (Default)* | Indefinite | Free ($0.00) |
| `tier1` | Calm | `com.therapet.tier1.monthly` | Monthly | $7.99 / month |
| `tier1` | Calm | `com.therapet.tier1.yearly` | Yearly | $49.99 / year |
| `tier2` | Thrive | `com.therapet.tier2.monthly` | Monthly | $14.99 / month |
| `tier2` | Thrive | `com.therapet.tier2.yearly` | Yearly | $99.99 / year |

### 2.2 Canonical Capability & Quota Matrix
All feature access, quotas, capacities, and retentions are defined in the database catalog with explicit types (`limit_kind`).

| Feature / Limit Key | Kind (`limit_kind`) | Essentials (`free`) | Calm (`tier1`) | Thrive (`tier2`) | Notes |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `clinical_report_view` | `feature_access` | ❌ Locked (0) | ✅ **Full access (1)** | ✅ **Full access (1)** | In-app longitudinal FAS report |
| `clinical_pdf_export` | `feature_access` | ❌ Locked (0) | ✅ **Full access (1)** | ✅ **Full access (1)** | Clean PDF export (**No watermark**) |
| `specialist_dossier` | `feature_access` | ❌ Locked (0) | ❌ Locked (0) | ✅ **Full access (1)** | DACVB veterinary specialist intake pack |
| `medication_efficacy_report` | `feature_access` | ❌ Locked (0) | ❌ Locked (0) | ✅ **Full access (1)** | Psychotropic dosage vs FAS correlations |
| `cross_pet_report` | `feature_access` | ❌ Locked (0) | ❌ Locked (0) | ✅ **Full access (1)** | Multi-pet household dynamic comparison |
| `csv_export` | `feature_access` | ❌ Locked (0) | ❌ Locked (0) | ✅ **Full access (1)** | Raw metric export |
| `departure_trainer` | `feature_access` | ❌ Locked (0) | ✅ Full access (1) | ✅ Full access (1) | Separation anxiety exposure engine |
| `audio_soundscape` | `feature_access` | ❌ Locked (0) | ✅ Full access (1) | ✅ Full access (1) | Acoustic desensitization tracks |
| `live_activities` | `product_capability` | ❌ Locked (0) | ✅ Full access (1) | ✅ Full access (1) | iOS lock screen training widget |
| `daily_check_ins` | `usage_quota` | **1 / day** (global) | **1 primary/pet/day** + eve | **Unlimited** (-1) | Free is 1/day (2nd on same day denied) |
| `ai_messages` | `usage_quota` | **3 / day** | **20 / day** | **100 / day** (fair-use) | LLM behavioral copilot messages |
| `max_pets` | `capacity` | **1 pet** | **1 pet** | **10 pets** (unlimited) | Active managed pet profiles |
| `max_triggers` | `capacity` | 5 triggers | 25 triggers | Unlimited (-1) | Reactive stimuli tracking |
| `max_medications` | `capacity` | 2 active | 10 active | Unlimited (-1) | Behavioral pharmacology |
| `max_caregivers` | `capacity` | 1 caregiver | 3 caregivers | 10 caregivers | Multi-handler household dynamics |
| `history_days` | `retention` | 30 days | 365 days | Unlimited (0) | History access window |

---

## 3. Database Schema & Migration Architecture

Three new sequential migrations will be created in `elephas/migrations/`:
- `000005_add_subscription_and_entitlements`
- `000006_seed_tier_catalog`
- `000007_grandfather_founding_members`

### 3.1 Migration 000005: Schema Up (`000005_add_subscription_and_entitlements.up.sql`)

```sql
-- 000005_add_subscription_and_entitlements.up.sql

-- 1. Ensure required extensions
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

-- 2. Alter users table for App Store association and timezone calculations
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

-- 5. Tier Features & Limits Table (Canonical Rules)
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

-- 6. Subscriptions Table (Authoritative State)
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
```

### 3.2 Migration 000006: Seed Tier Catalog (`000006_seed_tier_catalog.up.sql`)
Inserts canonical ranks and limits into `tiers` and `tier_limits`:
- `free` (Rank 0)
- `tier1` (Rank 10)
- `tier2` (Rank 20)
All 16 features from Section 2.2 seeded for every tier to ensure fail-closed completeness tests pass on boot.

### 3.3 Migration 000007: Grandfather Founding Members (`000007_grandfather_founding_members.up.sql`)
Idempotent batch migration granting 3 months of Thrive (`tier2`) to pre-existing active users.
- Business Key: `campaign_id = 'founding_member_3m'`
- Target: All users created before launch cutoff (`created_at <= NOW()`) where `is_active = TRUE` and `user_id NOT LIKE 'usr_test_%'` and `user_id != 'system'`.
- Status: `comp`, `starts_at = NOW()`, `expires_at = NOW() + INTERVAL '90 days'`, `comp_reason = 'grandfather'`.
- Idempotency: `ON CONFLICT DO NOTHING` or `WHERE NOT EXISTS (SELECT 1 FROM subscriptions WHERE user_id = u.user_id AND campaign_id = 'founding_member_3m')`.

---

## 4. Subscription Lifecycle & Entitlement Engine

### 4.1 Subscription State Machine
```
                       ┌─────────────────────────┐
                       │  Initial Purchase / JWS │
                       └────────────┬────────────┘
                                    │
                                    ▼
       ┌───────────────────►  [active]  ◄────────────────────────┐
       │ (DID_RENEW)                │                            │ (DID_RENEW)
       │                            │ (DID_FAIL_TO_RENEW)        │
       │                            ▼                            │
       │               ┌───────────────────────────┐             │
       │               │ Subtype: GRACE_PERIOD?    │             │
       │               ├─────────────┬─────────────┤             │
       │               │   YES       │     NO      │             │
       │               ▼             ▼             │             │
       │     [in_grace_period]  [in_billing_retry] ├─────────────┘
       │       (16 Days Entitled)  (No Entitlement)│
       │               │                           │
       │ (DID_RENEW)   │ (Grace Expired)           │ (Retry Expired)
       └───────────────┼─────────────┬─────────────┘
                       │             │
                       ▼             ▼
                 [cancelled]    [expired]
             (Entitled until       │
               expires_at)         │
                       │           ▼
                       └───► [Drop to Free]

Special Webhooks (Immediate Revocation):
- REFUND / REVOKE ────► [refunded] / [revoked] (Entitlements dropped immediately)
```

### 4.2 Multi-Source Priority & Conflict Resolution
Users may hold overlapping entitlement sources simultaneously (e.g. Grandfather grant + StoreKit purchase, or StoreKit refund with active promo).

**Canonical Resolution Rules:**
1. **Source Independence:** Evaluate all subscription records for `user_id` where `status IN ('active', 'in_trial', 'in_grace_period', 'cancelled')` and `(expires_at IS NULL OR expires_at > NOW())`.
2. **Hierarchy Calculation:** Compute effective tier by rank:
   $$\text{Rank}(\text{Thrive}) = 20 > \text{Rank}(\text{Calm}) = 10 > \text{Rank}(\text{Essentials}) = 0$$
3. **Fallback Resiliency:**
   - If a Thrive comp grant expires, and an active Calm StoreKit subscription exists, automatically resolve to Calm.
   - If an App Store subscription is refunded (`status = 'refunded'`), it is ignored; an active unexpired comp grant remains fully entitled.
4. **Zero-Trust Client Policy:** The client's local StoreKit entitlement claims or headers are never used to authorize backend operations.
5. **Fail-Closed Completeness:** If a requested feature key is missing from `tier_limits`, deny access and log an error (`entitlement_configuration_error`). Never default missing entries to unlimited.

### 4.3 Entitlement Caching & Invalidation
- **Cache Layer:** In-memory LRU cache (`*auth.IdentityCache` or dedicated `EntitlementCache`) with 5-minute TTL.
- **Expiry-Aware:** Cached entries store `EffectiveExpiresAt`. If `time.Now() > EffectiveExpiresAt`, the cache entry is treated as a miss.
- **Event Invalidation:** Immediate synchronous cache purge upon:
  1. `POST /v1/subscriptions/verify` success.
  2. `POST /v1/webhooks/appstore` webhook processing.
  3. Admin compensation grant execution.

---

## 5. Quota & Capacity Enforcement Engine

### 5.1 Three-Phase Quota Lifecycle
To prevent transient downstream failures (such as Anthropic/OpenAI timeouts) from consuming user quotas, `QuotaService` implements:
1. `CheckQuota(ctx, userID, featureKey, resourceID)`: Non-mutating balance check.
2. `ConsumeQuota(ctx, userID, featureKey, resourceID, amount)`: Atomic commit (used for database operations like daily check-ins).
3. `ReserveQuota(ctx, userID, featureKey, resourceID)` & `FinalizeQuota(ctx, reservationID, success)`: Two-phase reservation for streaming LLM calls.

```mermaid
sequenceDiagram
    participant Client as iOS Client
    participant Handler as ConversationHandler
    participant QuotaSvc as QuotaService
    participant DB as PostgreSQL (usage_counters)
    participant LLM as Claude / OpenAI API

    Client->>Handler: POST /v1/conversations/{id}/messages
    Handler->>QuotaSvc: ReserveQuota(userID, "ai_messages")
    QuotaSvc->>DB: INSERT / UPDATE usage_counters (count+1, reserved+1)
    DB-->>QuotaSvc: Success (usage <= limit)
    QuotaSvc-->>Handler: ReservationToken
    Handler->>LLM: Stream LLM Completion
    alt LLM Success
        Handler->>QuotaSvc: FinalizeQuota(ReservationToken, success=true)
        QuotaSvc->>DB: UPDATE usage_counters (reserved-1)
        Handler-->>Client: 200 OK (Streamed response)
    else LLM Network Error / Timeout
        Handler->>QuotaSvc: FinalizeQuota(ReservationToken, success=false)
        QuotaSvc->>DB: UPDATE usage_counters (count-1, reserved-1) [Refund]
        Handler-->>Client: 502 Bad Gateway
    end
```

### 5.2 Timezone-Aware Reset Windows
1. User's IANA timezone is stored in `users.timezone` (e.g. `America/New_York`), defaulting to `UTC`.
2. Window calculations:
   - Calculate user's local date `nowLocal := nowUTC.In(userLocation)`.
   - Start of day: `time.Date(year, month, day, 0, 0, 0, 0, userLocation).UTC()`.
   - End of day / Reset timestamp: `time.Date(year, month, day+1, 0, 0, 0, 0, userLocation).UTC()`.
3. The response always returns `resets_at` as an RFC3339 UTC timestamp.

### 5.3 Atomic Database Consumption
Quota increments execute via atomic UPSERT:
```sql
INSERT INTO usage_counters (user_id, feature_key, resource_id, window_start, window_end, count)
VALUES ($1, $2, $3, $4, $5, 1)
ON CONFLICT (user_id, feature_key, resource_id, window_start)
DO UPDATE SET 
    count = usage_counters.count + 1,
    updated_at = NOW()
RETURNING count;
```
If returned `count > limit_value`, the transaction is rolled back or decremented, and HTTP 402 is returned.

### 5.4 Concurrency-Safe Capacity Enforcement
For capacity-limited entities (`max_pets`, `max_medications`, `max_caregivers`), application checks alone are vulnerable to race conditions.
Capacity enforcement uses explicit row-locking within the entity creation transaction:
```sql
BEGIN;
SELECT COUNT(*) FROM pet_profiles WHERE user_id = $1 FOR UPDATE;
-- If count >= max_pets, ROLLBACK and return HTTP 402 capacity_exceeded
INSERT INTO pet_profiles (...) VALUES (...);
COMMIT;
```

---

## 6. StoreKit 2 Verification & Apple Server Notifications V2

### 6.1 StoreKit Verifier Interface
```go
type VerifiedTransaction struct {
    TransactionID           string
    OriginalTransactionID   string
    ProductID               string
    UserID                  string
    PurchaseDate            time.Time
    ExpiresDate             *time.Time
    AppAccountToken         *uuid.UUID
    Environment             string // "Xcode", "Sandbox", "Production"
    RawJWS                  string
}

type StoreKitVerifier interface {
    VerifyTransaction(ctx context.Context, signedJWS string) (*VerifiedTransaction, error)
    VerifyNotification(ctx context.Context, signedPayload string) (*VerifiedNotification, error)
}
```

### 6.2 Dual Implementation Strategy
1. **`AppleStoreKitVerifier` (Sandbox & Production):**
   - Decodes JWS header and extracts `x5c` certificate chain.
   - Verifies leaf certificate against intermediate certificate, and intermediate against embedded **Apple Root CA - G3**.
   - Validates that leaf cert Common Name contains Apple App Store signing credentials.
   - Validates signature and unmarshals payload:
     - Checks `bundleId == "com.therapet.app"`.
     - Validates `productId` matches approved canonical IDs.
     - Confirms `appAccountToken` matches authenticated user's `app_account_token`.
   - **Environment Guard:** In `APP_ENV=production`, transactions where `environment == "Xcode"` are strictly rejected with HTTP 403.
2. **`DevMockStoreKitVerifier` (Development & CI Only):**
   - Enabled ONLY when `APP_ENV != "production"`.
   - Accepts simulated Xcode `.storekit` transactions for local end-to-end tests without requiring outbound Apple connectivity.
   - Panics or refuses to initialize if instantiated when `APP_ENV == "production"`.

### 6.3 App Store Server Notifications V2 (ASSN V2 Webhook)
Endpoint: `POST /v1/webhooks/appstore`

```mermaid
sequenceDiagram
    participant Apple as Apple Server Notifications
    participant Webhook as AppStoreWebhookHandler
    participant DB_ASN as appstore_notifications (Inbox)
    participant Worker as NotificationProcessor
    participant DB_Sub as subscriptions & cache

    Apple->>Webhook: POST /v1/webhooks/appstore (signedPayload JWS)
    Webhook->>Webhook: Parse notificationUUID & decode JWS
    Webhook->>DB_ASN: INSERT INTO appstore_notifications (status='received') ON CONFLICT DO NOTHING
    alt Duplicate UUID
        Webhook-->>Apple: 200 OK (Already received)
    else New Event
        Webhook-->>Apple: 200 OK (Durably accepted)
        Note over Webhook,Worker: Async or inline durable processing
        Worker->>DB_ASN: UPDATE status='processing'
        Worker->>Worker: Parse notificationType & subtype
        Worker->>DB_Sub: Update subscription status & lineage
        Worker->>DB_ASN: UPDATE status='processed', processed_at=NOW()
    end
```

**Supported Event Types:**
- `SUBSCRIBED` (INITIAL_BUY, RESUBSCRIBE) -> Set status to `active` or `in_trial`.
- `DID_RENEW` -> Advance `expires_at`, set status to `active`.
- `DID_FAIL_TO_RENEW` -> 
  - Subtype `GRACE_PERIOD`: Set status to `in_grace_period`, update `grace_period_expires_at`.
  - Subtype `BILLING_RETRY`: Set status to `in_billing_retry`.
- `DID_CHANGE_RENEWAL_STATUS` -> Auto-renew turned off -> Set status to `cancelled` (access remains until `expires_at`).
- `EXPIRED` -> Set status to `expired`.
- `REFUND` / `REVOKE` -> Set status to `refunded`/`revoked`, immediately terminate entitlement.

---

## 7. HTTP API Specifications & 402 Error Contract

### 7.1 New Endpoints
| Method | Path | Auth | Purpose |
| :--- | :--- | :--- | :--- |
| `GET` | `/v1/users/me/entitlements` | Required | Get current tier, active feature set, quotas, and resets |
| `POST` | `/v1/subscriptions/verify` | Required | Verify client StoreKit 2 JWS transaction and activate tier |
| `GET` | `/v1/subscriptions/history` | Required | Retrieve user's subscription and transaction audit history |
| `POST` | `/v1/webhooks/appstore` | Public / JWS | Apple Server Notifications V2 webhook endpoint |
| `POST` | `/admin/users/{user_id}/comp` | Admin Only | Grant promotional / customer support compensation |

### 7.2 Guarded Existing Endpoints
| Endpoint | Guard Mechanism | Enforcement Rule |
| :--- | :--- | :--- |
| `GET /api/v1/pets/{pet_id}/clinical-report` | `RequireFeature("clinical_report_view")` | Free: 402 Locked; Calm/Thrive: 200 Allowed |
| `POST /api/v1/pets/{pet_id}/clinical-report/pdf` | `RequireFeature("clinical_pdf_export")` | Free: 402 Locked; Calm/Thrive: 200 Allowed (**No watermark**) |
| `POST /api/v1/check-ins` | `RequireQuota("daily_check_ins")` | Free: 1 check-in/day (2nd returns 402); Calm: per-pet; Thrive: unlimited |
| `POST /v1/pets` | `RequireCapacity("max_pets")` | Free/Calm: 1 pet (2nd returns 402); Thrive: 10 pets |
| `POST /v1/conversations/{id}/messages` | `RequireQuota("ai_messages")` | Free: 3/day (4th returns 402); Calm: 20/day; Thrive: 100/day |

### 7.3 Standard HTTP 402 Payment Required Contract
When access is denied due to subscription requirements or quota exhaustion, `elephas` returns HTTP 402 with structured diagnostic metadata:

```json
{
  "error": {
    "code": "quota_exceeded",
    "message": "Daily check-in limit reached for Essentials tier. Upgrade to Calm for unlimited pet logging.",
    "feature": "daily_check_ins",
    "required_tier": "tier1",
    "current_tier": "free",
    "quota": {
      "allowed": 1,
      "used": 1,
      "resets_at": "2026-10-11T04:00:00Z"
    }
  }
}
```

**Standard Error Codes:**
- `feature_locked`: Feature not available in current tier (e.g. Clinical PDF on Free).
- `quota_exceeded`: Numerical allowance spent for the current time window (e.g. 2nd check-in or 4th AI message on Free).
- `capacity_exceeded`: Maximum resource instances reached (e.g. attempting to add a 2nd pet on Free).
- `subscription_required`: Operation requires an active paid subscription.
- `entitlement_unavailable`: Internal error querying entitlements (returns **HTTP 503**, never 402!).

---

## 8. Development & Non-Production Test Accounts

Seeded in `seed.sql` when `APP_ENV != "production"`. Prefix `usr_test_`, domain `@test.therapet.app`.

| User ID | Email | Tier | Status | Seeded Fixtures & Purpose |
| :--- | :--- | :--- | :--- | :--- |
| `usr_test_free` | `free@test.therapet.app` | `free` | `active` | 1 pet, 0 check-ins today (Baseline Essentials) |
| `usr_test_free_maxed` | `free.maxed@test.therapet.app` | `free` | `active` | 1 pet, 1 check-in today, 3 AI messages logged (Verifies 402 triggers) |
| `usr_test_tier1` | `calm@test.therapet.app` | `tier1` | `active` | Monthly Calm sub. Verifies clinical report & PDF export allowed |
| `usr_test_tier1_trial` | `calm.trial@test.therapet.app` | `tier1` | `in_trial` | 7-day trial active (Day 3). Verifies trial UI & entitlements |
| `usr_test_tier2` | `thrive@test.therapet.app` | `tier2` | `active` | Yearly Thrive sub. 3 pets. Verifies specialist dossier & CSV export |
| `usr_test_tier2_grace` | `thrive.grace@test.therapet.app` | `tier2` | `in_grace_period` | Apple billing retry with active grace period (Verifies grace banner) |
| `usr_test_expired` | `expired@test.therapet.app` | `free` | `expired` | Expired Thrive sub. 3 pets retained, extras read-only (Downgrade safety) |
| `usr_test_grandfather` | `founder@test.therapet.app` | `tier2` | `comp` | Founding member comp grant (Expires in 90 days) |

---

## 9. Automated Testing & Verification Suite

### 9.1 Unit Tests (`go test ./internal/...`)
- `service/resolver_test.go`:
  - Priority resolution (Thrive > Calm > Free).
  - Unexpired comp fallback to active paid subscription.
  - Revocation of paid subscription preserves comp grant.
  - Missing catalog configuration fails closed.
- `service/quota_test.go`:
  - Daily window computation across IANA timezones (`America/New_York`, `UTC`, `Asia/Tokyo`).
  - Midnight crossing and Daylight Saving Time (DST) shift verification.
  - Multi-dimensional quota keys (`pet_id` isolation).
- `service/verifier_test.go`:
  - Mock verifier rejection when `APP_ENV=production`.
  - Apple JWS certificate chain validation and signature parsing.

### 9.2 Database & Concurrency Integration Tests
- `repository/quota_repo_test.go`:
  - 50 concurrent goroutines calling `ConsumeQuota` for a limit of 1: exactly 1 succeeds, 49 fail.
- `repository/pet_capacity_test.go`:
  - Concurrent `CreatePet` calls under Free tier: transactional lock prevents exceeding 1 pet.
- `migrations/grandfather_test.go`:
  - Running migration 000007 twice generates identical row counts with zero duplicate grants.

### 9.3 HTTP Handler Tests
- `handler/subscription_handler_test.go`:
  - `POST /v1/subscriptions/verify`: Verifies JWS, updates DB, returns updated snapshot.
  - `GET /v1/users/me/entitlements`: Returns correct schema and RFC3339 `resets_at`.
- `handler/analytics_handler_test.go`:
  - `GET /api/v1/pets/{pet_id}/clinical-report`: Returns 402 for Free, 200 for Calm and Thrive.
- `handler/appstore_webhook_handler_test.go`:
  - Ingests signed notification, verifies idempotency against duplicate UUIDs, executes status update.

---

## 10. Phased Implementation Roadmap

```mermaid
timeline
    title Implementation Execution Phases
    Phase P0 : Contract Freeze & OpenAPI Spec : Canonical matrix validation : Product ID alignment
    Phase P1 : Migrations & Schema : 000005 Schema : 000006 Catalog Seed : 000007 Grandfather
    Phase P2 : Domain & Repositories : Subscription models : Quota counters : Notification inbox
    Phase P3 : Core Services : Entitlement resolver : Quota service : StoreKit verifier
    Phase P4 : Handlers & Middleware : Entitlements endpoint : Verify endpoint : ASSN webhook : Gating middleware
    Phase P5 : Test Suite & Seed Fixtures : Concurrency tests : Seed accounts : CI verification
```

### Phase P0: Contract Freeze & OpenAPI Specification
- Update `elephas/openapi.yaml` with:
  - `/v1/users/me/entitlements`
  - `/v1/subscriptions/verify`
  - `/v1/subscriptions/history`
  - `/v1/webhooks/appstore`
  - Standard HTTP 402 error schemas.

### Phase P1: PostgreSQL Migrations
- Write and verify `000005_add_subscription_and_entitlements.up.sql` / `.down.sql`.
- Write and verify `000006_seed_tier_catalog.up.sql` / `.down.sql`.
- Write and verify `000007_grandfather_founding_members.up.sql` / `.down.sql`.
- Run migrations up/down against PostgreSQL test database.

### Phase P2: Domain Models & Repositories
- Create `internal/domain/subscription.go` (models for Tier, TierLimit, Subscription, Transaction, Notification, UsageCounter, EntitlementSnapshot, QuotaError).
- Create repositories in `internal/repository/`:
  - `subscription_repo.go`
  - `tier_catalog_repo.go`
  - `usage_counter_repo.go`
  - `notification_repo.go`

### Phase P3: Core Engine Services
- Implement `internal/service/subscription/`:
  - `resolver.go` (Entitlement resolution logic & startup completeness validator).
  - `quota.go` (Timezone windowing, atomic `ConsumeQuota`, `ReserveQuota`, `FinalizeQuota`).
  - `verifier.go` (Interface, `AppleStoreKitVerifier`, `DevMockStoreKitVerifier`).
  - `notification_processor.go` (Idempotent inbox worker).

### Phase P4: Middleware Guards & HTTP Handlers
- Implement `internal/middleware/entitlement_guard.go`:
  - `RequireFeature(featureKey string)`
  - `RequireQuota(featureKey string)`
  - `RequireCapacity(resourceKind string)`
- Implement HTTP handlers in `internal/handler/`:
  - `subscription_handler.go` (`GetEntitlements`, `VerifyTransaction`, `GetHistory`).
  - `appstore_webhook_handler.go` (`HandleNotification`).
- Wire routes and middleware in `internal/server/router.go`.
- Apply feature and quota guards to `analytics_handler.go`, `checkin_handler.go`, and `pet_handler.go`.

### Phase P5: Test Accounts, Integration Tests & Verification
- Update `elephas/migrations/seed.sql` with the 8 test accounts and representative fixtures.
- Implement comprehensive automated test suite across unit, repo, and handler packages.
- Execute full test suite (`go test -v ./...`) and verify all tests pass.
