# Elephas — Owner Account, Household Dynamics & Care Team API Plan

> **Backend Architecture & API Specification for TheraPet Owner Hub**  
> Implementing the PostgreSQL migrations, domain models, repositories, REST endpoints, and router integration in the `elephas` Go service (`/Users/ryanarj/iosApps/elephas`) to power the TheraPet Owner Account and Household Management System.

---

## 1. Executive Summary & Purpose

In companion animal behavioral rehabilitation, the pet's environment, caregiver team, handling consistency, and emergency preparedness are critical to treatment success. The `elephas` service currently stores pet profiles, daily check-ins, reactive incidents, training sessions, and LLM conversations, but lacks structured endpoints for:
1. **Owner Profile & Handler Signalment**: Handler experience level (*First-time*, *Experienced*, *Foster/Rescue Adopter*, *Behavior Professional*).
2. **Household Dynamics**: Living environment (*Urban Apartment*, *Suburban Yard*, *Kids Present*), noise rating, and shared handling rules.
3. **Emergency Veterinary Quick-Triage**: Primary vet clinic, 24/7 emergency hospital (name, phone, address), assigned behaviorist (DACVB/IAABC), and poison control hotline.
4. **Caregiver Team**: Co-owners, partners, dog walkers, and pet sitters authorized to log incidents and check-ins.
5. **Household Aggregate Consistency**: Streak tracking and training totals across all pets in the household.

```mermaid
flowchart TD
    subgraph iOSClient["iOS Client (theraPet)"]
        AC["APIClient.swift\n• fetchOwnerProfile()\n• updateHouseholdProfile()\n• fetchEmergencyContacts()\n• manageCaregivers()\n• fetchAggregateStats()"]
    end

    subgraph GoBackend["Go Backend (elephas @ :8080)"]
        Router["server/router.go"]
        OH["handler/owner_handler.go"]
        AuthMiddleware["middleware/auth.go (JWT / UserID)"]
        Domain["domain/models.go (Household & Caregivers)"]
        Repo["repository/household_repo.go & user_repo.go"]
    end

    subgraph PostgreSQL["PostgreSQL (elephas DB)"]
        T1["users (+ handler_experience)"]
        T2["user_households"]
        T3["emergency_contacts"]
        T4["household_caregivers"]
    end

    AC <--> Router
    Router --> AuthMiddleware
    AuthMiddleware --> OH
    OH --> Domain
    Domain --> Repo
    Repo --> PostgreSQL
```

---

## 2. PostgreSQL Database Migrations

### 2.1 Migration Up (`migrations/000004_add_household_and_owner_profile.up.sql`)

```sql
-- 000004_add_household_and_owner_profile.up.sql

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

-- Emergency Contacts Table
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
    id UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    user_id VARCHAR(64) NOT NULL REFERENCES users(user_id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    role VARCHAR(50) NOT NULL,
    phone VARCHAR(32) DEFAULT '',
    email VARCHAR(120) DEFAULT '',
    can_log_incidents BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_caregivers_user ON household_caregivers(user_id);
```

### 2.2 Migration Down (`migrations/000004_add_household_and_owner_profile.down.sql`)

```sql
DROP TABLE IF EXISTS household_caregivers;
DROP TABLE IF EXISTS emergency_contacts;
DROP TABLE IF EXISTS user_households;
ALTER TABLE users DROP COLUMN IF EXISTS handler_experience;
DROP TYPE IF EXISTS household_environment_type;
DROP TYPE IF EXISTS handler_experience_type;
```

---

## 3. Go Domain Models (`internal/domain/models.go`)

