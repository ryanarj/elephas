# TheraPet — Unified Lifetime Behavioral & Emotional Journey Architecture

> **Master Strategic & Phased Implementation Plan**  
> Fusing Clinical Veterinary Behavioral Medicine (*AAHA / AAFP / Fear Free® Standards*) with Gamified Bond Progression (*The 3-3-3 Rescue Journey, Lifetime Harmony XP, and Trophy Showcase*).

---

## Executive Summary

TheraPet currently captures acute, short-term behavioral events: daily check-ins, recent trigger incidents, and isolated desensitization sessions. However, veterinary behavioral medicine establishes that companion animal behavior is inherently dynamic, developmental, and lifelong:
- A **10-week-old puppy** in a primary fear imprint period has fundamentally different neurological drivers and risk factors than a **14-month-old adolescent** navigating gonadal hormones and synaptic pruning.
- A **freshly adopted rescue** navigating the **3-3-3 decompression rule** requires low-stress sanctuary management rather than intensive desensitization.
- A **12-year-old senior** exhibiting sudden irritability or house-soiling requires orthopedic and cognitive dysfunction (DISHA) screening rather than obedience training.

This unified plan synthesizes **`LIFETIME_BEHAVIORAL_EXPERIENCE_PLAN.md`** (the clinical, veterinary taxonomy and longitudinal analytics plan) and **`PET_AGE_AND_LIFETIME_EXPERIENCE_PLAN.md`** (the gamified, rescue-aware, and emotionally resonant companion plan) into a single, cohesive, production-ready blueprint.

With **zero database-breaking schema changes** (adding only an optional, backward-compatible `adoptionDate: Date? = nil` to `PetProfile`), TheraPet evolves into a complete **Lifelong Behavioral & Emotional Companion**.

---

## Key Strategic Design Decisions

1. **Adoption Date Fallback**:
   - For rescue pets (`isRescue == true`) where the guardian has not explicitly set an `adoptionDate`, the system automatically defaults the 3-3-3 calculation anchor to the pet's earliest recorded activity date (earliest check-in, incident, or profile creation). This ensures every rescue pet immediately benefits from the 3-3-3 decompression roadmap with zero configuration required.
2. **Check-In Target Slider Defaults & Visual Badges**:
   - When opening `DailyCheckInSheet`, the physical exercise and mental enrichment sliders automatically initialize to the pet's age-calibrated recommended target values (e.g. 20m exercise / 15m enrichment for puppies; 50m / 30m for adolescents). Visual target indicators ("Target Met! 🎯") celebrate meeting or exceeding quotas without penalizing lower days.
3. **Phased Implementation Execution**:
   - The implementation is divided into **6 distinct, self-contained phases**, moving from foundational domain models and algorithms up through home-screen gamification, profile visualizers, educational sheets, AI context injection, and clinical reporting.

---

## System Architecture Diagram

