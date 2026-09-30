package handler

import (
	"encoding/json"
	"net/http"
	"time"

	"elephas/internal/domain"
	"elephas/internal/logger"
	"elephas/internal/repository"
)

type CheckInHandler struct {
	checkInRepo *repository.CheckInRepository
}

func NewCheckInHandler(checkInRepo *repository.CheckInRepository) *CheckInHandler {
	return &CheckInHandler{checkInRepo: checkInRepo}
}

func (h *CheckInHandler) PostCheckIn(w http.ResponseWriter, r *http.Request) {
	l := logger.FromContext(r.Context())

	var ci domain.DailyCheckIn
	if err := json.NewDecoder(r.Body).Decode(&ci); err != nil {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Invalid JSON body", err)
		return
	}

	if ci.PetID == "" {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Missing petId", nil)
		return
	}

	if ci.CheckInDate == "" {
		ci.CheckInDate = time.Now().Format("2006-01-02")
	}

	if err := h.checkInRepo.UpsertCheckIn(&ci); err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, err.Error(), err)
		return
	}

	l.Info("Daily check-in recorded",
		"pet_id", ci.PetID,
		"check_in_date", ci.CheckInDate,
		"fas_score", ci.FASScore,
		"exercise_minutes", ci.ExerciseMinutes,
		"mental_enrichment_minutes", ci.MentalEnrichmentMinutes,
		"sleep_quality", ci.SleepQuality,
	)

	RespondJSON(w, http.StatusCreated, ci)
}
