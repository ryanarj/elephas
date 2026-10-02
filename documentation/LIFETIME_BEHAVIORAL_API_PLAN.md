# Elephas — Lifetime Behavioral API & Database Architecture Plan

> **Master Strategic & Technical Backend Specification**  
> Implementing the Backend REST APIs, PostgreSQL schema migrations, intelligence algorithms, and LLM context injection in the `elephas` service (`/Users/ryanarj/iosApps/elephas`) to power the TheraPet Unified Lifetime Experience.

---

## 1. Executive Summary & Architecture

The **`elephas`** Go backend service (running on port 8080) handles pet profile data, check-ins, trigger incidents, desensitization sessions, conversations, semantic memory (pgvector), and clinical analytics.

This document specifies the backend additions required to power all 6 phases of the Unified Lifetime Behavioral Experience:
1. **Schema Migration**: Add `adoption_date` to `pet_profiles`, plus `pet_lifetime_badges` and `pet_harmony_events` tables.
2. **Domain Intelligence**: Life stage classification engine (species & weight matrix), non-linear AAHA human age formula, 3-3-3 rescue decompression engine (with earliest recorded date fallback), 15-tier Harmony progression system, and real-time badge evaluator.
3. **REST Endpoints**:
   - `GET /api/v1/pets/{pet_id}/lifetime/summary`
   - `GET /api/v1/pets/{pet_id}/lifetime/badges`
   - `POST /api/v1/pets/{pet_id}/lifetime/badges/{badge_id}/unlock`
   - `GET /api/v1/pets/{pet_id}/lifetime/timeline`
   - `GET /api/v1/pets/{pet_id}/analytics/fas-trend?range=lifetime`
   - `GET /api/v1/pets/{pet_id}/clinical-report` (enriched with lifetime signalment)
4. **AI Conversation Integration**: Inject developmental life stage, human age, rescue phase, and bond harmony level into LLM system prompts in `conversation_handler.go`.
5. **iOS Client Integration**: Provide matched DTOs and async methods in `APIClient.swift`.

```mermaid
flowchart TD
    subgraph iOSClient["iOS Client (theraPet)"]
        AC["APIClient.swift\n• fetchLifetimeSummary()\n• fetchLifetimeBadges()\n• fetchLifetimeTimeline()\n• fetchFASTrend(range: 'lifetime')"]
    end

    subgraph GoBackend["Go Backend (elephas @ :8080)"]
        Router["server/router.go"]
        LH["handler/lifetime_handler.go"]
        AH["handler/analytics_handler.go"]
        CH["handler/conversation_handler.go"]
        Domain["domain/lifetime.go & domain/metrics.go"]
        Repo["repository/lifetime_repo.go & pet_repo.go"]
    end

    subgraph PostgreSQL["PostgreSQL + pgvector"]
        T1["pet_profiles (+ adoption_date)"]
        T2["pet_lifetime_badges"]
        T3["pet_harmony_events"]
    end

    AC <--> Router
    Router --> LH & AH & CH
    LH & AH & CH --> Domain
    Domain --> Repo
    Repo --> PostgreSQL
```

---

## 2. PostgreSQL Database Migrations

### 2.1 Migration Up (`migrations/000002_add_lifetime_experience.up.sql`)

```sql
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
```

### 2.2 Migration Down (`migrations/000002_add_lifetime_experience.down.sql`)

```sql
DROP TABLE IF EXISTS pet_harmony_events;
DROP TABLE IF EXISTS pet_lifetime_badges;
ALTER TABLE pet_profiles DROP COLUMN IF EXISTS adoption_date;
```

---

## 3. Domain Logic & Calculations (`internal/domain/lifetime.go`)

### 3.1 Life Stage Engine
- Accurately classifies pets into `PUPPY_OR_KITTEN`, `ADOLESCENT`, `ADULT`, `SENIOR`, or `GERIATRIC` using species and weight thresholds.
- Supplies clinical targets: `target_exercise_minutes` and `target_enrichment_minutes`.

### 3.2 Human Age Equivalence (AAHA / AVMA Standard)
- Non-linear physiological curve:
  - Year 1 = 15 human years.
  - Year 2 = +9 human years (24).
  - Subsequent years = +4 (Cats, Small Dogs), +5 (Medium Dogs), +6.5 (Large/Giant Dogs).

### 3.3 3-3-3 Rescue Decompression Engine
- Computes Phase 1 (First 3 Days: Decompression), Phase 2 (First 3 Weeks: Learning Routine), Phase 3 (First 3 Months: Building Trust), Phase 4 (Forever Family).
- **Fallback Rule**: If `adoption_date` is `NULL` and `is_rescue == true`, queries earliest logged activity timestamp (`check_ins`, `incidents`, `training_sessions`, or pet `created_at`).

