package handler

import (
	"encoding/json"
	"net/http"
	"time"

	"elephas/internal/domain"
	"elephas/internal/logger"
	"elephas/internal/repository"
)

type LifetimeHandler struct {
	petRepo      *repository.PetRepository
	lifetimeRepo *repository.LifetimeRepository
	checkInRepo  *repository.CheckInRepository
}

func NewLifetimeHandler(
	petRepo *repository.PetRepository,
	lifetimeRepo *repository.LifetimeRepository,
	checkInRepo *repository.CheckInRepository,
) *LifetimeHandler {
	return &LifetimeHandler{
		petRepo:      petRepo,
		lifetimeRepo: lifetimeRepo,
		checkInRepo:  checkInRepo,
	}
}

// GetLifetimeSummary returns the comprehensive lifetime behavioral overview for a pet.
func (h *LifetimeHandler) GetLifetimeSummary(w http.ResponseWriter, r *http.Request) {
	l := logger.FromContext(r.Context())
	petID := r.PathValue("pet_id")
	if petID == "" {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Missing pet_id", nil)
		return
	}

	pet, err := h.petRepo.GetPetByID(petID)
	if err != nil {
		RespondErrorWithLog(r, w, http.StatusNotFound, "Pet not found", err)
		return
	}

	now := time.Now()

	// Parse birthDate
	var birthDate time.Time
	if pet.BirthDate != nil && *pet.BirthDate != "" {
		if parsed, err := time.Parse("2006-01-02", *pet.BirthDate); err == nil {
			birthDate = parsed
		}
	}
	if birthDate.IsZero() {
		birthDate = pet.CreatedAt
	}

	lifeStage := domain.CalculateLifeStage(birthDate, pet.Species, pet.WeightLbs, now)
	humanAge := domain.CalculateHumanAge(birthDate, pet.Species, pet.WeightLbs, now)

	// Rescue Journey
	var rescueJourney *domain.RescueJourneyInfo
	if pet.IsRescue {
		earliestDate, _ := h.lifetimeRepo.GetEarliestActivityDate(petID)
		effectiveDate := earliestDate
		if pet.AdoptionDate != nil && *pet.AdoptionDate != "" {
			if parsed, err := time.Parse("2006-01-02", *pet.AdoptionDate); err == nil {
				effectiveDate = parsed
			}
		}
		if effectiveDate.IsZero() {
			effectiveDate = pet.CreatedAt
		}

		phaseNum, phaseTitle, daysIn, tips := domain.CalculateRescuePhase(effectiveDate, now)
		rescueJourney = &domain.RescueJourneyInfo{
			IsRescue:              true,
			AdoptionDate:          pet.AdoptionDate,
			EffectiveAdoptionDate: effectiveDate.Format(time.RFC3339),
			PhaseNumber:           phaseNum,
			PhaseTitle:            phaseTitle,
			DaysIn:                daysIn,
			GuidanceTips:          tips,
		}
	}

	// Harmony (Bond XP)
	totalXP, err := h.lifetimeRepo.GetTotalHarmonyXP(petID)
	if err != nil {
		totalXP = 0
	}
	harmony := domain.CalculateHarmonyProgress(totalXP)

	// Trajectory & Stats
	trajectory, _, err := h.lifetimeRepo.GetLifetimeStats(petID)
	if err != nil {
		l.Warn("Failed to compute lifetime stats", "error", err)
	}

	// Celebrations
	todayMonthDay := now.Format("01-02")
	isBirthday := false
	if pet.BirthDate != nil && len(*pet.BirthDate) >= 10 {
		isBirthday = (*pet.BirthDate)[5:10] == todayMonthDay
	}
	isGotchaDay := false
	if pet.AdoptionDate != nil && len(*pet.AdoptionDate) >= 10 {
		isGotchaDay = (*pet.AdoptionDate)[5:10] == todayMonthDay
	}

	celebrations := domain.CelebrationsInfo{
		IsBirthdayToday:  isBirthday,
		IsGotchaDayToday: isGotchaDay,
		BirthDate:        pet.BirthDate,
		AdoptionDate:     pet.AdoptionDate,
	}

	resp := domain.LifetimeSummaryResponse{
		LifeStage:          lifeStage,
		HumanAgeEquivalent: humanAge,
		RescueJourney:      rescueJourney,
		Harmony:            harmony,
		Trajectory:         trajectory,
		Celebrations:       celebrations,
	}

	RespondJSON(w, http.StatusOK, resp)
}

