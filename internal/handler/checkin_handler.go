package handler

import (
	"encoding/json"
	"net/http"
	"time"

	"elephas/internal/domain"
	"elephas/internal/logger"
	"elephas/internal/middleware"
	"elephas/internal/repository"
	"elephas/internal/subscription"
)

type CheckInHandler struct {
	checkInRepo *repository.CheckInRepository
	quotaSvc    *subscription.QuotaService
}

func NewCheckInHandler(checkInRepo *repository.CheckInRepository) *CheckInHandler {
	return &CheckInHandler{checkInRepo: checkInRepo}
}

func (h *CheckInHandler) WithQuotaService(quotaSvc *subscription.QuotaService) *CheckInHandler {
	h.quotaSvc = quotaSvc
	return h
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

	userID := middleware.GetUserID(r)
	if h.quotaSvc != nil && userID != "" {
		allowed, status, err := h.quotaSvc.ConsumeQuota(r.Context(), userID, "daily_check_ins", ci.PetID, 1)
		if err == nil && !allowed {
			middleware.Respond402(w, domain.PaymentRequiredDetail{
				Code:         domain.ErrCodeQuotaExceeded,
				Message:      "Daily check-in limit reached for Essentials tier. Upgrade to Calm for multiple check-ins.",
				Feature:      "daily_check_ins",
				RequiredTier: domain.TierCalm,
				CurrentTier:  domain.TierFree,
				Quota: &domain.QuotaStatusError{
					Allowed:  status.Allowed,
					Used:     status.Used,
					ResetsAt: status.ResetsAt,
				},
			})
			return
		}
	}

	if err := h.checkInRepo.UpsertCheckInContext(r.Context(), &ci); err != nil {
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
