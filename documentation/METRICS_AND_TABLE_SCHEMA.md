# TheraPet — Behavioral Metrics, Database Schemas & API Specification

This document provides a comprehensive overview of all behavioral metrics, statistical indicators, database table schemas, and API contracts powering the **TheraPet** iOS platform.

---

## 1. Inventory of Metrics & Statistics

TheraPet tracks both **primary atomic metrics** (logged directly by pet parents) and **derived longitudinal statistics** (computed dynamically across time windows).

### 1.1 Atomic Entity Metrics

| Metric Symbol | Display Name | Data Type | Range / Options | Context / Description |
| :--- | :--- | :--- | :--- | :--- |
| `baselineFAS` | Baseline FAS Score | `Integer` | `0` – `5` | Fear Free® baseline anxiety rating (`0`: Calm, `1`: Mild Hesitation, `2`: Moderate Anxiety, `3`: High Stress, `4`: Severe Panic, `5`: Critical Distress). |
| `dunbarBiteLevel` | Dunbar Bite Scale Level | `Integer` | `0` – `6` | Dunbar Bite Scale for risk classification (`0`: None, `1`: Snap/Growl, `2`: Scrape, `3`: Shallow puncture, `4`: Deep puncture, `5`: Multiple bites, `6`: Fatal). |
| `weightLbs` | Pet Weight (lbs) | `Double` | `> 0.0` | Body weight in pounds. |
| `isRescue` | Rescue Status | `Boolean` | `true` / `false` | Indicates whether the pet has shelter/rescue background. |
| `fasScore` | Daily FAS Rating | `Integer` | `0` – `5` | Daily logged Fear, Anxiety, and Stress level. |
| `exerciseMinutes` | Physical Exercise | `Integer` | `≥ 0` mins | Daily duration of physical walking/activity. |
| `mentalEnrichmentMinutes` | Mental Enrichment | `Integer` | `≥ 0` mins | Daily duration of puzzle toys, licking mats, scent work, or training. |
| `sleepQuality` | Sleep Quality | `Enum/String` | `Poor`, `Normal`, `Great` | Subjective evaluation of pet's sleep patterns. |
| `severityScore` | Trigger Severity Score | `Integer` | `1` – `5` | Intensity rating for a defined behavior trigger (`1`: Mild, `5`: Explosive). |
| `thresholdDistanceMeters` | Reactivity Threshold | `Double?` | `> 0.0` meters | Distance in meters at which pet begins exhibiting vigilance/arousal. |
| `reactionSeverity` | Incident Severity | `Integer` | `1` – `5` | Real-time severity score of an accidental reactive episode (`1`: Alert, `2`: Growled, `3`: Lunged, `4`: Snapped, `5`: Bite). |
| `recoveryMinutes` | Incident Recovery Latency | `Integer` | `≥ 0` mins | Time required for pet to return to baseline (<2 min: Rapid, 2–10 min: Normal, 10–30 min: Elevated, >30 min: Cortisol Spike). |
| `targetDurationSeconds` | Training Target Duration | `Integer` | `> 0` seconds | Planned duration for a desensitization step or departure session. |
| `actualDurationSeconds` | Training Actual Duration | `Integer` | `> 0` seconds | Actual elapsed duration completed during training. |
| `outcomeRating` | Session Outcome Rating | `Enum/String` | `calm`, `alert`, `distressed` | Subthreshold rating (`calm`: Green/Success, `alert`: Yellow/Arousal, `distressed`: Red/Triggered). |
| `startingVolume` | Audio Start Volume | `Double?` | `0.0` – `1.0` | Initial decibel multiplier for acoustic desensitization. |
| `endingVolume` | Audio End Volume | `Double?` | `0.0` – `1.0` | Final decibel multiplier reached during sound playback. |
| `clickCount` | Marker Clicker Count | `Integer?` | `≥ 0` | Total precision marker clicks registered in session. |
| `treatsCount` | Treat Reinforcements | `Integer?` | `≥ 0` | Total high-value treats awarded in training. |

---

### 1.2 Derived & Calculated Longitudinal Statistics