```mermaid
flowchart TD
    subgraph DataCore["Persistent Data Core (SwiftData — Zero Breaking Changes)"]
        BD["birthDate: Date"]
        AD["adoptionDate: Date? (Gotcha Day, defaults to earliest record if nil)"]
        SP["species: String ('Dog' / 'Cat')"]
        WT["weightLbs: Double"]
        RS["isRescue: Bool"]
        CI["checkIns: [DailyCheckIn]"]
        IN["incidents: [TriggerIncident]"]
        TS["trainingSessions: [TrainingSession]"]
        MD["medications: [PetMedication]"]
    end

    subgraph IntelligenceEngine["Unified Lifetime & Behavioral Intelligence Engine"]
        LS["Developmental Life Stage Engine\n(Species & Weight-Calibrated Boundaries)"]
        HA["Veterinary Human Age Calculator\n(AAHA / AVMA Non-linear Curve)"]
        RR["The 3-3-3 Rescue Journey Engine\n(Decompress ➔ Learn Routine ➔ Build Trust ➔ Forever)"]
        SW["Critical Socialization & Fear Period Tracker\n(Puppy/Kitten 3-14w & Adolescent 2nd Fear Period)"]
        HM["Gamified Harmony Engine\n(Bond XP & 15 Progressive Tiers)"]
        BG["Lifetime Trophy & Badge Evaluator\n(16+ Multi-tier Badges across 4 Categories)"]
        LT["Longitudinal Behavioral Trajectory Engine\n(Lifetime FAS Delta, Calm %, Recovery Latency)"]
    end

    subgraph ExperienceSurfaces["UI / UX Experience Surfaces"]
        HV["HomeView\n• Life Stage Compass & Gotcha/Birthday Banners\n• Lifetime Behavioral Strip (Days, FAS Drop, % Calm)\n• Harmony XP Gauge & Age-Calibrated Quotas"]
        PV["PetView\n• Interactive Lifespan Roadmap (5-Stage Rail)\n• Lifetime Trophy Room Carousel & Badge Grid\n• Chronological Lifetime Behavioral Timeline"]
        SG["PetLifeStageGuideSheet\n• Veterinary Stage Guide & Normalcy Benchmarks\n• 3-3-3 Rescue Roadmap & Socialization Passport"]
        BDM["BadgeDetailSheet\n• Celebratory Modal with Confetti & Share Card\n• Behavioral Science Explanation & Criteria"]
        CC["CoachChatView & LLMService\n• Life-Stage & Rescue-Enriched Context Injection\n• Dynamic Life Stage Suggestion Chips"]
        CR["ClinicalReportView & PDF\n• Signalment with Life Stage, Human Age & Rescue Phase\n• Multi-year Longitudinal FAS & Trigger Trajectory"]
        FC["FASProgressChartView\n• New 'Lifetime' Range Filter"]
    end

    DataCore --> IntelligenceEngine
    IntelligenceEngine --> ExperienceSurfaces
```

---

## 1. Veterinary Life Stage Taxonomy & Clinical Calibration

Aging trajectories vary significantly across species and canine weight classifications. TheraPet adopts the developmental guidelines of the **American Animal Hospital Association (AAHA)**, the **American Association of Feline Practitioners (AAFP)**, and **Fear Free® Pets**.

### 1.1 Species & Weight Matrix

```mermaid
flowchart LR
    A["Puppyhood / Kittenhood\n(0 – 6 months)"] --> B["Adolescence / Junior\n(6 – 14/24 months)"]
    B --> C["Prime Adulthood\n(1.2/2 – 6/10 years)"]
    C --> D["Mature Senior\n(6/11 – 9/14 years)"]
    D --> E["Geriatric / Golden\n(9/15+ years)"]
```

| Life Stage | Domestic Cat | Small Dog (< 25 lbs) | Medium Dog (25–50 lbs) | Large/Giant Dog (> 50 lbs) |
| :--- | :--- | :--- | :--- | :--- |
| **Puppyhood / Kittenhood** | 0 – 6 months | 0 – 6 months | 0 – 6 months | 0 – 6 months |
| **Adolescence / Junior** | 6 – 24 months | 6 – 14 months | 6 – 18 months | 6 – 24 months |
| **Prime Adulthood** | 2 – 10 years | 1.2 – 8 years | 1.5 – 7 years | 2 – 6 years |
| **Mature Senior** | 11 – 14 years | 8 – 11 years | 7 – 10 years | 6 – 9 years |
| **Geriatric / Golden** | 15+ years | 12+ years | 11+ years | 9+ years |

### 1.2 Human Age Equivalence Formula (AAHA / AVMA Standard)
Rather than the outdated "multiply by 7" myth, TheraPet calculates accurate physiological age equivalence:
- **Cats**: Year 1 = 15 human years; Year 2 = +9 years (24); each subsequent year = +4 years.
- **Small Dogs (< 25 lbs)**: Year 1 = 15; Year 2 = +9 (24); each subsequent year = +4 years.
- **Medium Dogs (25–50 lbs)**: Year 1 = 15; Year 2 = +9 (24); each subsequent year = +5 years.
- **Large Dogs (> 50 lbs)**: Year 1 = 15; Year 2 = +9 (24); each subsequent year = +6 to 7 years.

---

## 2. Clinical Benchmarks, Normalcy & Daily Quotas

Each developmental stage presents distinct neurological milestones, behavioral normalcy markers, critical red flags, and daily quotas for physical exercise and mental enrichment:

