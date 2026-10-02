package domain

import (
	"math"
	"strings"
	"time"
)

// LifeStageCode defines standardized developmental life stages
type LifeStageCode string

const (
	LifeStagePuppyOrKitten LifeStageCode = "PUPPY_OR_KITTEN"
	LifeStageAdolescent    LifeStageCode = "ADOLESCENT"
	LifeStageAdult         LifeStageCode = "ADULT"
	LifeStageSenior        LifeStageCode = "SENIOR"
	LifeStageGeriatric     LifeStageCode = "GERIATRIC"
)

// LifeStageInfo encapsulates developmental classification and daily quotas
type LifeStageInfo struct {
	Code                    LifeStageCode `json:"code"`
	Title                   string        `json:"title"`
	IconName                string        `json:"icon_name"`
	Color                   string        `json:"color"`
	DevelopmentalFocus      string        `json:"developmental_focus"`
	TargetExerciseMinutes   int           `json:"target_exercise_minutes"`
	TargetEnrichmentMinutes int           `json:"target_enrichment_minutes"`
}

// RescueJourneyInfo models the 3-3-3 decompression progress
type RescueJourneyInfo struct {
	IsRescue              bool     `json:"is_rescue"`
	AdoptionDate          *string  `json:"adoption_date,omitempty"`
	EffectiveAdoptionDate string   `json:"effective_adoption_date"`
	PhaseNumber           int      `json:"phase_number"`
	PhaseTitle            string   `json:"phase_title"`
	DaysIn                int      `json:"days_in"`
	GuidanceTips          []string `json:"guidance_tips"`
}

// HarmonyInfo models the 15-tier Bond XP progression
type HarmonyInfo struct {
	TotalXP         int     `json:"total_xp"`
	Level           int     `json:"level"`
	LevelTitle      string  `json:"level_title"`
	CurrentLevelXP  int     `json:"current_level_xp"`
	NextLevelXP     int     `json:"next_level_xp"`
	ProgressPercent float64 `json:"progress_percent"`
}

// LifetimeTrajectory summarizes longitudinal behavioral health
type LifetimeTrajectory struct {
	DaysTracked            int     `json:"days_tracked"`
	LifetimeAverageFAS     float64 `json:"lifetime_average_fas"`
	LifetimeFASDelta       float64 `json:"lifetime_fas_delta"`
	CalmSuccessRate        float64 `json:"calm_success_rate"`
	TotalCheckins          int     `json:"total_checkins"`
	TotalIncidents         int     `json:"total_incidents"`
	TotalTrainingSessions int     `json:"total_training_sessions"`
}

// CelebrationsInfo captures Gotcha Day and Birthday milestones
type CelebrationsInfo struct {
	IsBirthdayToday  bool    `json:"is_birthday_today"`
	IsGotchaDayToday bool    `json:"is_gotcha_day_today"`
	BirthDate        *string `json:"birth_date,omitempty"`
	AdoptionDate     *string `json:"adoption_date,omitempty"`
}

// LifetimeSummaryResponse is the comprehensive summary payload for the client
type LifetimeSummaryResponse struct {
	LifeStage           LifeStageInfo       `json:"life_stage"`
	HumanAgeEquivalent  int                 `json:"human_age_equivalent"`
	RescueJourney       *RescueJourneyInfo  `json:"rescue_journey,omitempty"`
	Harmony             HarmonyInfo         `json:"harmony"`
	Trajectory          LifetimeTrajectory  `json:"trajectory"`
	Celebrations        CelebrationsInfo    `json:"celebrations"`
}

// LifetimeBadgeDTO represents an unlockable achievement
type LifetimeBadgeDTO struct {
	ID                   string     `json:"id"`
	Title                string     `json:"title"`
	Description          string     `json:"description"`
	Icon                 string     `json:"icon"`
	Category             string     `json:"category"`
	IsUnlocked           bool       `json:"is_unlocked"`
	UnlockedAt           *time.Time `json:"unlocked_at,omitempty"`
	Progress             float64    `json:"progress"`
	ClinicalSignificance string     `json:"clinical_significance"`
}

