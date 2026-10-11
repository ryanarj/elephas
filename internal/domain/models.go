package domain

import (
	"time"
)

// Species Type Enum
type Species string

const (
	SpeciesDog Species = "Dog"
	SpeciesCat Species = "Cat"
)

// Sleep Quality Enum
type SleepQuality string

const (
	SleepQualityPoor   SleepQuality = "Poor"
	SleepQualityNormal SleepQuality = "Normal"
	SleepQualityGreat  SleepQuality = "Great"
)

// Trigger Category Enum
type TriggerCategory string

const (
	CategoryAuditory      TriggerCategory = "Auditory"
	CategoryVisual        TriggerCategory = "Visual"
	CategoryTactile       TriggerCategory = "Tactile"
	CategoryResource      TriggerCategory = "Resource"
	CategoryEnvironmental TriggerCategory = "Environmental"
)

// Training Tool Type Enum
type TrainingTool string

const (
	ToolDeparture            TrainingTool = "departure"
	ToolSoundDesensitization TrainingTool = "soundDesensitization"
	ToolClicker              TrainingTool = "clicker"
	ToolCarrier              TrainingTool = "carrier"
)

// Session Outcome Enum
type SessionOutcome string

const (
	OutcomeCalm       SessionOutcome = "calm"
	OutcomeAlert      SessionOutcome = "alert"
	OutcomeDistressed SessionOutcome = "distressed"
)

// User Role Enum
type UserRole string

const (
	RoleUser      UserRole = "user"
	RoleAssistant UserRole = "assistant"
	RoleSystem    UserRole = "system"
)

// Memory Type Enum
type MemoryType string

const (
	MemoryFact             MemoryType = "FACT"
	MemoryPreference       MemoryType = "PREFERENCE"
	MemoryGoal             MemoryType = "GOAL"
	MemoryBehavior         MemoryType = "BEHAVIOR"
	MemoryConstraint       MemoryType = "CONSTRAINT"
	MemoryTemporaryContext MemoryType = "TEMPORARY_CONTEXT"
)

// Memory Status Enum
type MemoryStatus string

const (
	MemoryStatusActive     MemoryStatus = "ACTIVE"
	MemoryStatusSuperseded MemoryStatus = "SUPERSEDED"
	MemoryStatusArchived   MemoryStatus = "ARCHIVED"
)

// Conversation Status Enum
type ConversationStatus string

const (
	ConversationStatusActive   ConversationStatus = "ACTIVE"
	ConversationStatusArchived ConversationStatus = "ARCHIVED"
	ConversationStatusDeleted  ConversationStatus = "DELETED"
)

// Identity represents the validated claims extracted from an authentication token.
// It is completely decoupled from whether the token was minted locally or by an external IdP.
type Identity struct {
	UserID        string                 `json:"user_id"`
	Email         string                 `json:"email"`
	DisplayName   string                 `json:"display_name,omitempty"`
	AuthProvider  string                 `json:"auth_provider,omitempty"`
	EmailVerified bool                   `json:"email_verified"`
	Roles         []string               `json:"roles,omitempty"`
	RawClaims     map[string]interface{} `json:"-"`
}

// Handler Experience Enum
type HandlerExperience string

const (
	HandlerFirstTime         HandlerExperience = "first_time"
	HandlerIntermediate      HandlerExperience = "intermediate"
	HandlerRescueExperienced HandlerExperience = "rescue_experienced"
	HandlerProfessional      HandlerExperience = "professional"
)

// Household Environment Enum
type HouseholdEnvironment string

const (
	EnvQuietSuburban      HouseholdEnvironment = "quiet_suburban"
	EnvBusyUrbanApartment HouseholdEnvironment = "busy_urban_apartment"
	EnvHomeWithKids       HouseholdEnvironment = "home_with_kids"
	EnvMultiPetHome       HouseholdEnvironment = "multi_pet_home"
	EnvRuralFarm          HouseholdEnvironment = "rural_farm"
)

// User Model
type User struct {
	UserID            string            `json:"user_id"`
	Email             string            `json:"email"`
	DisplayName       string            `json:"display_name,omitempty"`
	AuthProvider      string            `json:"auth_provider,omitempty"`
	EmailVerified     bool              `json:"email_verified"`
	IsActive          bool              `json:"is_active"`
	HandlerExperience HandlerExperience `json:"handler_experience,omitempty"`
	AppAccountToken   string            `json:"app_account_token,omitempty"`
	Timezone          string            `json:"timezone,omitempty"`
	CreatedAt         time.Time         `json:"created_at"`
	UpdatedAt         time.Time         `json:"updated_at"`
}

