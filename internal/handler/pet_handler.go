package handler

import (
	"encoding/json"
	"net/http"

	"elephas/internal/domain"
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
	userID := middleware.GetUserID(r)

	// Ensure user exists
	_ = h.petRepo.CreateUser(&domain.User{UserID: userID, Email: userID + "@elephas.app"})

	var pet domain.PetProfile
	if err := json.NewDecoder(r.Body).Decode(&pet); err != nil {
		RespondError(w, http.StatusBadRequest, "Invalid JSON body")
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
		RespondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	RespondJSON(w, http.StatusCreated, pet)
}

func (h *PetHandler) ListPets(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)

	pets, err := h.petRepo.ListPetsByUser(userID)
	if err != nil {
		RespondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if pets == nil {
		pets = []domain.PetProfile{}
	}

	RespondJSON(w, http.StatusOK, map[string]interface{}{
		"pets": pets,
	})
}

func (h *PetHandler) GetPet(w http.ResponseWriter, r *http.Request) {
	petID := r.PathValue("pet_id")
	if petID == "" {
		RespondError(w, http.StatusBadRequest, "Missing pet_id")
		return
	}

	pet, err := h.petRepo.GetPetByID(petID)
	if err != nil {
		RespondError(w, http.StatusNotFound, "Pet not found")
		return
	}

	RespondJSON(w, http.StatusOK, pet)
}

func (h *PetHandler) DeletePet(w http.ResponseWriter, r *http.Request) {
	petID := r.PathValue("pet_id")
	if petID == "" {
		RespondError(w, http.StatusBadRequest, "Missing pet_id")
		return
	}

	if err := h.petRepo.DeletePet(petID); err != nil {
		RespondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