// CalculateLifeStage determines life stage based on birth date, species, and weight
func CalculateLifeStage(birthDate time.Time, species Species, weightLbs float64, targetDate time.Time) LifeStageInfo {
	diffDays := targetDate.Sub(birthDate).Hours() / 24.0
	totalMonths := math.Max(0.0, diffDays/30.4375)
	years := totalMonths / 12.0

	isCat := strings.EqualFold(string(species), "Cat")

	var code LifeStageCode
	if isCat {
		if totalMonths < 6.0 {
			code = LifeStagePuppyOrKitten
		} else if years < 2.0 {
			code = LifeStageAdolescent
		} else if years < 11.0 {
			code = LifeStageAdult
		} else if years < 15.0 {
			code = LifeStageSenior
		} else {
			code = LifeStageGeriatric
		}
	} else {
		// Canine classification by weight class
		if weightLbs < 25.0 {
			if totalMonths < 6.0 {
				code = LifeStagePuppyOrKitten
			} else if totalMonths < 14.0 {
				code = LifeStageAdolescent
			} else if years < 8.0 {
				code = LifeStageAdult
			} else if years < 12.0 {
				code = LifeStageSenior
			} else {
				code = LifeStageGeriatric
			}
		} else if weightLbs <= 50.0 {
			if totalMonths < 6.0 {
				code = LifeStagePuppyOrKitten
			} else if totalMonths < 18.0 {
				code = LifeStageAdolescent
			} else if years < 7.0 {
				code = LifeStageAdult
			} else if years < 11.0 {
				code = LifeStageSenior
			} else {
				code = LifeStageGeriatric
			}
		} else {
			// Large / Giant dog (> 50 lbs)
			if totalMonths < 6.0 {
				code = LifeStagePuppyOrKitten
			} else if totalMonths < 24.0 {
				code = LifeStageAdolescent
			} else if years < 6.0 {
				code = LifeStageAdult
			} else if years < 9.0 {
				code = LifeStageSenior
			} else {
				code = LifeStageGeriatric
			}
		}
	}

	return BuildLifeStageInfo(code, isCat)
}

// BuildLifeStageInfo populates metadata and targets for a life stage code
func BuildLifeStageInfo(code LifeStageCode, isCat bool) LifeStageInfo {
	switch code {
	case LifeStagePuppyOrKitten:
		title := "Puppyhood"
		if isCat {
			title = "Kittenhood"
		}
		exMins := 20
		if isCat {
			exMins = 15
		}
		return LifeStageInfo{
			Code:                    code,
			Title:                   title,
			IconName:                "pawprint.fill",
			Color:                   "mint",
			DevelopmentalFocus:      "Gentle habituation, bite inhibition & positive socialization without flooding.",
			TargetExerciseMinutes:   exMins,
			TargetEnrichmentMinutes: 15,
		}
	case LifeStageAdolescent:
		title := "Adolescence"
		if isCat {
			title = "Junior"
		}
		exMins := 50
		if isCat {
			exMins = 30
		}
		return LifeStageInfo{
			Code:                    code,
			Title:                   title,
			IconName:                "bolt.heart.fill",
			Color:                   "orange",
			DevelopmentalFocus:      "Boundary testing management, impulse control conditioning & navigating fear imprint periods.",
			TargetExerciseMinutes:   exMins,
			TargetEnrichmentMinutes: 30,
		}
	case LifeStageAdult:
		exMins := 45
		if isCat {
			exMins = 25
		}
		return LifeStageInfo{
			Code:                    code,
			Title:                   "Prime Adulthood",
			IconName:                "shield.checkered",
			Color:                   "blue",
			DevelopmentalFocus:      "Habit consolidation, predictable routines & subthreshold desensitization maintenance.",
			TargetExerciseMinutes:   exMins,
			TargetEnrichmentMinutes: 20,
		}
	case LifeStageSenior:
		exMins := 20
		if isCat {
			exMins = 15
		}
		return LifeStageInfo{
			Code:                    code,
			Title:                   "Mature Senior",
			IconName:                "sparkles",
			Color:                   "purple",
			DevelopmentalFocus:      "Environmental adaptations, pain-aware behavioral handling & gentle cognitive preservation.",
			TargetExerciseMinutes:   exMins,
			TargetEnrichmentMinutes: 20,
		}
	case LifeStageGeriatric:
		exMins := 15
		if isCat {
			exMins = 10
		}
		return LifeStageInfo{
			Code:                    code,
			Title:                   "Golden Years / Geriatric",
			IconName:                "sun.max.fill",
			Color:                   "yellow",
			DevelopmentalFocus:      "Palliative behavioral comfort, twilight sundowning management & reassuring presence.",
			TargetExerciseMinutes:   exMins,
			TargetEnrichmentMinutes: 15,
		}
	default:
		return LifeStageInfo{
			Code:                    LifeStageAdult,
			Title:                   "Adult Maturity",
			IconName:                "shield.checkered",
			Color:                   "blue",
			DevelopmentalFocus:      "Routine stability and enrichment.",
			TargetExerciseMinutes:   30,
			TargetEnrichmentMinutes: 20,
		}
	}
}

