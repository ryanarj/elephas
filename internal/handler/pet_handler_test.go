package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"elephas/internal/domain"
)

func TestPetProfileDecoding(t *testing.T) {
	petJSON := `{
		"pet_id": "103C8776-7B41-4ECB-A3E4-FC032EB1D743",
		"name": "Luna",
		"species": "Dog",
		"breed": "Golden Retriever",
		"weight_lbs": 45.0,
		"is_rescue": true,
		"baseline_fas": 2,
		"dunbar_bite_level": 0
	}`

	var pet domain.PetProfile
	if err := json.NewDecoder(bytes.NewBufferString(petJSON)).Decode(&pet); err != nil {
		t.Fatalf("Failed to decode pet JSON: %v", err)
	}

	if pet.ID != "103C8776-7B41-4ECB-A3E4-FC032EB1D743" {
		t.Errorf("Expected pet.ID to be '103C8776-7B41-4ECB-A3E4-FC032EB1D743', got '%s'", pet.ID)
	}
}

func TestCheckInPayloadDecoding(t *testing.T) {
	checkInJSON := `{
		"pet_id": "103C8776-7B41-4ECB-A3E4-FC032EB1D743",
		"check_in_date": "2026-09-27",
		"fas_score": 2,
		"exercise_minutes": 30,
		"mental_enrichment_minutes": 15,
		"sleep_quality": "Normal"
	}`

	var ci domain.DailyCheckIn
	if err := json.NewDecoder(bytes.NewBufferString(checkInJSON)).Decode(&ci); err != nil {
		t.Fatalf("Failed to decode check-in JSON: %v", err)
	}

	if ci.PetID != "103C8776-7B41-4ECB-A3E4-FC032EB1D743" {
		t.Errorf("Expected ci.PetID to be '103C8776-7B41-4ECB-A3E4-FC032EB1D743', got '%s'", ci.PetID)
	}
}

func TestPetEndpointRouteHandling(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/pets/{pet_id}", func(w http.ResponseWriter, r *http.Request) {
		petID := r.PathValue("pet_id")
		if petID != "103C8776-7B41-4ECB-A3E4-FC032EB1D743" {
			RespondError(w, http.StatusNotFound, "Pet not found")
			return
		}
		RespondJSON(w, http.StatusOK, domain.PetProfile{ID: petID, Name: "Luna"})
	})

	req := httptest.NewRequest("GET", "/v1/pets/103C8776-7B41-4ECB-A3E4-FC032EB1D743", nil)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Expected HTTP 200, got %d", rec.Code)
	}
}