### 2.1 Puppyhood & Kittenhood (0–6 Months)
- **Neurology**: Rapid neurogenesis, open socialization window (3–14 weeks dogs, 2–9 weeks cats), primary fear imprint period (8–11 weeks).
- **Clinical Focus**: Gentle environmental habituation, positive associations with novel stimuli, bite inhibition, body handling conditioning without flooding.
- **Normal Behaviors**: Teething mouthiness, rapid attention shifts, brief startle responses, separation vocalization upon sudden isolation.
- **Red Flags**: Unprovoked resource guarding with snarling, severe freezing/trembling at unfamiliar people, panic handling reactions.
- **Daily Quotas**:
  - *Physical Exercise*: 15–20 minutes max (short, joint-safe play intervals).
  - *Mental Enrichment*: 15 minutes (snuffle mats, lick mats, gentle scent exploration).

### 2.2 Adolescence & Junior (6–18/24 Months)
- **Neurology**: Gonadal hormone surge, synaptic pruning in prefrontal cortex, second fear imprint period (6–14 months).
- **Clinical Focus**: Boundary testing management, impulse control protocols, maintaining subthreshold focus around high-arousal stimuli.
- **Normal Behaviors**: Temporary regression in loose-leash walking, sudden barking at previously familiar objects (trash cans, bicycles), heightened distractibility.
- **Red Flags**: Sudden lunging with intent to puncture, escalation to Dunbar Level 3 bite, sustained hypervigilance (>15 min recovery).
- **Daily Quotas**:
  - *Physical Exercise*: 45–60 minutes (decompression sniffing walks, fetch in secure areas).
  - *Mental Enrichment*: 25–35 minutes (shaping games, puzzle feeders, impulse-control routines).

### 2.3 Prime Adulthood (1.5/2–7 Years)
- **Neurology**: Behavioral maturity achieved; neural pathways and coping strategies consolidated.
- **Clinical Focus**: Long-term desensitization & counter-conditioning (DS/CC), maintaining subthreshold safety zones, routine consistency.
- **Normal Behaviors**: Predictable trigger reactions, selective dog/human preferences, stable sleep rhythms.
- **Red Flags**: Sudden onset aggression without history (immediate veterinary pain/thyroid rule-out).
- **Daily Quotas**:
  - *Physical Exercise*: 30–60 minutes (tailored to breed drive).
  - *Mental Enrichment*: 20 minutes (enrichment toys, trick training, decompression licks).

### 2.4 Mature Senior (7–11+ Years)
- **Neurology**: Early neurodegenerative changes, gradual sensory decline (lenticular sclerosis, hearing loss), osteoarthritis prevalence (>80%).
- **Clinical Focus**: Environmental adaptations (ramps, rugs, night lights), pain-aware behavioral handling, gentle cognitive preservation.
- **Normal Behaviors**: Reduced tolerance for sudden loud noises, slower post-stress recovery, longer daytime sleeping.
- **Red Flags**: DISHA signs (Disorientation, altered Interactions, Sleep-wake cycles, House soiling, Activity changes), aggressive snaps when touched in arthritic areas.
- **Daily Quotas**:
  - *Physical Exercise*: 15–30 minutes (gentle, low-impact sniff walks).
  - *Mental Enrichment*: 15–20 minutes (snuffle mats, gentle olfactory puzzles).

### 2.5 Geriatric / Golden Years (11–15+ Years)
- **Neurology**: Advanced sensory decline, vulnerability to twilight confusion / sundowning, low stress tolerance.
- **Clinical Focus**: Palliative behavioral support, anxiety minimization, strict predictability, emotional reassurance.
- **Normal Behaviors**: Seeking constant guardian proximity, vocalization when waking up disoriented.
- **Red Flags**: Acute vestibular signs, severe vocal pacing, complete detachment.
- **Daily Quotas**:
  - *Physical Exercise*: 10–15 minutes (gentle garden ambling).
  - *Mental Enrichment*: 10–15 minutes (lick mats, gentle tactile massage).

---

## 3. The 3-3-3 Rescue Decompression & Gotcha Day Engine