// CalculateHumanAge computes physiological human age equivalence using AAHA/AVMA curves
func CalculateHumanAge(birthDate time.Time, species Species, weightLbs float64, targetDate time.Time) int {
	diffDays := targetDate.Sub(birthDate).Hours() / 24.0
	totalMonths := math.Max(0.0, diffDays/30.4375)
	ageYears := totalMonths / 12.0

	if ageYears <= 0.0 {
		return 0
	}
	if ageYears <= 1.0 {
		return int(math.Round(ageYears * 15.0))
	}
	if ageYears <= 2.0 {
		return int(math.Round(15.0 + (ageYears-1.0)*9.0)) // Reaches exactly 24 at Year 2
	}

	baseYears := 24.0
	remainingYears := ageYears - 2.0
	isCat := strings.EqualFold(string(species), "Cat")

	var annualRate float64
	if isCat || weightLbs < 25.0 {
		annualRate = 4.0
	} else if weightLbs <= 50.0 {
		annualRate = 5.0
	} else {
		annualRate = 6.5
	}

	return int(math.Round(baseYears + remainingYears*annualRate))
}

// CalculateRescuePhase calculates phase, daysIn, and clinical tips from effective adoption date
func CalculateRescuePhase(effectiveAdoptionDate time.Time, targetDate time.Time) (phaseNumber int, phaseTitle string, daysIn int, tips []string) {
	diffDays := int(targetDate.Sub(effectiveAdoptionDate).Hours() / 24.0)
	daysIn = diffDays + 1
	if daysIn < 1 {
		daysIn = 1
	}

	switch {
	case daysIn <= 3:
		phaseNumber = 1
		phaseTitle = "Decompression & Safe Zone"
		tips = []string{
			"Establish a quiet, designated sanctuary room with comfortable bedding and fresh water.",
			"Zero unfamiliar visitors or high-stress outings; keep environmental demands minimal.",
			"Allow decompression without forcing physical touch, handling, or direct eye contact.",
		}
	case daysIn <= 21:
		phaseNumber = 2
		phaseTitle = "Learning the Routine"
		tips = []string{
			"Maintain strict, predictable feeding, potty, and rest schedules to lower cortisol.",
			"Map early triggers from a safe, subthreshold distance without confrontation.",
			"Reinforce voluntary calm behaviors using gentle positive reinforcement.",
		}
	case daysIn <= 90:
		phaseNumber = 3
		phaseTitle = "Building Trust & Security"
		tips = []string{
			"Begin Julie Naismith subthreshold departure intervals to prevent separation anxiety.",
			"Introduce structured mental enrichment puzzles, snuffle mats, and lick surfaces.",
			"Celebrate behavioral breakthroughs and reinforce cues with high-value markers.",
		}
	default:
		phaseNumber = 4
		phaseTitle = "Forever Family Champion"
		tips = []string{
			"Lifelong resilience achieved; continue regular daily check-ins and mental enrichment.",
			"Celebrate annual Gotcha Day anniversaries to honor your pet's transformation.",
			"Partner proactively with your veterinarian for routine life-stage wellness.",
		}
	}
	return
}