### 3.4 Bond XP & 15 Progressive Harmony Levels
- Computes XP earned across check-ins (+15 XP), calm training sessions (+25 XP), incidents (+20 XP), and bonus milestones.
- Ranks guardian-pet bond across 15 levels (`Seedling Bond` to `Lifetime Soulmate`).

### 3.5 Real-Time Badge Evaluator
- Evaluates 16 unlockable badges across Life Stage, Rescue, Resilience, and Consistency categories with progress percentages.

---

## 4. REST Endpoints Specification

### 4.1 `GET /api/v1/pets/{pet_id}/lifetime/summary`
**Response (200 OK):**
```json
{
  "life_stage": {
    "code": "ADULT",
    "title": "Adult Maturity",
    "icon_name": "shield.checkered",
    "color": "blue",
    "developmental_focus": "Habit Consolidation & Desensitization Maintenance",
    "target_exercise_minutes": 40,
    "target_enrichment_minutes": 20
  },
  "human_age_equivalent": 28,
  "rescue_journey": {
    "is_rescue": true,
    "adoption_date": "2023-10-02",
    "effective_adoption_date": "2023-10-02T00:00:00Z",
    "phase_number": 4,
    "phase_title": "Forever Family Champion",
    "days_in": 1095,
    "guidance_tips": [
      "Lifelong resilience achieved; celebrate Gotcha Day milestones",
      "Maintain routine stability and ongoing enrichment"
    ]
  },
  "harmony": {
    "total_xp": 1840,
    "level": 8,
    "level_title": "Serenity Keeper",
    "current_level_xp": 340,
    "next_level_xp": 550,
    "progress_percent": 61.8
  },
  "trajectory": {
    "days_tracked": 412,
    "lifetime_average_fas": 1.8,
    "lifetime_fas_delta": -1.4,
    "calm_success_rate": 89.2,
    "total_checkins": 298,
    "total_incidents": 14,
    "total_training_sessions": 84
  },
  "celebrations": {
    "is_birthday_today": false,
    "is_gotcha_day_today": true,
    "birth_date": "2023-04-15",
    "adoption_date": "2023-10-02"
  }
}
```

### 4.2 `GET /api/v1/pets/{pet_id}/lifetime/badges`
**Response (200 OK):**
```json
{
  "badges": [
    {
      "id": "puppyhood_explorer",
      "title": "Puppyhood Explorer",
      "description": "Logged 10 early developmental check-ins during puppyhood",
      "icon": "pawprint.fill",
      "category": "Life Stage",
      "is_unlocked": true,
      "unlocked_at": "2023-06-12T14:30:00Z",
      "progress": 1.0,
      "clinical_significance": "Celebrates positive early habituation during critical socialization."
    }
  ]
}
```

### 4.3 `POST /api/v1/pets/{pet_id}/lifetime/badges/{badge_id}/unlock`
Idempotently records an unlock event from offline iOS client synchronization.

### 4.4 `GET /api/v1/pets/{pet_id}/lifetime/timeline`
Returns chronological milestones, trigger discoveries, and medications matched with the pet's developmental stage at that exact date.

---

## 5. Implementation Roadmap (Phases)

| Phase | Tasks & Deliverables | Primary Files |
| :--- | :--- | :--- |
| **Backend Phase 1: Database Migration & Domain Logic** | • Add `000002_add_lifetime_experience.up.sql`<br>• Implement `domain/lifetime.go` (Life stages, human age, 3-3-3 rescue, harmony XP, badges)<br>• Add unit tests in `domain/lifetime_test.go` | `migrations/000002_add_lifetime_experience.up.sql`<br>`internal/domain/lifetime.go`<br>`internal/domain/lifetime_test.go` |
| **Backend Phase 2: Repositories & SQL Layer** | • Implement `repository/lifetime_repo.go` (Earliest activity anchor, badges, harmony events)<br>• Update `repository/pet_repo.go` to handle `adoption_date` | `internal/repository/lifetime_repo.go`<br>`internal/repository/pet_repo.go` |
| **Backend Phase 3: Handlers, Analytics & Router** | • Implement `handler/lifetime_handler.go`<br>• Update `handler/analytics_handler.go` (range=lifetime, clinical report)<br>• Register endpoints in `server/router.go` | `internal/handler/lifetime_handler.go`<br>`internal/handler/analytics_handler.go`<br>`internal/server/router.go` |
| **Backend Phase 4: AI Conversation Context Injection** | • Enrich `conversation_handler.go` system prompt with life stage, human age, rescue phase, and harmony status | `internal/handler/conversation_handler.go` |
| **Backend Phase 5: iOS Client Integration & Sync** | • Update `APIClient.swift` with DTOs and methods (`fetchLifetimeSummary`, `fetchLifetimeBadges`, `fetchLifetimeTimeline`) | `theraPet/Services/APIClient.swift` |
| **Backend Phase 6: Automated Verification & Integration Testing** | • Run `go test ./...` in `elephas`<br>• Run `xcodebuild` & `TheraPetTestRunner` on iOS | Test suites in both repos |
