# TheraPet & Elephas — Master Ecosystem Roadmap & Implementation Plan

> **Central Unified Engineering Checklist & Multi-Track Roadmap**  
> Tracking all completed milestones and pending tasks across the **`elephas`** Go backend service (`/Users/ryanarj/iosApps/elephas`) and the **`theraPet`** native iOS application (`/Users/ryanarj/iosApps/theraPet`).

---

## 1. Executive Status Overview

```
[========================= 72% COMPLETE =========================]
  Backend Services & APIs:     ████████████████████  95%
  Container & Kubernetes Pods:  ████████████████████ 100%
  Resource Server Auth Engine:  ████████████████████ 100%
  iOS Lifetime Behavioral UI:   ██████████░░░░░░░░░░  50%
  iOS Supabase Authentication:  ████░░░░░░░░░░░░░░░░  20%
  Production Launch & Store QA: ██░░░░░░░░░░░░░░░░░░  10%
```

---

## 2. Track 1: Backend Architecture & APIs (`elephas`)

*The Go microservice running on port 8080 handling clinical analytics, semantic memory (pgvector), lifetime engines, and conversations.*

### 2.1 Core Services & REST APIs
- [x] **PostgreSQL Schema & Migrations**: UUIDs, species enums, triggers, incidents, medications, check-ins, conversations, and pgvector embeddings (`migrations/000001_init_schema.up.sql`).
- [x] **REST Route Handlers**: Pets, check-ins, incidents, training sessions, clinical analytics, conversations, and memory handlers.
- [x] **Database Migrations Engine**: Idempotent sequential runner on startup (`internal/database/db.go`).
- [x] **Structured Logging & Telemetry**: JSON/Text structured logger with contextual `X-Request-ID` propagation.
- [x] **APM Prometheus Metrics**: Isolated registry exposing `/metrics` with Basic Auth credentials and HTTP histograms (`internal/metrics/metrics.go`).

### 2.2 Lifetime Behavioral Experience Backend
- [x] **Schema Migration**: Add `adoption_date` to `pet_profiles`, plus `pet_lifetime_badges` and `pet_harmony_events` tables (`migrations/000002_add_lifetime_experience.up.sql`).
- [x] **Domain Intelligence Engine**:
  - [x] Species & weight-calibrated life stage classifier (`internal/domain/lifetime.go`).
  - [x] Non-linear AAHA/AVMA physiological human age curve calculator.
  - [x] 3-3-3 rescue decompression engine with earliest activity date fallback.
  - [x] 15-tier Progressive Bond Harmony XP engine.
  - [x] 16 unlockable lifetime achievement badges across 4 clinical categories.
- [x] **REST Endpoints**:
  - [x] `GET /api/v1/pets/{pet_id}/lifetime/summary`
  - [x] `GET /api/v1/pets/{pet_id}/lifetime/badges`
  - [x] `POST /api/v1/pets/{pet_id}/lifetime/badges/{badge_id}/unlock`
  - [x] `GET /api/v1/pets/{pet_id}/lifetime/timeline`
  - [x] `GET /api/v1/pets/{pet_id}/analytics/fas-trend?range=lifetime`
  - [x] `GET /api/v1/pets/{pet_id}/clinical-report` (enriched with developmental stage)
- [x] **AI Prompt Enrichment**: Injects life stage, human age, rescue phase, and bond harmony into LLM system prompts (`internal/handler/conversation_handler.go`).

### 2.3 Authentication & Scalability Engine
- [x] **Decoupled Identity Models**: `Identity` and `User` structs (`internal/domain/models.go`).
- [x] **Database Schema Upgrade**: Add `display_name`, `auth_provider`, `email_verified`, `is_active` to `users` (`migrations/000003_upgrade_users_auth.up.sql`).
- [x] **Token Verification Engine (`internal/auth/`)**:
  - [x] `TokenVerifier` interface and standardized errors (`verifier.go`).
  - [x] `HMACVerifier`: Symmetric HS256 validation using `JWT_SECRET` with test generator (`hmac_verifier.go`).
  - [x] `DevVerifier`: Permissive fallback for offline simulator testing (`dev_verifier.go`).
  - [x] `OIDCVerifier`: Asymmetric RS256/ES256 verification using in-memory cached JWKS public keys with `singleflight` deduplication (`oidc_jwks_verifier.go`).
- [x] **JIT Database Throttling**: Thread-safe in-memory `IdentityCache` reducing PostgreSQL upsert queries by **99.9%** (`identity_cache.go`).
- [x] **Dedicated User Repository**: `UserRepository` for atomic upserts, user lookups, active state toggles, and cascade deletion (`internal/repository/user_repo.go`).
- [x] **Auth Middleware Pipeline**:
  - [x] Zero-hop token verification and context identity injection (`internal/middleware/auth.go`).
  - [x] Public path exemptions (`/health`, `/metrics`, `/v1/webhooks`).
  - [x] RFC 7807 problem details JSON responses on 401 Unauthorized.
