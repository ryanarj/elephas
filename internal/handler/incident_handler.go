package handler

import (
	"encoding/json"
	"net/http"

	"elephas/internal/domain"
	"elephas/internal/repository"
)

type IncidentHandler struct {
	incidentRepo *repository.IncidentRepository
}

func NewIncidentHandler(incidentRepo *repository.IncidentRepository) *IncidentHandler {
	return &IncidentHandler{incidentRepo: incidentRepo}
}

func (h *IncidentHandler) PostIncident(w http.ResponseWriter, r *http.Request) {
	var inc domain.TriggerIncident
	if err := json.NewDecoder(r.Body).Decode(&inc); err != nil {
		RespondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}

	if inc.PetID == "" || inc.TriggerName == "" {
		RespondError(w, http.StatusBadRequest, "Missing petId or triggerName")
		return
	}

	if err := h.incidentRepo.CreateIncident(&inc); err != nil {
		RespondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	RespondJSON(w, http.StatusCreated, inc)
}
