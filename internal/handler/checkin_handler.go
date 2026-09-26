package handler

import (
	"encoding/json"
	"net/http"
	"time"

	"elephas/internal/domain"
	"elephas/internal/repository"
)

type CheckInHandler struct {
	checkInRepo *repository.CheckInRepository
}

func NewCheckInHandler(checkInRepo *repository.CheckInRepository) *CheckInHandler {
	return &CheckInHandler{checkInRepo: checkInRepo}
}

func (h *CheckInHandler) PostCheckIn(w http.ResponseWriter, r *http.Request) {
	var ci domain.DailyCheckIn
	if err := json.NewDecoder(r.Body).Decode(&ci); err != nil {
		RespondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}

	if ci.PetID == "" {
		RespondError(w, http.StatusBadRequest, "Missing petId")
		return
	}

	if ci.CheckInDate == "" {
		ci.CheckInDate = time.Now().Format("2006-01-02")
	}

	if err := h.checkInRepo.UpsertCheckIn(&ci); err != nil {
		RespondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	RespondJSON(w, http.StatusCreated, ci)
}