For rescue pets (`isRescue == true`), TheraPet models the veterinary **3-3-3 Decompression Rule** calculated from `effectiveAdoptionDate` (either `adoptionDate` or earliest historical entry):

```mermaid
flowchart LR
    P1["Phase 1: First 3 Days\nDecompression & Safe Zone\n'Feeling overwhelmed & shut down'"] --> P2["Phase 2: First 3 Weeks\nLearning the Routine\n'Settling in & personality emerging'"]
    P2 --> P3["Phase 3: First 3 Months\nBuilding Trust & Security\n'Complete comfort & bonding'"]
    P3 --> P4["Phase 4: 3+ Months\nForever Family Champion\n'Lifelong resilience & security'"]
```

### 3.1 Phase Breakdown & In-App Guidance
1. **Phase 1: Days 1–3 — Decompression & Safe Zone**:
   - *State*: Overwhelmed, scared, irregular appetite/elimination, testing boundaries.
   - *Guidance*: Low-stress sanctuary room, zero visitors, no forced interactions, low behavioral criteria.
2. **Phase 2: Days 4–21 — Learning the Routine**:
   - *State*: Settling into daily rhythm, realizing permanence, true personality and triggers surface.
   - *Guidance*: Strict feeding/walk schedules, early trigger mapping, calm boundary setting.
3. **Phase 3: Days 22–90 — Building Trust & Security**:
   - *State*: Feeling safe, bonding with household members, receptive to training.
   - *Guidance*: Progressive desensitization, departure training, structured enrichment.
4. **Phase 4: Day 90+ — Forever Home Secured**:
   - *State*: Fully integrated family member.
   - *Celebration*: Unlocks the *"Forever Home Secured"* badge and annual Gotcha Day celebrations.

---

## 4. Gamified Lifetime Harmony System & Bond XP

To motivate parents without toxic pressure or punishing streaks, TheraPet features a science-backed, positive-only **Harmony System**:

### 4.1 Bond XP Earnings Matrix
| Action | Harmony XP Earned | Rationale |
| :--- | :--- | :--- |
| **Daily Check-In Logged** | `+15 XP` | Consistent observational awareness |
| **Calm Training Session** | `+25 XP` | Active subthreshold behavioral conditioning |
| **Incident De-Escalation Logged** | `+20 XP` | Mindful recovery management |
| **7-Day Consecutive Check-In Streak** | `+50 XP (Bonus)` | Long-term guardian dedication |
| **Meeting Daily Enrichment Quota** | `+10 XP (Bonus)` | Species-appropriate mental welfare |
| **Veterinary Clinical Report Exported** | `+30 XP (Bonus)` | Proactive collaboration with care team |

### 4.2 Harmony Progression Tiers (15 Levels)
- **Levels 1–3 (Foundations)**: `Seedling Bond` ➔ `Budding Trust` ➔ `Steady Anchor` (0 – 450 XP)
- **Levels 4–6 (Companionship)**: `Trusted Companion` ➔ `Attuned Guardian` ➔ `Resilience Partner` (451 – 1,200 XP)
- **Levels 7–9 (Harmony)**: `Harmony Navigator` ➔ `Serenity Keeper` ➔ `Sync Guardian` (1,201 – 2,250 XP)
- **Levels 10–12 (Mastery)**: `Harmony Master` ➔ `De-escalation Hero` ➔ `Empathetic Guide` (2,251 – 3,750 XP)
- **Levels 13–15 (Legendary)**: `Devoted Guardian` ➔ `Bond Luminary` ➔ `Lifetime Soulmate` (3,751 – 6,000+ XP)

---

## 5. Unlockable Lifetime Badges & Trophy Case

A collection of 16 beautifully designed milestone badges organized into 4 distinct categories:

```mermaid
flowchart TD
    subgraph Badges["16+ Unlockable Lifetime Badges"]
        direction TB
        subgraph Cat1["1. Life Stage Journey"]
            B1["🍼 Puppyhood / Kittenhood Explorer"]
            B2["⚡ Adolescent Horizon Navigator"]
            B3["🛡️ Adult Steadiness Champion"]
            B4["🌟 Golden Years Guardian"]
        end
        subgraph Cat2["2. Rescue & Bond Milestones"]
            B5["🏡 Decompression Hero (3 Days)"]
            B6["🐾 Routine Master (3 Weeks)"]
            B7["❤️ Forever Home Secured (3 Months)"]
            B8["🎂 Gotcha Day Anniversary"]
        end
        subgraph Cat3["3. Behavioral Resilience"]
            B9["🚪 Subthreshold Departure Pro (10 Calm Sessions)"]
            B10["⚡ Thunderstorm Braveheart (3 Sound Sessions)"]
            B11["🎯 Clicker Precision Pioneer (100 Marks)"]
            B12["🕊️ Rapid Recovery Star (< 3 min Recovery)"]
        end
        subgraph Cat4["4. Consistency & Dedication"]
            B13["🔥 7-Day Serenity Streak"]
            B14["🌟 30-Day Devotion Club"]
            B15["📖 100th Behavioral Pulse"]
            B16["🩺 Clinical Partner (Shared Report)"]
        end
    end
```

### 5.1 Badge Interactive Modal (`BadgeDetailSheet.swift`)
- Full-screen celebratory modal with haptic feedback and SwiftUI confetti particles on first unlock.
- Displays unlock date, progress meter (if locked), clinical behavioral context, and an **Instagram/Messages-ready Share Card**.

---

## 6. Longitudinal Behavioral Trajectory & Zero-Migration Data Architecture

All lifetime metrics are computed dynamically from existing SwiftData entities without schema-breaking migrations:

### 6.1 Derived Indicators on `PetProfile`
1. `lifeStage`: Evaluated via `PetLifeStage.calculate(birthDate, species, weightLbs)`.
2. `humanAgeEquivalent`: Computed physiological age integer.
3. `effectiveAdoptionDate`: Returns `adoptionDate ?? earliestHistoricalDate`.
4. `rescuePhase`: Evaluated from `effectiveAdoptionDate` (or `nil` if not a rescue).
5. `lifetimeDaysTracked`: Count of days from the earliest check-in/incident/creation to today.
6. `lifetimeAverageFAS`: Mean FAS across the pet's lifetime history.
7. `lifetimeFASDelta`: Baseline first-14-days FAS average minus current-14-days FAS average (e.g. `"-1.4 drop"`).
8. `lifetimeCalmPercentage`: Percentage of historical training sessions rated `"calm"`.
9. `historicalLifeStage(for: Date)`: Determines what developmental stage the pet was in on any given date.
10. `harmonyData`: Returns `(level: Int, title: String, currentXP: Int, nextLevelXP: Int, progress: Double)`.
11. `allBadges`: Array of 16 `LifetimeBadge` objects with real-time unlocked/progress state.

---

## 7. Phased Implementation Breakdown

The roadmap is structured into 6 sequential phases to ensure continuous compilation, zero data loss, and thorough verification at every milestone.

```mermaid
flowchart TD
    P1["Phase 1: Core Domain Models & Computed Intelligence Engine"] --> P2["Phase 2: Home Screen Lifetime & Gamification Experience"]
    P2 --> P3["Phase 3: Pet Profile Screen & Lifespan Journey Visualizers"]
    P3 --> P4["Phase 4: Dedicated Educational Sheets (3-3-3 Guide & Badge Modal)"]
    P4 --> P5["Phase 5: AI Behavioral Coach & Clinical Telehealth Integration"]
    P5 --> P6["Phase 6: Comprehensive Testing, TestRunner Suite & Quality Assurance"]
```

---

### Phase 1: Core Domain Models & Computed Intelligence Engine
*Focus: Data structures, veterinary algorithms, and backward-compatible model extensions.*

#### Deliverables & Code Changes:
1. **`theraPet/Models/PetLifeStage.swift`** [NEW]:
   - `enum PetLifeStage`: `.puppyOrKitten`, `.adolescent`, `.adult`, `.senior`, `.geriatric`.
   - Methods: `title(for: String)`, `iconName`, `color`, `developmentalFocus`, `recommendedTargets(for: String)`.
   - Static method: `calculate(birthDate: Date, species: String, weightLbs: Double) -> PetLifeStage`.
   - Static method: `calculateHumanAge(birthDate: Date, species: String, weightLbs: Double) -> Int`.
