package handler

import (
	"encoding/json"
	"net/http"

	"elephas/internal/domain"
	"elephas/internal/repository"
)

type TrainingHandler struct {
	trainingRepo *repository.TrainingRepository
}

func NewTrainingHandler(trainingRepo *repository.TrainingRepository) *TrainingHandler {
	return &TrainingHandler{trainingRepo: trainingRepo}
}

func (h *TrainingHandler) PostTrainingSession(w http.ResponseWriter, r *http.Request) {
	var ts domain.TrainingSession
	if err := json.NewDecoder(r.Body).Decode(&ts); err != nil {
		RespondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}

	if ts.PetID == "" {
		RespondError(w, http.StatusBadRequest, "Missing petId")
		return
	}

	if err := h.trainingRepo.CreateTrainingSession(&ts); err != nil {
		RespondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	sessions, err := h.trainingRepo.GetSessionsByPetID(ts.PetID)
	consecutiveCalm := 0
	if err == nil {
		consecutiveCalm = domain.CalculateConsecutiveCalmDepartures(sessions)
	}

	nextDuration := domain.CalculateAdaptiveDepartureDuration(
		ts.OutcomeRating,
		ts.ActualDurationSeconds,
		ts.TargetDurationSeconds,
		consecutiveCalm,
	)

	resp := domain.TrainingSessionResponse{
		SessionID: ts.ID,
		Status:    "success",
		UpdatedAdaptiveMetrics: domain.AdaptiveMetricsUpdated{
			ConsecutiveCalmDepartures:    consecutiveCalm,
			NextSuggestedDurationSeconds: nextDuration,
		},
	}

	RespondJSON(w, http.StatusCreated, resp)
}