// tierDef describes a single Harmony Level tier
type tierDef struct {
	Level int
	Title string
	MinXP int
	MaxXP int
}

var harmonyTiers = []tierDef{
	{1, "Seedling Bond", 0, 150},
	{2, "Budding Trust", 150, 300},
	{3, "Steady Anchor", 300, 450},
	{4, "Trusted Companion", 450, 650},
	{5, "Attuned Guardian", 650, 900},
	{6, "Resilience Partner", 900, 1200},
	{7, "Harmony Navigator", 1200, 1500},
	{8, "Serenity Keeper", 1500, 1850},
	{9, "Sync Guardian", 1850, 2250},
	{10, "Harmony Master", 2250, 2700},
	{11, "De-escalation Hero", 2700, 3200},
	{12, "Empathetic Guide", 3200, 3750},
	{13, "Devoted Guardian", 3750, 4400},
	{14, "Bond Luminary", 4400, 5200},
	{15, "Lifetime Soulmate", 5200, 6000},
}

// CalculateHarmonyProgress computes level, current XP in level, and progress percentage
func CalculateHarmonyProgress(totalXP int) HarmonyInfo {
	var currentTier tierDef
	matched := false
	for _, t := range harmonyTiers {
		if totalXP >= t.MinXP && totalXP < t.MaxXP {
			currentTier = t
			matched = true
			break
		}
	}
	if !matched {
		if totalXP >= 5200 {
			currentTier = harmonyTiers[len(harmonyTiers)-1]
		} else {
			currentTier = harmonyTiers[0]
		}
	}

	span := currentTier.MaxXP - currentTier.MinXP
	if span <= 0 {
		span = 1
	}
	currentInTier := totalXP - currentTier.MinXP
	if currentInTier < 0 {
		currentInTier = 0
	}

	var progress float64
	if currentTier.Level == 15 && totalXP >= 6000 {
		progress = 100.0
	} else {
		progress = math.Min(100.0, (float64(currentInTier)/float64(span))*100.0)
	}

	return HarmonyInfo{
		TotalXP:         totalXP,
		Level:           currentTier.Level,
		LevelTitle:      currentTier.Title,
		CurrentLevelXP:  currentInTier,
		NextLevelXP:     span,
		ProgressPercent: math.Round(progress*10) / 10,
	}
}

// LifetimeBadgesResponse is the payload for listing badges
type LifetimeBadgesResponse struct {
	PetID  string             `json:"pet_id"`
	Badges []LifetimeBadgeDTO `json:"badges"`
}

// UnlockBadgeRequest payload
type UnlockBadgeRequest struct {
	BadgeID    string                 `json:"badge_id"`
	Category   string                 `json:"category"`
	UnlockedAt *time.Time             `json:"unlocked_at,omitempty"`
	Metadata   map[string]interface{} `json:"metadata,omitempty"`
}

// UnlockBadgeResponse payload
type UnlockBadgeResponse struct {
	Status  string           `json:"status"`
	BadgeID string           `json:"badge_id"`
	Badge   LifetimeBadgeDTO `json:"badge"`
}

// LifetimeTimelineEvent represents a single chronological event in a pet's life
type LifetimeTimelineEvent struct {
	ID        string        `json:"id"`
	Timestamp time.Time     `json:"timestamp"`
	EventType string        `json:"event_type"` // "checkin", "incident", "training", "medication", "milestone"
	Title     string        `json:"title"`
	Subtitle  string        `json:"subtitle"`
	LifeStage LifeStageCode `json:"life_stage"`
	FASScore  *int          `json:"fas_score,omitempty"`
}