| Statistic Name | Formula / Computation Logic | Output Format | Purpose / Clinical Significance |
| :--- | :--- | :--- | :--- |
| **Check-In Streak** (`streakCount`) | Consecutive days with at least 1 `DailyCheckIn` record up to today/yesterday. | `Integer` (days) | Gamification & parent compliance tracking. |
| **7-Day Avg FAS** (`calculateWeeklyAvgFAS`) | $\frac{\sum_{i=1}^{n} \text{fasScore}_i}{n}$ for check-ins where $\text{date} \ge \text{Today} - 7\text{d}$. | `Double` (1 decimal) | Short-term emotional stability metric. |
| **30-Day Avg FAS** (`averageFAS`) | $\frac{\sum_{i=1}^{n} \text{fasScore}_i}{n}$ for check-ins where $\text{date} \ge \text{Today} - 30\text{d}$. | `Double` (1 decimal) | Longitudinal desensitization progress baseline. |
| **FAS Trend Direction** (`trendDirection`) | Compares mean of first half ($\bar{x}_1$) vs second half ($\bar{x}_2$) of check-ins in selected time range: <br>• $\bar{x}_2 < \bar{x}_1 - 0.3 \Rightarrow \downarrow \text{Improving}$ <br>• $\bar{x}_2 > \bar{x}_1 + 0.3 \Rightarrow \uparrow \text{Elevated}$ <br>• Otherwise $\Rightarrow \rightarrow \text{Stable}$ | `String` | Determines if neuro-behavioral therapy is effective. |
| **Weekly Enrichment** (`weeklyEnrichmentMinutes`) | $\sum \text{mentalEnrichmentMinutes}$ where $\text{date} \ge \text{Today} - 7\text{d}$. | `Integer` (minutes) | Monitors cognitive stimulation quota. |
| **Weekly Incidents** (`weeklyIncidentCount`) | Count of `TriggerIncident` records where $\text{date} \ge \text{Today} - 7\text{d}$. | `Integer` | Tracks frequency of subthreshold failures. |
| **Consecutive Calm Departures** (`consecutiveCalmDepartures`) | Count of consecutive departure training sessions rated `"calm"` ordered descending by date. | `Integer` | Julie Naismith subthreshold progression criteria. |
| **Adaptive Target Duration** (`suggestedDepartureDurationSeconds`) | • If latest session = `"distressed"` $\Rightarrow \max(15, \text{round}_5(0.7 \times \text{actualDuration}))$ <br>• If `consecutiveCalm` $\ge 3 \Rightarrow \text{round}_5(\text{target} + \max(15, 0.15 \times \text{target}))$ <br>• Else $\Rightarrow \text{target}$ | `Integer` (seconds) | Algorithmic protection against separation anxiety regression. |
| **Calm Success Rate** (`calmSuccessPercentage`) | $\left(\frac{\text{count}(\text{outcome} == \text{"calm"})}{\text{total training sessions}}\right) \times 100$ | `Double` (%) | Evaluates overall training effectiveness. |
| **High Risk Bite Indicator** (`isHighRiskBiteHistory`) | `dunbarBiteLevel >= 3` | `Boolean` | Safety alert for veterinary / clinical intake. |

---

## 2. Database Table Schemas

Below is the standard relational database schema (SQL DDL compatible with PostgreSQL / SQLite) as well as SwiftData metadata definitions.