// GetLifetimeBadges evaluates and returns the full set of 16 milestone badges for a pet.
func (h *LifetimeHandler) GetLifetimeBadges(w http.ResponseWriter, r *http.Request) {
	l := logger.FromContext(r.Context())
	petID := r.PathValue("pet_id")
	if petID == "" {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Missing pet_id", nil)
		return
	}

	pet, err := h.petRepo.GetPetByID(petID)
	if err != nil {
		RespondErrorWithLog(r, w, http.StatusNotFound, "Pet not found", err)
		return
	}

	now := time.Now()

	// Parse birth date
	var birthDate time.Time
	if pet.BirthDate != nil && *pet.BirthDate != "" {
		if parsed, err := time.Parse("2006-01-02", *pet.BirthDate); err == nil {
			birthDate = parsed
		}
	}
	if birthDate.IsZero() {
		birthDate = pet.CreatedAt
	}

	stage := domain.CalculateLifeStage(birthDate, pet.Species, pet.WeightLbs, now)

	_, badgeInput, err := h.lifetimeRepo.GetLifetimeStats(petID)
	if err != nil {
		l.Warn("Failed to get lifetime stats for badges", "error", err)
	}

	badgeInput.LifeStageCode = stage.Code
	badgeInput.IsRescue = pet.IsRescue

	if pet.IsRescue {
		earliestDate, _ := h.lifetimeRepo.GetEarliestActivityDate(petID)
		effectiveDate := earliestDate
		if pet.AdoptionDate != nil && *pet.AdoptionDate != "" {
			if parsed, err := time.Parse("2006-01-02", *pet.AdoptionDate); err == nil {
				effectiveDate = parsed
			}
		}
		if !effectiveDate.IsZero() {
			badgeInput.DaysSinceAdoption = int(now.Sub(effectiveDate).Hours() / 24.0)
		}
	}

	// Fetch streak
	dates, _ := h.checkInRepo.GetCheckInDatesDescendingContext(r.Context(), petID)
	badgeInput.ConsecutiveCheckins = domain.CalculateStreak(dates, now)

	// Fetch unlocked badges from DB
	unlockedMap, err := h.lifetimeRepo.GetUnlockedBadges(petID)
	if err != nil {
		unlockedMap = make(map[string]time.Time)
	}

	evaluatedBadges := domain.EvaluateBadges(badgeInput, unlockedMap)

	// Auto-persist newly unlocked badges
	for _, b := range evaluatedBadges {
		if b.IsUnlocked {
			if _, exists := unlockedMap[b.ID]; !exists {
				unlockedAt := now
				if b.UnlockedAt != nil {
					unlockedAt = *b.UnlockedAt
				}
				_ = h.lifetimeRepo.UnlockBadge(petID, b.ID, b.Category, unlockedAt, nil)
			}
		}
	}

	resp := domain.LifetimeBadgesResponse{
		PetID:  petID,
		Badges: evaluatedBadges,
	}

	RespondJSON(w, http.StatusOK, resp)
}

// UnlockBadge records an offline or explicit badge unlock event.
func (h *LifetimeHandler) UnlockBadge(w http.ResponseWriter, r *http.Request) {
	petID := r.PathValue("pet_id")
	badgeID := r.PathValue("badge_id")
	if petID == "" || badgeID == "" {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Missing pet_id or badge_id", nil)
		return
	}

	var req domain.UnlockBadgeRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}

	unlockedAt := time.Now()
	if req.UnlockedAt != nil && !req.UnlockedAt.IsZero() {
		unlockedAt = *req.UnlockedAt
	}

	category := req.Category
	if category == "" {
		category = "Milestone"
	}

	if err := h.lifetimeRepo.UnlockBadge(petID, badgeID, category, unlockedAt, req.Metadata); err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, "Failed to unlock badge", err)
		return
	}

	resp := domain.UnlockBadgeResponse{
		Status:  "unlocked",
		BadgeID: badgeID,
		Badge: domain.LifetimeBadgeDTO{
			ID:         badgeID,
			Category:   category,
			IsUnlocked: true,
			UnlockedAt: &unlockedAt,
			Progress:   1.0,
		},
	}

	RespondJSON(w, http.StatusOK, resp)
}

// GetLifetimeTimeline returns chronological milestones with stage annotations.
func (h *LifetimeHandler) GetLifetimeTimeline(w http.ResponseWriter, r *http.Request) {
	petID := r.PathValue("pet_id")
	if petID == "" {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Missing pet_id", nil)
		return
	}

	pet, err := h.petRepo.GetPetByID(petID)
	if err != nil {
		RespondErrorWithLog(r, w, http.StatusNotFound, "Pet not found", err)
		return
	}

	var birthDate time.Time
	if pet.BirthDate != nil && *pet.BirthDate != "" {
		if parsed, err := time.Parse("2006-01-02", *pet.BirthDate); err == nil {
			birthDate = parsed
		}
	}
	if birthDate.IsZero() {
		birthDate = pet.CreatedAt
	}

	events, err := h.lifetimeRepo.GetLifetimeTimeline(petID)
	if err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, "Failed to retrieve lifetime timeline", err)
		return
	}

	// Annotate each event with historical life stage
	for i := range events {
		stage := domain.CalculateLifeStage(birthDate, pet.Species, pet.WeightLbs, events[i].Timestamp)
		events[i].LifeStage = stage.Code
	}

	if events == nil {
		events = []domain.LifetimeTimelineEvent{}
	}

	resp := domain.LifetimeTimelineResponse{
		PetID:    petID,
		Timeline: events,
	}

	RespondJSON(w, http.StatusOK, resp)
}