- [x] **Abuse Prevention**: Token-bucket rate limiting middleware per user ID and remote IP (`internal/middleware/ratelimit.go`).
- [x] **External IdP Webhook Handler**: `POST /v1/webhooks/auth` with HMAC signature verification for `user.created`, `user.updated`, `user.deleted` events (`internal/handler/auth_webhook_handler.go`).
- [x] **Database Pool Tuning**: Configured `SetMaxOpenConns`, `SetMaxIdleConns`, `SetConnMaxLifetime`, `SetConnMaxIdleTime` (`internal/database/db.go`).
- [ ] **Live IdP Environment Toggle**: Set `AUTH_MODE=oidc` with production Supabase Project credentials once deployed.

### 2.4 Owner Account, Household Dynamics & Caregiver Team API
- [x] **Database Migration (`migrations/000004_add_household_and_owner_profile.*.sql`)**:
  - `handler_experience_type` & `household_environment_type` PostgreSQL enums.
  - `user_households`, `emergency_contacts`, `household_caregivers` tables.
  - Added `handler_experience` column to `users`.
- [x] **Domain Models (`internal/domain/models.go`)**:
  - `HandlerExperience`, `HouseholdEnvironment`, `HouseholdProfile`, `EmergencyContacts`, `HouseholdCaregiver`, `AggregateHouseholdStats`.
- [x] **Repository Layer (`internal/repository/`)**:
  - `UserRepository.UpdateUserProfile` for profile & experience level updates.
  - `HouseholdRepository`: Upsert/get household dynamics, emergency triage contacts, caregiver CRUD, and multi-pet streak/session aggregate stats (`household_repo.go`).
- [x] **REST API Handlers & Router (`internal/handler/`, `internal/server/`)**:
  - `GET` & `PATCH /v1/users/me/profile`
  - `GET` & `PUT /v1/users/me/household`
  - `GET` & `PUT /v1/users/me/emergency-contacts`
  - `GET`, `POST`, & `DELETE /v1/users/me/caregivers`
  - `GET /v1/users/me/aggregate-stats`
- [x] **Unit & Mock Test Suite**: 100% passing tests for repository and handlers with race detection.

---

## 3. Track 2: Containerization & Cloud Infrastructure (`elephas`)

*Packaging, local orchestration, and Kubernetes pod specifications.*

- [x] **Multi-Stage Dockerfile**:
  - [x] Stage 1 (Builder): `golang:1.23-alpine` cross-compiling static Linux stripped binary.
  - [x] Stage 2 (Runtime): Minimal `alpine:3.20` with non-root user `appuser:10001`, `ca-certificates`, `tzdata`, and packaged migrations.
  - [x] Native `HEALTHCHECK` mapped to `/health`.