```sql
-- Enums
CREATE TYPE species_type AS ENUM ('Dog', 'Cat');
CREATE TYPE sleep_quality_type AS ENUM ('Poor', 'Normal', 'Great');
CREATE TYPE trigger_category_type AS ENUM ('Auditory', 'Visual', 'Tactile', 'Resource', 'Environmental');
CREATE TYPE training_tool_type AS ENUM ('departure', 'soundDesensitization', 'clicker');
CREATE TYPE session_outcome_type AS ENUM ('calm', 'alert', 'distressed');

-- 1. Pet Profiles Table
CREATE TABLE pet_profiles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(100) NOT NULL,
    species species_type NOT NULL DEFAULT 'Dog',
    breed VARCHAR(100) NOT NULL,
    birth_date DATE NOT NULL,
    weight_lbs NUMERIC(5, 2) NOT NULL CHECK (weight_lbs > 0),
    is_rescue BOOLEAN NOT NULL DEFAULT TRUE,
    baseline_fas INT NOT NULL CHECK (baseline_fas BETWEEN 0 AND 5) DEFAULT 2,
    dunbar_bite_level INT NOT NULL CHECK (dunbar_bite_level BETWEEN 0 AND 6) DEFAULT 0,
    notes TEXT DEFAULT '',
    photo_data BYTEA DEFAULT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 2. Behavior Triggers Table
CREATE TABLE behavior_triggers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pet_id UUID NOT NULL REFERENCES pet_profiles(id) ON DELETE CASCADE,
    name VARCHAR(150) NOT NULL,
    category trigger_category_type NOT NULL,
    severity_score INT NOT NULL CHECK (severity_score BETWEEN 1 AND 5) DEFAULT 3,
    threshold_distance_meters NUMERIC(6, 2) CHECK (threshold_distance_meters >= 0),
    notes TEXT DEFAULT '',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 3. Daily Check-Ins Table
CREATE TABLE daily_check_ins (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pet_id UUID NOT NULL REFERENCES pet_profiles(id) ON DELETE CASCADE,
    check_in_date DATE NOT NULL,
    fas_score INT NOT NULL CHECK (fas_score BETWEEN 0 AND 5),
    exercise_minutes INT NOT NULL CHECK (exercise_minutes >= 0) DEFAULT 30,
    mental_enrichment_minutes INT NOT NULL CHECK (mental_enrichment_minutes >= 0) DEFAULT 15,
    sleep_quality sleep_quality_type NOT NULL DEFAULT 'Normal',
    raw_tags VARCHAR(500) DEFAULT '',
    notes TEXT DEFAULT '',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT unique_pet_checkin_per_day UNIQUE (pet_id, check_in_date)
);

-- 4. Trigger Incidents Table
CREATE TABLE trigger_incidents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pet_id UUID NOT NULL REFERENCES pet_profiles(id) ON DELETE CASCADE,
    incident_timestamp TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    trigger_name VARCHAR(150) NOT NULL,
    reaction_severity INT NOT NULL CHECK (reaction_severity BETWEEN 1 AND 5),
    distance_meters NUMERIC(6, 2) CHECK (distance_meters >= 0),
    recovery_minutes INT NOT NULL CHECK (recovery_minutes >= 0) DEFAULT 5,
    deescalation_strategy VARCHAR(255) DEFAULT 'Scatter feed & U-turn',
    notes TEXT DEFAULT '',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 5. Training Sessions Table
CREATE TABLE training_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pet_id UUID NOT NULL REFERENCES pet_profiles(id) ON DELETE CASCADE,
    session_timestamp TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    tool_type training_tool_type NOT NULL DEFAULT 'departure',
    title VARCHAR(150) NOT NULL,
    target_duration_seconds INT NOT NULL CHECK (target_duration_seconds > 0),
    actual_duration_seconds INT NOT NULL CHECK (actual_duration_seconds >= 0),
    outcome_rating session_outcome_type NOT NULL DEFAULT 'calm',
    sound_trigger_name VARCHAR(150) DEFAULT NULL,
    starting_volume NUMERIC(3, 2) CHECK (starting_volume BETWEEN 0.0 AND 1.0),
    ending_volume NUMERIC(3, 2) CHECK (ending_volume BETWEEN 0.0 AND 1.0),
    click_count INT CHECK (click_count >= 0),
    treats_count INT CHECK (treats_count >= 0),
    raw_tags VARCHAR(500) DEFAULT '',
    notes TEXT DEFAULT '',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- 6. Pet Medications Table
CREATE TABLE pet_medications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    pet_id UUID NOT NULL REFERENCES pet_profiles(id) ON DELETE CASCADE,
    name VARCHAR(150) NOT NULL,
    dosage VARCHAR(100) NOT NULL,
    frequency VARCHAR(100) NOT NULL,
    notes TEXT DEFAULT '',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- Indexes for Analytics & Fast Time-Series Queries
CREATE INDEX idx_daily_check_ins_pet_date ON daily_check_ins (pet_id, check_in_date DESC);
CREATE INDEX idx_trigger_incidents_pet_time ON trigger_incidents (pet_id, incident_timestamp DESC);
CREATE INDEX idx_training_sessions_pet_time ON training_sessions (pet_id, tool_type, session_timestamp DESC);
```

---

## 3. API Specification to Supply Metrics & Stats

Below is the RESTful API contract (OpenAPI 3.0 compatible) designed to sync and supply metrics to mobile apps, web dashboards, or veterinary telehealth portals.

### 3.1 Endpoint Summary

| Method | Endpoint Path | Description |
| :--- | :--- | :--- |
| `GET` | `/api/v1/pets/{petId}/metrics/summary` | Fetches aggregate stat cards (Streak, Weekly FAS Avg, Weekly Enrichment, Incident Count, Adaptive Target). |
| `GET` | `/api/v1/pets/{petId}/analytics/fas-trend` | Retrieves daily FAS scores and calculated trend line (`7d` or `30d`). |
| `GET` | `/api/v1/pets/{petId}/analytics/trigger-frequency` | Returns top incident frequency grouped by trigger name. |
| `POST` | `/api/v1/check-ins` | Logs or updates a daily check-in entry. |
| `POST` | `/api/v1/incidents` | Records a reactive incident. |
| `POST` | `/api/v1/training-sessions` | Logs a desensitization or departure training session. |
| `GET` | `/api/v1/pets/{petId}/clinical-report` | Generates or fetches structured JSON / PDF clinical export. |

---

### 3.2 Endpoint Detail Specifications

#### 1. GET `/api/v1/pets/{petId}/metrics/summary`