// Pet Profile Model
type PetProfile struct {
	ID              string    `json:"pet_id"`
	UserID          string    `json:"user_id"`
	Name            string    `json:"name"`
	Species         Species   `json:"species"`
	Breed           string    `json:"breed"`
	BirthDate       *string   `json:"birth_date,omitempty"`
	AdoptionDate    *string   `json:"adoption_date,omitempty"`
	Age             *int      `json:"age,omitempty"`
	WeightLbs       float64   `json:"weight_lbs"`
	IsRescue        bool      `json:"is_rescue"`
	BaselineFAS     int       `json:"baseline_fas"`
	DunbarBiteLevel int       `json:"dunbar_bite_level"`
	KnownBehaviors  []string  `json:"known_behaviors"`
	Notes           string    `json:"notes,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// Behavior Trigger Model
type BehaviorTrigger struct {
	ID                      string          `json:"id"`
	PetID                   string          `json:"pet_id"`
	Name                    string          `json:"name"`
	Category                TriggerCategory `json:"category"`
	SeverityScore           int             `json:"severity_score"`
	ThresholdDistanceMeters *float64        `json:"threshold_distance_meters,omitempty"`
	Notes                   string          `json:"notes,omitempty"`
	CreatedAt               time.Time       `json:"created_at"`
}

// Daily Check-In Model
type DailyCheckIn struct {
	ID                      string       `json:"id"`
	PetID                   string       `json:"pet_id"`
	CheckInDate             string       `json:"check_in_date"` // YYYY-MM-DD
	FASScore                int          `json:"fas_score"`
	ExerciseMinutes         int          `json:"exercise_minutes"`
	MentalEnrichmentMinutes int          `json:"mental_enrichment_minutes"`
	SleepQuality            SleepQuality `json:"sleep_quality"`
	RawTags                 string       `json:"raw_tags,omitempty"`
	Notes                   string       `json:"notes,omitempty"`
	CreatedAt               time.Time    `json:"created_at"`
}

// Trigger Incident Model
type TriggerIncident struct {
	ID                   string    `json:"id"`
	PetID                string    `json:"pet_id"`
	IncidentTimestamp    time.Time `json:"incident_timestamp"`
	TriggerName          string    `json:"trigger_name"`
	ReactionSeverity     int       `json:"reaction_severity"`
	DistanceMeters       *float64  `json:"distance_meters,omitempty"`
	RecoveryMinutes      int       `json:"recovery_minutes"`
	DeescalationStrategy string    `json:"deescalation_strategy"`
	Notes                string    `json:"notes,omitempty"`
	CreatedAt            time.Time `json:"created_at"`
}

// Training Session Model
type TrainingSession struct {
	ID                    string         `json:"id"`
	PetID                 string         `json:"pet_id"`
	SessionTimestamp      time.Time      `json:"session_timestamp"`
	ToolType              TrainingTool   `json:"tool_type"`
	Title                 string         `json:"title"`
	TargetDurationSeconds int            `json:"target_duration_seconds"`
	ActualDurationSeconds int            `json:"actual_duration_seconds"`
	OutcomeRating         SessionOutcome `json:"outcome_rating"`
	SoundTriggerName      *string        `json:"sound_trigger_name,omitempty"`
	StartingVolume        *float64       `json:"starting_volume,omitempty"`
	EndingVolume          *float64       `json:"ending_volume,omitempty"`
	ClickCount            *int           `json:"click_count,omitempty"`
	TreatsCount           *int           `json:"treats_count,omitempty"`
	RawTags               string         `json:"raw_tags,omitempty"`
	Notes                 string         `json:"notes,omitempty"`
	CreatedAt             time.Time      `json:"created_at"`
}

// Pet Medication Model
type PetMedication struct {
	ID        string    `json:"id"`
	PetID     string    `json:"pet_id"`
	Name      string    `json:"name"`
	Dosage    string    `json:"dosage"`
	Frequency string    `json:"frequency"`
	Notes     string    `json:"notes,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// Conversation Model
type Conversation struct {
	ConversationID string             `json:"conversation_id"`
	UserID         string             `json:"user_id"`
	PetID          string             `json:"pet_id"`
	Title          string             `json:"title"`
	Summary        string             `json:"summary"`
	Status         ConversationStatus `json:"status"`
	CreatedAt      time.Time          `json:"created_at"`
	UpdatedAt      time.Time          `json:"updated_at"`
}

// Message Model
type Message struct {
	MessageID      string    `json:"message_id"`
	ConversationID string    `json:"conversation_id"`
	UserID         string    `json:"user_id"`
	PetID          string    `json:"pet_id"`
	Role           UserRole  `json:"role"`
	Content        string    `json:"content"`
	TokenCount     int       `json:"token_count"`
	SequenceNumber int       `json:"sequence_number"`
	CreatedAt      time.Time `json:"created_at"`
}

// Memory Model
type Memory struct {
	MemoryID             string       `json:"memory_id"`
	UserID               string       `json:"user_id"`
	PetID                string       `json:"pet_id"`
	Type                 MemoryType   `json:"type"`
	Value                string       `json:"value"`
	Status               MemoryStatus `json:"status"`
	Importance           float64      `json:"importance"`
	Confidence           float64      `json:"confidence"`
	SourceConversationID *string      `json:"source_conversation_id,omitempty"`
	SourceMessageID      *string      `json:"source_message_id,omitempty"`
	ExpiresAt            *time.Time   `json:"expires_at,omitempty"`
	CreatedAt            time.Time    `json:"created_at"`
	UpdatedAt            time.Time    `json:"updated_at"`
}

// --- API DTO / Response Formats ---

type MetricsSummary struct {
	CheckInStreakDays                 int     `json:"checkInStreakDays"`
	WeeklyAverageFAS                  float64 `json:"weeklyAverageFAS"`
	WeeklyEnrichmentMinutes           int     `json:"weeklyEnrichmentMinutes"`
	WeeklyIncidentCount               int     `json:"weeklyIncidentCount"`
	CalmSuccessRatePercentage         float64 `json:"calmSuccessRatePercentage"`
	ConsecutiveCalmDepartures         int     `json:"consecutiveCalmDepartures"`
	SuggestedDepartureDurationSeconds int     `json:"suggestedDepartureDurationSeconds"`
	IsHighRiskBiteHistory             bool    `json:"isHighRiskBiteHistory"`
	BaselineFAS                       int     `json:"baselineFAS"`
	DunbarBiteLevel                   int     `json:"dunbarBiteLevel"`
}

type MetricsSummaryResponse struct {
	PetID   string         `json:"petId"`
	PetName string         `json:"petName"`
	Metrics MetricsSummary `json:"metrics"`
}

type DailyCheckInPoint struct {
	Date                    string       `json:"date"`
	FASScore                int          `json:"fasScore"`
	ExerciseMinutes         int          `json:"exerciseMinutes"`
	MentalEnrichmentMinutes int          `json:"mentalEnrichmentMinutes"`
	SleepQuality            SleepQuality `json:"sleepQuality"`
}

type FASTrendSummary struct {
	AverageFAS     float64 `json:"averageFAS"`
	TrendDirection string  `json:"trendDirection"`
	TrendMessage   string  `json:"trendMessage"`
	TotalCheckIns  int     `json:"totalCheckIns"`
}

type FASTrendResponse struct {
	PetID         string              `json:"petId"`
	TimeframeDays int                 `json:"timeframeDays"`
	Summary       FASTrendSummary     `json:"summary"`
	DataPoints    []DailyCheckInPoint `json:"dataPoints"`
}

type TriggerFrequencyItem struct {
	TriggerName         string  `json:"triggerName"`
	Category            string  `json:"category"`
	IncidentCount       int     `json:"incidentCount"`
	AvgReactionSeverity float64 `json:"avgReactionSeverity"`
	AvgRecoveryMinutes  float64 `json:"avgRecoveryMinutes"`
}

type TriggerFrequencyResponse struct {
	PetID                string                 `json:"petId"`
	TotalIncidentsLogged int                    `json:"totalIncidentsLogged"`
	TopTriggers          []TriggerFrequencyItem `json:"topTriggers"`
}

type TrainingSessionResponse struct {
	SessionID              string                 `json:"sessionId"`
	Status                 string                 `json:"status"`
	UpdatedAdaptiveMetrics AdaptiveMetricsUpdated `json:"updatedAdaptiveMetrics"`
}

type AdaptiveMetricsUpdated struct {
	ConsecutiveCalmDepartures    int `json:"consecutiveCalmDepartures"`
	NextSuggestedDurationSeconds int `json:"nextSuggestedDurationSeconds"`
}

// --- Household Dynamics & Care Team Models ---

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
	ID              string    `json:"id"`
	UserID          string    `json:"user_id"`
	Name            string    `json:"name"`
	Role            string    `json:"role"`
	Phone           string    `json:"phone,omitempty"`
	Email           string    `json:"email,omitempty"`
	CanLogIncidents bool      `json:"can_log_incidents"`
	CreatedAt       time.Time `json:"created_at"`
}

type AggregateHouseholdStats struct {
	UserID                   string `json:"user_id"`
	TotalPetsEnrolled        int    `json:"total_pets_enrolled"`
	CurrentCheckInStreakDays int    `json:"current_checkin_streak_days"`
	TotalTrainingSessions    int    `json:"total_training_sessions"`
	TotalBadgesUnlocked      int    `json:"total_badges_unlocked"`
}