```go
type HandlerExperience string

const (
    HandlerFirstTime          HandlerExperience = "first_time"
    HandlerIntermediate       HandlerExperience = "intermediate"
    HandlerRescueExperienced  HandlerExperience = "rescue_experienced"
    HandlerProfessional       HandlerExperience = "professional"
)

type HouseholdEnvironment string

const (
    EnvQuietSuburban       HouseholdEnvironment = "quiet_suburban"
    EnvBusyUrbanApartment  HouseholdEnvironment = "busy_urban_apartment"
    EnvHomeWithKids        HouseholdEnvironment = "home_with_kids"
    EnvMultiPetHome        HouseholdEnvironment = "multi_pet_home"
    EnvRuralFarm           HouseholdEnvironment = "rural_farm"
)

type HouseholdProfile struct {
    UserID           string               `json:"user_id"`
    Environment      HouseholdEnvironment `json:"environment"`
    HasChildren      bool                 `json:"has_children"`
    YardAccess       bool                 `json:"yard_access"`
    NoiseLevelRating int                  `json:"noise_level_rating"`
    HandlingRules    string               `json:"handling_rules"`
    CreatedAt        time.Time            `json:"created_at"`
    UpdatedAt        time.Time            `json:"updated_at"`
}

type EmergencyContacts struct {
    UserID                   string    `json:"user_id"`
    PrimaryClinicName        string    `json:"primary_clinic_name"`
    PrimaryClinicPhone       string    `json:"primary_clinic_phone"`
    PrimaryClinicAddress     string    `json:"primary_clinic_address"`
    EmergencyHospitalName    string    `json:"emergency_hospital_name"`
    EmergencyHospitalPhone   string    `json:"emergency_hospital_phone"`
    EmergencyHospitalAddress string    `json:"emergency_hospital_address"`
    AssignedSpecialistName   string    `json:"assigned_specialist_name"`
    AssignedSpecialistPhone  string    `json:"assigned_specialist_phone"`
    PoisonControlPhone       string    `json:"poison_control_phone"`
    CreatedAt                time.Time `json:"created_at"`
    UpdatedAt                time.Time `json:"updated_at"`
}

type HouseholdCaregiver struct {
    ID               string    `json:"id"`
    UserID           string    `json:"user_id"`
    Name             string    `json:"name"`
    Role             string    `json:"role"`
    Phone            string    `json:"phone,omitempty"`
    Email            string    `json:"email,omitempty"`
    CanLogIncidents  bool      `json:"can_log_incidents"`
    CreatedAt        time.Time `json:"created_at"`
}

type AggregateHouseholdStats struct {
    UserID                  string `json:"user_id"`
    TotalPetsEnrolled       int    `json:"total_pets_enrolled"`
    CurrentCheckInStreakDays int    `json:"current_checkin_streak_days"`
    TotalTrainingSessions   int    `json:"total_training_sessions"`
    TotalBadgesUnlocked     int    `json:"total_badges_unlocked"`
}
```

---

## 4. REST Endpoints & Route Definitions

All routes require user authentication via Bearer token (or Dev Mode in test/sandbox).

| Method | Path | Description | Success Response |
| :--- | :--- | :--- | :--- |
| `GET` | `/v1/users/me/profile` | Full profile with handler experience & identity | `200 OK` (User & Handler profile) |
| `PATCH` | `/v1/users/me/profile` | Update display name or handler experience | `200 OK` |
| `GET` | `/v1/users/me/household` | Get household dynamics | `200 OK` (HouseholdProfile) |
| `PUT` | `/v1/users/me/household` | Upsert household dynamics | `200 OK` (HouseholdProfile) |
| `GET` | `/v1/users/me/emergency-contacts` | Get emergency clinic info | `200 OK` (EmergencyContacts) |
| `PUT` | `/v1/users/me/emergency-contacts` | Upsert emergency clinic info | `200 OK` (EmergencyContacts) |
| `GET` | `/v1/users/me/caregivers` | List caregivers | `200 OK` (`[]HouseholdCaregiver`) |
| `POST` | `/v1/users/me/caregivers` | Add caregiver | `201 Created` (`HouseholdCaregiver`) |
| `DELETE` | `/v1/users/me/caregivers/{caregiver_id}` | Remove caregiver | `204 No Content` |
| `GET` | `/v1/users/me/aggregate-stats` | Multi-pet streak & session counts | `200 OK` (AggregateHouseholdStats) |

---

## 5. Implementation & Verification Plan

### Phase 1: Migrations & Models
1. Add `migrations/000004_add_household_and_owner_profile.up.sql` and `down.sql`.
2. Update `internal/domain/models.go` with domain structs and enums.

### Phase 2: Repository & Handlers
1. Create `internal/repository/household_repo.go` and unit tests in `household_repo_test.go`.
2. Create `internal/handler/owner_handler.go` with complete REST handlers and tests in `owner_handler_test.go`.
3. Register routes in `internal/server/router.go`.

### Phase 3: Testing & Verification
Execute Go test suite:
```bash
cd /Users/ryanarj/iosApps/elephas
go test -v ./internal/domain ./internal/repository ./internal/handler ./internal/server
```