**Query Parameters:**
- `timeframe` (optional): `7d` | `30d` (default: `7d`)

**Response Payload (`200 OK`):**
```json
{
  "petId": "3fa85f64-5717-4562-b3fc-2c963f66afa6",
  "petName": "Luna",
  "metrics": {
    "checkInStreakDays": 12,
    "weeklyAverageFAS": 1.8,
    "weeklyEnrichmentMinutes": 105,
    "weeklyIncidentCount": 1,
    "calmSuccessRatePercentage": 85.7,
    "consecutiveCalmDepartures": 4,
    "suggestedDepartureDurationSeconds": 45,
    "isHighRiskBiteHistory": false,
    "baselineFAS": 2,
    "dunbarBiteLevel": 0
  }
}
```

---

#### 2. GET `/api/v1/pets/{petId}/analytics/fas-trend`

**Query Parameters:**
- `days` (optional): `7` | `30` (default: `30`)

**Response Payload (`200 OK`):**
```json
{
  "petId": "3fa85f64-5717-4562-b3fc-2c963f66afa6",
  "timeframeDays": 30,
  "summary": {
    "averageFAS": 2.1,
    "trendDirection": "improving",
    "trendMessage": "↓ Desensitization improving",
    "totalCheckIns": 28
  },
  "dataPoints": [
    {
      "date": "2026-09-01",
      "fasScore": 3,
      "exerciseMinutes": 30,
      "mentalEnrichmentMinutes": 15,
      "sleepQuality": "Normal"
    },
    {
      "date": "2026-09-02",
      "fasScore": 2,
      "exerciseMinutes": 45,
      "mentalEnrichmentMinutes": 20,
      "sleepQuality": "Great"
    }
  ]
}
```

---

#### 3. GET `/api/v1/pets/{petId}/analytics/trigger-frequency`

**Response Payload (`200 OK`):**
```json
{
  "petId": "3fa85f64-5717-4562-b3fc-2c963f66afa6",
  "totalIncidentsLogged": 14,
  "topTriggers": [
    {
      "triggerName": "Doorbell / Knocking",
      "category": "Auditory",
      "incidentCount": 6,
      "avgReactionSeverity": 3.2,
      "avgRecoveryMinutes": 8.5
    },
    {
      "triggerName": "Bicycle Passing",
      "category": "Visual",
      "incidentCount": 4,
      "avgReactionSeverity": 2.5,
      "avgRecoveryMinutes": 3.0
    }
  ]
}
```

---

#### 4. POST `/api/v1/training-sessions`

**Request Payload:**
```json
{
  "petId": "3fa85f64-5717-4562-b3fc-2c963f66afa6",
  "toolType": "departure",
  "title": "Departure Training - 30s Door Stay",
  "targetDurationSeconds": 30,
  "actualDurationSeconds": 30,
  "outcomeRating": "calm",
  "tags": ["morning", "key_jingle"],
  "notes": "Remained relaxed on mat during 30s exit."
}
```

**Response Payload (`201 Created`):**
```json
{
  "sessionId": "e2c36a41-8621-4f10-91a3-ef02867e9145",
  "status": "success",
  "updatedAdaptiveMetrics": {
    "consecutiveCalmDepartures": 3,
    "nextSuggestedDurationSeconds": 35
  }
}
```

---

## 4. GraphQL Alternative Schema

For applications requiring flexible metric queries, the following GraphQL schema provides complete access to metrics, statistics, and subthreshold calculations:

```graphql
enum Species {
  DOG
  CAT
}

enum SleepQuality {
  POOR
  NORMAL
  GREAT
}

enum SessionOutcome {
  CALM
  ALERT
  DISTRESSED
}

type MetricSummary {
  checkInStreakDays: Int!
  weeklyAverageFAS: Float
  weeklyEnrichmentMinutes: Int!
  weeklyIncidentCount: Int!
  calmSuccessRatePercentage: Float!
  consecutiveCalmDepartures: Int!
  suggestedDepartureDurationSeconds: Int!
  isHighRiskBiteHistory: Boolean!
}

type FASTrend {
  averageFAS: Float!
  trendDirection: String!
  dataPoints: [DailyCheckInPoint!]!
}

type DailyCheckInPoint {
  date: String!
  fasScore: Int!
  exerciseMinutes: Int!
  mentalEnrichmentMinutes: Int!
  sleepQuality: SleepQuality!
}

type PetProfile {
  id: ID!
  name: String!
  species: Species!
  breed: String!
  baselineFAS: Int!
  dunbarBiteLevel: Int!
  metricsSummary: MetricSummary!
  fasTrend(days: Int = 30): FASTrend!
}

type Query {
  pet(id: ID!): PetProfile
}
```
