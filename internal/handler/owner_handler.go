package handler

import (
	"encoding/json"
	"net/http"
	"time"

	"elephas/internal/domain"
	"elephas/internal/logger"
	"elephas/internal/middleware"
	"elephas/internal/repository"
)

// OwnerHandler handles owner profiles, household dynamics, emergency contacts, and caregivers.
type OwnerHandler struct {
	userRepo      *repository.UserRepository
	householdRepo *repository.HouseholdRepository
}

// NewOwnerHandler constructs a new OwnerHandler.
func NewOwnerHandler(userRepo *repository.UserRepository, householdRepo *repository.HouseholdRepository) *OwnerHandler {
	return &OwnerHandler{
		userRepo:      userRepo,
		householdRepo: householdRepo,
	}
}

// UpdateProfileRequest defines parameters for updating owner profile details.
type UpdateProfileRequest struct {
	DisplayName       *string                   `json:"display_name,omitempty"`
	HandlerExperience *domain.HandlerExperience `json:"handler_experience,omitempty"`
	Timezone          *string                   `json:"timezone,omitempty"`
}

// GetProfile handles GET /v1/users/me/profile
func (h *OwnerHandler) GetProfile(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)
	l := logger.FromContext(r.Context())

	user, err := h.userRepo.GetUserByID(r.Context(), userID)
	if err != nil {
		l.Warn("User profile lookup failed", "user_id", userID, "error", err)
		RespondErrorWithLog(r, w, http.StatusNotFound, "User profile not found", err)
		return
	}

	RespondJSON(w, http.StatusOK, user)
}

// PatchProfile handles PATCH /v1/users/me/profile
func (h *OwnerHandler) PatchProfile(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)
	l := logger.FromContext(r.Context())

	var req UpdateProfileRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Invalid request body", err)
		return
	}

	if req.HandlerExperience != nil {
		switch *req.HandlerExperience {
		case domain.HandlerFirstTime, domain.HandlerIntermediate, domain.HandlerRescueExperienced, domain.HandlerProfessional:
			// valid
		default:
			RespondErrorWithLog(r, w, http.StatusBadRequest, "Invalid handler_experience value", nil)
			return
		}
	}

	if req.Timezone != nil {
		if *req.Timezone == "" {
			RespondErrorWithLog(r, w, http.StatusBadRequest, "Invalid timezone value", nil)
			return
		}
		if _, err := time.LoadLocation(*req.Timezone); err != nil {
			RespondErrorWithLog(r, w, http.StatusBadRequest, "Invalid IANA timezone value", err)
			return
		}
	}

	updated, err := h.userRepo.UpdateUserProfile(r.Context(), userID, req.DisplayName, req.HandlerExperience)
	if err != nil {
		l.Error("Failed to update user profile", "user_id", userID, "error", err)
		RespondErrorWithLog(r, w, http.StatusInternalServerError, "Failed to update user profile", err)
		return
	}

	if req.Timezone != nil {
		if err := h.userRepo.UpdateUserTimezone(r.Context(), userID, *req.Timezone); err != nil {
			l.Error("Failed to update user timezone", "user_id", userID, "error", err)
			RespondErrorWithLog(r, w, http.StatusInternalServerError, "Failed to update user timezone", err)
			return
		}
		updated.Timezone = *req.Timezone
	}

	RespondJSON(w, http.StatusOK, updated)
}

// GetHousehold handles GET /v1/users/me/household
func (h *OwnerHandler) GetHousehold(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)

	profile, err := h.householdRepo.GetHousehold(r.Context(), userID)
	if err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, "Failed to load household profile", err)
		return
	}

	RespondJSON(w, http.StatusOK, profile)
}

// PutHousehold handles PUT /v1/users/me/household
func (h *OwnerHandler) PutHousehold(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)

	var profile domain.HouseholdProfile
	if err := json.NewDecoder(r.Body).Decode(&profile); err != nil {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Invalid request body", err)
		return
	}

	profile.UserID = userID

	if profile.Environment != "" {
		switch profile.Environment {
		case domain.EnvQuietSuburban, domain.EnvBusyUrbanApartment, domain.EnvHomeWithKids, domain.EnvMultiPetHome, domain.EnvRuralFarm:
			// valid
		default:
			RespondErrorWithLog(r, w, http.StatusBadRequest, "Invalid household environment", nil)
			return
		}
	}

	if profile.NoiseLevelRating < 1 || profile.NoiseLevelRating > 5 {
		profile.NoiseLevelRating = 2
	}

	saved, err := h.householdRepo.UpsertHousehold(r.Context(), &profile)
	if err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, "Failed to save household profile", err)
		return
	}

	RespondJSON(w, http.StatusOK, saved)
}

// GetEmergencyContacts handles GET /v1/users/me/emergency-contacts
func (h *OwnerHandler) GetEmergencyContacts(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)

	contacts, err := h.householdRepo.GetEmergencyContacts(r.Context(), userID)
	if err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, "Failed to load emergency contacts", err)
		return
	}

	RespondJSON(w, http.StatusOK, contacts)
}

// PutEmergencyContacts handles PUT /v1/users/me/emergency-contacts
func (h *OwnerHandler) PutEmergencyContacts(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)

	var contacts domain.EmergencyContacts
	if err := json.NewDecoder(r.Body).Decode(&contacts); err != nil {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Invalid request body", err)
		return
	}

	contacts.UserID = userID

	saved, err := h.householdRepo.UpsertEmergencyContacts(r.Context(), &contacts)
	if err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, "Failed to save emergency contacts", err)
		return
	}

	RespondJSON(w, http.StatusOK, saved)
}

// ListCaregivers handles GET /v1/users/me/caregivers
func (h *OwnerHandler) ListCaregivers(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)

	list, err := h.householdRepo.ListCaregivers(r.Context(), userID)
	if err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, "Failed to list caregivers", err)
		return
	}

	RespondJSON(w, http.StatusOK, list)
}

// AddCaregiver handles POST /v1/users/me/caregivers
func (h *OwnerHandler) AddCaregiver(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)

	var caregiver domain.HouseholdCaregiver
	if err := json.NewDecoder(r.Body).Decode(&caregiver); err != nil {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Invalid request body", err)
		return
	}

	if caregiver.Name == "" || caregiver.Role == "" {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Name and role are required", nil)
		return
	}

	caregiver.UserID = userID

	saved, err := h.householdRepo.AddCaregiver(r.Context(), &caregiver)
	if err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, "Failed to add caregiver", err)
		return
	}

	RespondJSON(w, http.StatusCreated, saved)
}

// DeleteCaregiver handles DELETE /v1/users/me/caregivers/{caregiver_id}
func (h *OwnerHandler) DeleteCaregiver(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)
	caregiverID := r.PathValue("caregiver_id")

	if caregiverID == "" {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Missing caregiver_id", nil)
		return
	}

	err := h.householdRepo.DeleteCaregiver(r.Context(), userID, caregiverID)
	if err != nil {
		RespondErrorWithLog(r, w, http.StatusNotFound, "Caregiver not found", err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// GetAggregateStats handles GET /v1/users/me/aggregate-stats
func (h *OwnerHandler) GetAggregateStats(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)

	stats, err := h.householdRepo.GetAggregateStats(r.Context(), userID)
	if err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, "Failed to get aggregate stats", err)
		return
	}

	RespondJSON(w, http.StatusOK, stats)
}