// LifetimeTimelineResponse payload
type LifetimeTimelineResponse struct {
	PetID    string                  `json:"pet_id"`
	Timeline []LifetimeTimelineEvent `json:"timeline"`
}

// BadgeEvaluationInput aggregates all criteria needed to evaluate the 16 badges
type BadgeEvaluationInput struct {
	LifeStageCode       LifeStageCode
	TotalCheckIns       int
	AdolescentCheckIns  int
	PuppyCheckIns       int
	SeniorCheckIns      int
	AdultCheckInsLowFAS int
	DaysSinceAdoption   int
	IsRescue            bool
	CalmDepartureCount  int
	SoundSessionsCount  int
	TotalClickerMarks   int
	FastestRecoveryMins int
	ConsecutiveCheckins int
	HasClinicalReport   bool
}

// EvaluateBadges computes unlock status and progress for all 16 canonical badges
func EvaluateBadges(input BadgeEvaluationInput, unlockedMap map[string]time.Time) []LifetimeBadgeDTO {
	badges := make([]LifetimeBadgeDTO, 0, 16)

	addBadge := func(
		id, title, desc, icon, category, clinicalSig string,
		current, target float64,
	) {
		progress := 0.0
		if target > 0 {
			progress = math.Min(1.0, current/target)
		}
		unlockedAt, isUnlocked := unlockedMap[id]
		if !isUnlocked && progress >= 1.0 {
			isUnlocked = true
			now := time.Now()
			unlockedAt = now
		}

		item := LifetimeBadgeDTO{
			ID:                   id,
			Title:                title,
			Description:          desc,
			Icon:                 icon,
			Category:             category,
			IsUnlocked:           isUnlocked,
			Progress:             math.Round(progress*100.0) / 100.0,
			ClinicalSignificance: clinicalSig,
		}
		if isUnlocked && !unlockedAt.IsZero() {
			item.UnlockedAt = &unlockedAt
		}
		badges = append(badges, item)
	}

	// 1. Life Stage Journey
	addBadge(
		"puppyhood_explorer",
		"Puppyhood Explorer",
		"Logged 10 early developmental check-ins during puppyhood or kittenhood",
		"pawprint.fill",
		"Life Stage",
		"Celebrates critical socialization and foundational resilience.",
		float64(input.PuppyCheckIns), 10,
	)
	addBadge(
		"adolescent_navigator",
		"Adolescent Horizon Navigator",
		"Logged 15 check-ins or training sessions during adolescence",
		"bolt.fill",
		"Life Stage",
		"Rewards patience during hormonal surges and synaptic pruning.",
		float64(input.AdolescentCheckIns), 15,
	)
	addBadge(
		"adult_champion",
		"Adult Steadiness Champion",
		"Maintained low FAS (< 2.5) across 30 adult check-ins",
		"shield.checkered",
		"Life Stage",
		"Validates long-term emotional stability and habit maintenance.",
		float64(input.AdultCheckInsLowFAS), 30,
	)
	addBadge(
		"golden_guardian",
		"Golden Years Guardian",
		"Logged 20 comfort check-ins during senior or geriatric years",
		"sparkles",
		"Life Stage",
		"Encourages proactive pain management and cognitive preservation.",
		float64(input.SeniorCheckIns), 20,
	)

	// 2. Rescue & Bond Milestones
	daysAdoption := 0.0
	if input.IsRescue {
		daysAdoption = float64(input.DaysSinceAdoption)
	}
	addBadge(
		"decompression_hero",
		"Decompression Hero",
		"Completed the first 3 days of rescue decompression in a low-stress safe zone",
		"house.fill",
		"Rescue",
		"Honors initial sanctuary management and low-stress decompression.",
		daysAdoption, 3,
	)
	addBadge(
		"routine_master",
		"Routine Master",
		"Reached 3 weeks of rescue acclimation with predictable daily routines",
		"calendar.badge.clock",
		"Rescue",
		"Recognizes routine stabilization as real personality and triggers emerge.",
		daysAdoption, 21,
	)
	addBadge(
		"forever_home_secured",
		"Forever Home Secured",
		"Reached 3 months of rescue integration; deep trust and security consolidated",
		"heart.circle.fill",
		"Rescue",
		"Celebrates the culmination of the 3-3-3 rescue decompression journey.",
		daysAdoption, 90,
	)
	addBadge(
		"gotcha_anniversary",
		"Gotcha Day Anniversary",
		"Celebrated 1 full year together since Gotcha Day",
		"gift.fill",
		"Rescue",
		"Milestone celebrating 365 days of lifelong devotion and companionship.",
		daysAdoption, 365,
	)

	// 3. Behavioral Resilience
	addBadge(
		"subthreshold_departure_pro",
		"Subthreshold Departure Pro",
		"Logged 10 calm departure training sessions without stress escalation",
		"door.left.hand.open",
		"Resilience",
		"Confirms systematic desensitization progress for separation anxiety.",
		float64(input.CalmDepartureCount), 10,
	)
	addBadge(
		"thunderstorm_braveheart",
		"Thunderstorm Braveheart",
		"Completed 3 sound desensitization sessions at subthreshold volumes",
		"cloud.bolt.rain.fill",
		"Resilience",
		"Fosters counter-conditioning against auditory phobias.",
		float64(input.SoundSessionsCount), 3,
	)
	addBadge(
		"clicker_precision_pioneer",
		"Clicker Precision Pioneer",
		"Marked 100 successful reward repetitions during positive reinforcement sessions",
		"target",
		"Resilience",
		"Rewards marker timing precision and positive reinforcement mechanics.",
		float64(input.TotalClickerMarks), 100,
	)
	fastestRecoveryProgress := 0.0
	if input.FastestRecoveryMins > 0 && input.FastestRecoveryMins <= 3 {
		fastestRecoveryProgress = 1.0
	}
	addBadge(
		"rapid_recovery_star",
		"Rapid Recovery Star",
		"Achieved de-escalation and calm recovery in 3 minutes or less following a trigger incident",
		"wind",
		"Resilience",
		"Measures nervous system resilience and effective guardian de-escalation.",
		fastestRecoveryProgress, 1.0,
	)

	// 4. Consistency & Dedication
	addBadge(
		"serenity_streak_7",
		"7-Day Serenity Streak",
		"Maintained a consecutive 7-day daily check-in streak",
		"flame.fill",
		"Consistency",
		"Encourages mindful daily observation habits.",
		float64(input.ConsecutiveCheckins), 7,
	)
	addBadge(
		"devotion_club_30",
		"30-Day Devotion Club",
		"Logged 30 total daily check-ins across the pet's lifetime",
		"star.circle.fill",
		"Consistency",
		"Celebrates persistent behavioral awareness over time.",
		float64(input.TotalCheckIns), 30,
	)
	addBadge(
		"behavioral_pulse_100",
		"100th Behavioral Pulse",
		"Logged 100 total daily check-ins across the pet's lifetime",
		"chart.line.uptrend.xyaxis.circle.fill",
		"Consistency",
		"Monumental milestone of longitudinal behavioral wellness tracking.",
		float64(input.TotalCheckIns), 100,
	)
	reportProgress := 0.0
	if input.HasClinicalReport {
		reportProgress = 1.0
	}
	addBadge(
		"clinical_partner",
		"Clinical Care Partner",
		"Shared behavioral progress or exported clinical report with veterinary care team",
		"stethoscope",
		"Consistency",
		"Promotes Fear Free® collaboration between guardian and veterinary professionals.",
		reportProgress, 1.0,
	)

	return badges
}

