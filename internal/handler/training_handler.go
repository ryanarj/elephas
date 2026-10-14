package handler

import (
	"encoding/json"
	"net/http"

	"elephas/internal/domain"
	"elephas/internal/logger"
	"elephas/internal/repository"
)

type TrainingHandler struct {
	trainingRepo *repository.TrainingRepository
}

func NewTrainingHandler(trainingRepo *repository.TrainingRepository) *TrainingHandler {
	return &TrainingHandler{trainingRepo: trainingRepo}
}

func (h *TrainingHandler) PostTrainingSession(w http.ResponseWriter, r *http.Request) {
	l := logger.FromContext(r.Context())

	var ts domain.TrainingSession
	if err := json.NewDecoder(r.Body).Decode(&ts); err != nil {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Invalid JSON body", err)
		return
	}

	if ts.PetID == "" {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Missing petId", nil)
		return
	}

	if err := h.trainingRepo.CreateTrainingSessionContext(r.Context(), &ts); err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, err.Error(), err)
		return
	}

	sessions, err := h.trainingRepo.GetSessionsByPetIDContext(r.Context(), ts.PetID)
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

	l.Info("Training session recorded",
		"session_id", ts.ID,
		"pet_id", ts.PetID,
		"tool_type", ts.ToolType,
		"outcome_rating", ts.OutcomeRating,
		"actual_duration_seconds", ts.ActualDurationSeconds,
		"target_duration_seconds", ts.TargetDurationSeconds,
		"consecutive_calm", consecutiveCalm,
		"next_suggested_duration_seconds", nextDuration,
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