2. **`theraPet/Models/RescuePhase.swift`** [NEW]:
   - `enum RescuePhase`: `.decompression`, `.learningRoutine`, `.buildingTrust`, `.foreverFamily`.
   - Properties: `phaseNumber`, `title`, `guidanceTips: [String]`, `color`, `iconName`.
   - Static method: `calculate(adoptionDate: Date?) -> RescuePhase?`.
3. **`theraPet/Models/LifetimeBadge.swift`** [NEW]:
   - `enum BadgeCategory`: `.lifeStage`, `.rescue`, `.resilience`, `.consistency`.
   - `struct LifetimeBadge: Identifiable`: `id`, `title`, `description`, `icon`, `category`, `isUnlocked`, `unlockedDate`, `progress: Double`, `clinicalSignificance`.
4. **`theraPet/Models/PetProfile.swift`** [MODIFY]:
   - Add optional property: `var adoptionDate: Date? = nil`.
   - Update `init(...)` with `adoptionDate: Date? = nil`.
   - Add computed properties:
     - `var effectiveAdoptionDate: Date?`: returns `adoptionDate ?? earliestRecordedDate`.
     - `var lifeStage: PetLifeStage`.
     - `var humanAgeEquivalent: Int`.
     - `var rescuePhase: RescuePhase?`.
     - `var daysSinceGotchaDay: Int?`.
     - `var isBirthdayToday: Bool`.
     - `var isGotchaDayToday: Bool`.
     - `var lifetimeDaysTracked: Int`.
     - `var lifetimeAverageFAS: Double`.
     - `var lifetimeFASDelta: Double`.
     - `var lifetimeCalmPercentage: Double`.
     - `var harmonyData: (level: Int, title: String, currentXP: Int, nextLevelXP: Int, progress: Double)`.
     - `var allBadges: [LifetimeBadge]`.
     - `var unlockedBadges: [LifetimeBadge]`.
     - `func historicalLifeStage(for date: Date) -> PetLifeStage`.

#### Acceptance Criteria for Phase 1:
- `xcodebuild` compiles with zero warnings or errors.
- Unit tests verify life stage transitions for cats, small dogs, and giant dogs.
- Human age non-linear equation accurately yields ~24 at 2 years for dogs, and ~24 at 2 years for cats.
- Pets with `isRescue == true` and `adoptionDate == nil` successfully evaluate `rescuePhase` based on their profile creation date.

---

### Phase 2: Home Screen Lifetime & Gamification Experience
*Focus: First impressions, celebration alerts, daily targets, and emotional bond gauge.*

#### Deliverables & Code Changes:
1. **`theraPet/HomeView.swift`** [MODIFY]:
   - **Celebration Banners**:
     - Birthday Banner: displays when `pet.isBirthdayToday` is true.
     - Gotcha Day Banner: displays when `pet.isGotchaDayToday` is true.
   - **Life Stage & Harmony Compass Card**:
     - Stage pill (e.g. `Adolescent Dog • 1 yr, 2 mo (~18 in human years)`).
     - 3-3-3 Rescue status pill (e.g. `3-3-3 Phase: Building Trust (Day 42)`).
     - Developmental Focus snippet with button to open `PetLifeStageGuideSheet`.
     - Interactive Harmony Level Bar with XP counter and level badge.
   - **Lifetime Progress Strip**:
     - 3-column stats bar: `[ Lifetime Days Tracked ]`, `[ FAS Improvement Delta ]`, `[ Calm Departure % ]`.
2. **`theraPet/Views/DailyCheckInSheet.swift`** [MODIFY]:
   - Calibrate slider initial defaults: when creating a check-in, set `exerciseMinutes` and `enrichmentMinutes` to the pet's `lifeStage.recommendedTargets`.
   - Add inline "Target Met! 🎯" visual indicators next to sliders when the logged value meets or exceeds the developmental quota.

