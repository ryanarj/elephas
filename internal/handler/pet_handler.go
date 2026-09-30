package handler

import (
	"encoding/json"
	"net/http"

	"elephas/internal/domain"
	"elephas/internal/logger"
	"elephas/internal/middleware"
	"elephas/internal/repository"
)

type PetHandler struct {
	petRepo *repository.PetRepository
}

func NewPetHandler(petRepo *repository.PetRepository) *PetHandler {
	return &PetHandler{petRepo: petRepo}
}

func (h *PetHandler) CreatePet(w http.ResponseWriter, r *http.Request) {
	l := logger.FromContext(r.Context())
	userID := middleware.GetUserID(r)

	// Ensure user exists
	_ = h.petRepo.CreateUser(&domain.User{UserID: userID, Email: userID + "@elephas.app"})

	var pet domain.PetProfile
	if err := json.NewDecoder(r.Body).Decode(&pet); err != nil {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Invalid JSON body", err)
		return
	}

	pet.UserID = userID
	if pet.Species == "" {
		pet.Species = domain.SpeciesDog
	}
	if pet.BaselineFAS == 0 {
		pet.BaselineFAS = 2
	}

	if err := h.petRepo.CreatePet(&pet); err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, err.Error(), err)
		return
	}

	l.Info("Pet profile created",
		"pet_id", pet.ID,
		"user_id", pet.UserID,
		"name", pet.Name,
		"species", pet.Species,
		"baseline_fas", pet.BaselineFAS,
	)

	RespondJSON(w, http.StatusCreated, pet)
}

func (h *PetHandler) ListPets(w http.ResponseWriter, r *http.Request) {
	l := logger.FromContext(r.Context())
	userID := middleware.GetUserID(r)

	pets, err := h.petRepo.ListPetsByUser(userID)
	if err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, err.Error(), err)
		return
	}

	if pets == nil {
		pets = []domain.PetProfile{}
	}

	l.Debug("Listed pets for user", "user_id", userID, "count", len(pets))

	RespondJSON(w, http.StatusOK, map[string]interface{}{
		"pets": pets,
	})
}

func (h *PetHandler) GetPet(w http.ResponseWriter, r *http.Request) {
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

	l.Debug("Retrieved pet profile", "pet_id", petID, "name", pet.Name)

	RespondJSON(w, http.StatusOK, pet)
}

func (h *PetHandler) DeletePet(w http.ResponseWriter, r *http.Request) {
	l := logger.FromContext(r.Context())
	petID := r.PathValue("pet_id")
	if petID == "" {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Missing pet_id", nil)
		return
	}

	if err := h.petRepo.DeletePet(petID); err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, err.Error(), err)
		return
	}

	l.Info("Pet profile deleted", "pet_id", petID)

	w.WriteHeader(http.StatusNoContent)
}