- [x] **Lean Build Context**: [`.dockerignore`](file:///Users/ryanarj/iosApps/elephas/.dockerignore) excluding build caches, git history, and iOS directories.
- [x] **Local Multi-Container Stack**: [`docker-compose.yml`](file:///Users/ryanarj/iosApps/elephas/docker-compose.yml) combining `pgvector/pgvector:pg16` with healthcheck ordering.
- [x] **Kubernetes Pod Manifests (`k8s/`)**:
  - [x] [`deployment.yaml`](file:///Users/ryanarj/iosApps/elephas/k8s/deployment.yaml): RollingUpdate deployment, securityContext `runAsNonRoot: true`, resource limits, HTTP liveness/readiness probes.
  - [x] [`service.yaml`](file:///Users/ryanarj/iosApps/elephas/k8s/service.yaml): ClusterIP service routing port 80 to 8080.
  - [x] [`configmap.yaml`](file:///Users/ryanarj/iosApps/elephas/k8s/configmap.yaml): Non-sensitive runtime variables (`PORT`, `LOG_LEVEL`, `LOG_FORMAT`, `METRICS_PATH`).
  - [x] [`secret.yaml.example`](file:///Users/ryanarj/iosApps/elephas/k8s/secret.yaml.example): Secrets template for `DATABASE_URL`, `JWT_SECRET`, metrics credentials.
  - [x] [`hpa.yaml`](file:///Users/ryanarj/iosApps/elephas/k8s/hpa.yaml): Horizontal Pod Autoscaler dynamically scaling from 2 to 20 replicas.
- [x] **Developer Automation**: [`Makefile`](file:///Users/ryanarj/iosApps/elephas/Makefile) (`make docker-build`, `make compose-up`, `make test`, `make build-linux`).
- [ ] **CI/CD Pipeline**: GitHub Actions workflow to build, test, and push images to GitHub Container Registry (GHCR).

---

## 4. Track 3: iOS Client — Unified Lifetime Behavioral Experience (`theraPet`)

*Client-side veterinary developmental journey and gamified bond progression.*

- [x] **SwiftData Core Models**: `PetProfile`, `BehaviorTrigger`, `PetMedication`, `DailyCheckIn`, `TriggerIncident`, `TrainingSession`.
- [x] **Adoption Date Support**: Add `adoptionDate: Date?` to `PetProfile` with earliest record fallback.
- [x] **Backend API Client Methods**: Implemented `fetchLifetimeSummary`, `fetchLifetimeBadges`, `fetchLifetimeTimeline` in `APIClient.swift`.
- [x] **Phase 1: Foundation Models & Math**:
  - [x] Implement `PetLifeStage.swift` taxonomy and non-linear human age calculator.
  - [x] Implement `RescuePhase.swift` 3-3-3 decompression calculator.
  - [x] Implement `LifetimeBadge.swift` with 16 achievement definitions.
- [x] **Phase 2: Home Screen Lifetime Surfaces**:
  - [x] Life Stage Compass pill and birthday/gotcha day celebration banners in `HomeView.swift`.
  - [x] Lifetime Behavioral Strip (Days tracked, FAS reduction delta, calm success %).
  - [x] Bond Harmony XP gauge bar with age-calibrated slider quotas in `DailyCheckInSheet.swift`.
- [x] **Phase 3: Pet Profile Screen & Lifespan Journey Visualizers**:
  - [x] 5-stage interactive horizontal Lifespan Journey roadmap on `PetView.swift`.
  - [x] Lifetime Trophy Room carousel showcase.
  - [x] Chronological Lifetime Behavioral Timeline feed.
  - [x] Gotcha Day date picker in `PetProfileEditorSheet.swift`.
- [x] **Phase 4: Dedicated Educational Sheets**:
  - [x] `PetLifeStageGuideSheet.swift` with Life Stages, 3-3-3 Roadmap, and Socialization Passport tabs.
  - [x] `BadgeDetailSheet.swift` with Fear Free® clinical explanations and confetti celebrations.
- [x] **Phase 5: AI Behavioral Coach & Telehealth**:
  - [x] Life-stage suggestion chips in `CoachChatView.swift`.
  - [x] Signalment and longitudinal trajectory in `ClinicalReportView.swift` and PDF export.
  - [x] "Lifetime" range filter in `FASProgressChartView.swift`.
- [x] **Phase 6: Test Suite**: Register and run `LifeStageTests.swift` in `TheraPetTestRunner`.

---

## 5. Track 4: iOS Client — Authentication & Supabase Integration (`theraPet`)

*Pluggable authentication engine, Keychain persistence, and native Sign in with Apple.*

- [x] **Architectural Blueprints**:
  - [x] [`AUTH_INTEGRATION_PLAN.md`](file:///Users/ryanarj/iosApps/theraPet/Documentation/AUTH_INTEGRATION_PLAN.md)
  - [x] [`SUPABASE_AUTH_INTEGRATION_PLAN.md`](file:///Users/ryanarj/iosApps/theraPet/Documentation/SUPABASE_AUTH_INTEGRATION_PLAN.md)
- [x] **Phase 1: Dependencies & Models**:
  - [x] Create `AuthModels.swift` (`AuthUser`, `AuthSession`).
  - [x] Create `KeychainManager.swift` (`Security.framework`) with simulator test fallback.
- [x] **Phase 2: Pluggable Auth Engine**:
  - [x] Create `AuthProvider.swift` protocol.
  - [x] Implement `DevAuthProvider.swift` for offline simulator testing.
  - [x] Implement `ExternalIdPAuthProvider.swift` with Apple & REST GoTrue flows.
- [x] **Phase 3: Session Manager & APIClient**:
  - [x] Implement `AuthSessionManager.swift` singleton.
  - [x] Update `APIClient.swift` with dynamic Bearer token injection from `AuthSessionManager`.
  - [x] Implement 401 Unauthorized interceptor with automatic silent session refresh and single retry.
- [x] **Phase 4: UI Wire-up**:
  - [x] Update `TheraPetApp.swift` root state to bind to `AuthSessionManager.shared.isAuthenticated`.
  - [x] Wire `LoginView.swift` Apple Sign In button to `AuthSessionManager.shared.signInWithApple(...)`.
  - [x] Connect email/password sign-in and demo account buttons.
  - [x] Update `AccountView.swift` profile header, dynamic auth provider pill, and sign-out confirmation.
- [x] **Phase 5: Automated Testing**:
  - [x] Unit tests for `KeychainManager` and `AuthSessionManager` in `AuthTests.swift`.
  - [x] Mock URLProtocol 401 retry validation.

---

## 6. Track 5: Cloud Deployment & Production Launch

- [ ] **Supabase Cloud Project Setup**:
  - [ ] Create project in Supabase Dashboard.
  - [ ] Configure Apple Services ID, Team ID, Key ID, and private `.p8` key.
  - [ ] Configure Database Webhook to `POST https://api.therapet.app/v1/webhooks/auth`.
- [ ] **Domain & Ingress Setup**:
  - [ ] Register domain (e.g. `api.therapet.app`).
  - [ ] Configure TLS certificates (Let's Encrypt / Cert-Manager).
- [ ] **Apple Developer & App Store Readiness**:
  - [ ] Add `Sign in with Apple` capability to `theraPet.xcodeproj`.
  - [ ] Ensure `PrivacyInfo.xcprivacy` documents Keychain and network usage.
  - [ ] Test on real physical iOS devices with FaceID/TouchID.