#### Acceptance Criteria for Phase 2:
- Home screen shows the Life Stage Compass card with correct life stage, human age, and rescue phase.
- Sliders on `DailyCheckInSheet` auto-fill with life-stage-calibrated targets.
- Harmony bar correctly renders current XP and progress percentage.

---

### Phase 3: Pet Profile Screen & Lifespan Journey Visualizers
*Focus: Lifespan progression rail, trophy case showcase, and longitudinal timeline.*

#### Deliverables & Code Changes:
1. **`theraPet/PetView.swift`** [MODIFY]:
   - **Lifespan Journey Roadmap**:
     - 5-stage horizontal visualizer (`Puppy/Kitten` ➔ `Adolescent` ➔ `Adult` ➔ `Senior` ➔ `Geriatric`).
     - Distinct glowing indicator for current life stage ("You Are Here").
     - Tapping any node opens `PetLifeStageGuideSheet` focused on that stage.
   - **Lifetime Trophy Case Showcase**:
     - Horizontal scrolling row of unlocked badges with icon, title, and mini progress rings.
     - "View All Badges (\(unlocked)/16)" button to open full grid.
   - **Chronological Lifetime Behavioral Timeline**:
     - Longitudinal event feed listing trigger discoveries, medication starts, and milestone breakthroughs with pet's life stage at the time.
2. **`theraPet/Views/PetProfileEditorSheet.swift`** [MODIFY]:
   - Add `DatePicker("Gotcha Day / Adoption Date", selection: $adoptionDate, displayedComponents: .date)` under the `isRescue` toggle.
   - Display live estimated life stage badge based on selected `birthDate`.

#### Acceptance Criteria for Phase 3:
- Lifespan roadmap accurately positions the pet along the 5 stages.
- Editing pet profile preserves `adoptionDate` in SwiftData.
- Chronological timeline accurately maps historical life stages for past events.

---

### Phase 4: Dedicated Educational Sheets
*Focus: Rich clinical guidance sheets, rescue decompression roadmap, and celebratory badge rewards.*

#### Deliverables & Code Changes:
1. **`theraPet/Views/PetLifeStageGuideSheet.swift`** [NEW]:
   - Modal sheet with segmented tabs:
     - **Tab 1: Life Stages**: Detailed breakdown of neurology, normalcy benchmarks, red flags, and daily quotas for all 5 stages.
     - **Tab 2: The 3-3-3 Rescue Guide**: Decompression guidance for Days 1–3, Weeks 1–3, and Months 1–3.
     - **Tab 3: Socialization Passport**: Interactive checklist for puppy/kitten novel exposures (surfaces, sounds, handling).
2. **`theraPet/Views/BadgeDetailSheet.swift`** [NEW]:
   - Modal sheet for badge inspection:
     - Large glowing badge artwork and category pill.
     - Unlock date and criteria explanation.
     - Fear Free® / Veterinary behavioral science rationale.
     - Shareable achievement card button (using `ShareLink` for Messages/Photos).
     - Confetti particle burst on newly unlocked badges.

#### Acceptance Criteria for Phase 4:
- Tapping life stages on the Home screen or PetView opens `PetLifeStageGuideSheet`.
- Tapping any badge in the Trophy Case opens `BadgeDetailSheet` with correct details and share functionality.

---

### Phase 5: AI Behavioral Coach & Clinical Telehealth Integration
*Focus: Age-aware generative AI prompts and veterinary PDF report longitudinal data.*

#### Deliverables & Code Changes:
1. **`theraPet/Services/LLMService.swift`** [MODIFY]:
   - Update `PetContextPayload` to include:
     - `lifeStage`: e.g. "Adolescent Dog (14 months)"
     - `humanAge`: e.g. 19
     - `rescuePhase`: e.g. "Building Trust (Day 42)"
     - `harmonyLevel`: e.g. "Level 8: Serenity Keeper"
     - `lifetimeFASDelta`: e.g. "-1.4 FAS reduction"
   - Enhance system prompt instructions:
     - Guide puppy questions toward subthreshold socialization and bite inhibition.
     - Ground adolescent advice in hormonal surges, second fear periods, and patience.
     - Screen senior questions for DISHA cognitive dysfunction or joint discomfort.
