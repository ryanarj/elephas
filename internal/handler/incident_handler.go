package handler

import (
	"encoding/json"
	"net/http"

	"elephas/internal/domain"
	"elephas/internal/logger"
	"elephas/internal/repository"
)

type IncidentHandler struct {
	incidentRepo *repository.IncidentRepository
}

func NewIncidentHandler(incidentRepo *repository.IncidentRepository) *IncidentHandler {
	return &IncidentHandler{incidentRepo: incidentRepo}
}

func (h *IncidentHandler) PostIncident(w http.ResponseWriter, r *http.Request) {
	l := logger.FromContext(r.Context())

	var inc domain.TriggerIncident
	if err := json.NewDecoder(r.Body).Decode(&inc); err != nil {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Invalid JSON body", err)
		return
	}

	if inc.PetID == "" || inc.TriggerName == "" {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Missing petId or triggerName", nil)
		return
	}

	if err := h.incidentRepo.CreateIncidentContext(r.Context(), &inc); err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, err.Error(), err)
		return
	}

	l.Info("Trigger incident recorded",
		"incident_id", inc.ID,
		"pet_id", inc.PetID,
		"trigger_name", inc.TriggerName,
		"reaction_severity", inc.ReactionSeverity,
		"recovery_minutes", inc.RecoveryMinutes,
	)

	RespondJSON(w, http.StatusCreated, inc)
}