2. **`theraPet/CoachChatView.swift`** [MODIFY]:
   - Add dynamic life-stage suggestion chips (e.g. *"Why is my puppy biting?"*, *"Adolescent regression tips"*, *"Senior comfort routines"*).
3. **`theraPet/Views/ClinicalReportView.swift`** [MODIFY]:
   - Update Patient Signalment table with Life Stage, Human Age Equivalence, and 3-3-3 Rescue Phase.
   - Include a **Lifetime Longitudinal Trajectory** section in the PDF summary.
4. **`theraPet/Views/FASProgressChartView.swift`** [MODIFY]:
   - Add `"Lifetime"` filter to the time range picker alongside `"7D"` and `"30D"`.

#### Acceptance Criteria for Phase 5:
- AI Coach responses directly acknowledge the pet's developmental stage.
- Clinical PDF export contains complete life stage signalment and multi-year trajectory.
- FAS chart correctly aggregates longitudinal data across the pet's entire logged history.

---

### Phase 6: Comprehensive Testing, TestRunner Suite & Quality Assurance
*Focus: Unit tests, mock endpoint validation, and compilation assurance.*

#### Deliverables & Code Changes:
1. **`theraPet/Tests/LifeStageTests.swift`** [NEW]:
   - Test life stage calculations across puppy, adolescent, adult, senior, and geriatric ages for both dogs (small, medium, giant) and cats.
   - Test human age formula for edge cases (e.g. 6-month puppy, 15-year senior dog).
   - Test 3-3-3 rescue phase boundaries (Day 1, Day 14, Day 45, Day 120).
   - Test fallback to profile creation date when `adoptionDate` is nil.
   - Test Harmony XP calculations and badge unlock rules.
2. **`theraPet/Tests/TheraPetTestRunner.swift`** [MODIFY]:
   - Register new test cases in test runner suite.
3. **Full Build & Execution**:
   - Run `xcodebuild -scheme TheraPet -destination "generic/platform=iOS Simulator" -configuration Debug build`.

#### Acceptance Criteria for Phase 6:
- All unit test cases pass.
- Clean Xcode build with zero compiler errors.
- Visual inspection confirms flawless UI layout on both iPhone and iPad simulator form factors.

---

## 8. Summary Checklist of Impacted Files

| File Path | Status | Primary Responsibility |
| :--- | :--- | :--- |
| `theraPet/Models/PetLifeStage.swift` | **NEW** | Life stage taxonomy, human age math, target quotas |
| `theraPet/Models/RescuePhase.swift` | **NEW** | 3-3-3 Rescue decompression rules and guidance |
| `theraPet/Models/LifetimeBadge.swift` | **NEW** | 16+ milestone badges, categories, progress evaluation |
| `theraPet/Models/PetProfile.swift` | **MODIFY** | `adoptionDate`, computed lifetime indicators & badges |
| `theraPet/HomeView.swift` | **MODIFY** | Life Stage Compass, celebration banners, Harmony bar |
| `theraPet/Views/DailyCheckInSheet.swift` | **MODIFY** | Quota-calibrated slider defaults and target badges |
| `theraPet/PetView.swift` | **MODIFY** | Lifespan roadmap, trophy case preview, timeline |
| `theraPet/Views/PetProfileEditorSheet.swift` | **MODIFY** | Gotcha Day date picker, live stage preview |
| `theraPet/Views/PetLifeStageGuideSheet.swift` | **NEW** | Stage guide, 3-3-3 roadmap, socialization passport |
| `theraPet/Views/BadgeDetailSheet.swift` | **NEW** | Celebratory badge inspection modal & share card |
| `theraPet/Services/LLMService.swift` | **MODIFY** | System prompt life stage context injection |
| `theraPet/CoachChatView.swift` | **MODIFY** | Dynamic life-stage suggestion chips |
| `theraPet/Views/ClinicalReportView.swift` | **MODIFY** | Signalment with life stage & lifetime trajectory |
| `theraPet/Views/FASProgressChartView.swift` | **MODIFY** | "Lifetime" time range longitudinal trend option |
| `theraPet/Tests/LifeStageTests.swift` | **NEW** | Unit test suite for life stages, age math, and badges |
