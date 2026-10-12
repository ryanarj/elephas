package handler

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"elephas/internal/domain"
	"elephas/internal/repository"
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

func TestCreatePet(t *testing.T) {
	t.Run("success with defaults applied", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		petRepo := repository.NewPetRepository(db)
		h := NewPetHandler(petRepo)
		mux := http.NewServeMux()
		mux.HandleFunc("POST /v1/pets", h.CreatePet)

		// CreateUser expectation
		mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO users`)).
			WillReturnResult(sqlmock.NewResult(1, 1))

		now := time.Now()
		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO pet_profiles`)).
			WithArgs("usr_99XBYZ000000000000000000", "Luna", domain.SpeciesDog, "Golden", nil, nil, nil, 50.0, true, 2, 0, sqlmock.AnyArg(), "").
			WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).
				AddRow("pet-uuid-1", now, now))

		body := `{"name": "Luna", "breed": "Golden", "weight_lbs": 50.0, "is_rescue": true}`
		req := httptest.NewRequest("POST", "/v1/pets", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("Expected status 201, got %d, body: %s", rec.Code, rec.Body.String())
		}

		var createdPet domain.PetProfile
		if err := json.NewDecoder(rec.Body).Decode(&createdPet); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}
		if createdPet.ID != "pet-uuid-1" || createdPet.Species != domain.SpeciesDog || createdPet.BaselineFAS != 2 {
			t.Errorf("Unexpected created pet: %+v", createdPet)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})

	t.Run("invalid JSON body", func(t *testing.T) {
		db, _, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		petRepo := repository.NewPetRepository(db)
		h := NewPetHandler(petRepo)

		req := httptest.NewRequest("POST", "/v1/pets", bytes.NewBufferString("invalid json body {"))
		rec := httptest.NewRecorder()

		h.CreatePet(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("Expected status 400, got %d", rec.Code)
		}
	})

	t.Run("DB error on create", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		petRepo := repository.NewPetRepository(db)
		h := NewPetHandler(petRepo)

		mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO users`)).
			WillReturnResult(sqlmock.NewResult(1, 1))

		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO pet_profiles`)).
			WillReturnError(errors.New("db insert failure"))

		body := `{"name": "Luna", "breed": "Golden", "weight_lbs": 50.0}`
		req := httptest.NewRequest("POST", "/v1/pets", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()

		h.CreatePet(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("Expected status 500, got %d", rec.Code)
		}
	})
}

func TestListPets(t *testing.T) {
	cols := []string{
		"id", "user_id", "name", "species", "breed", "birth_date", "adoption_date", "age",
		"weight_lbs", "is_rescue", "baseline_fas", "dunbar_bite_level",
		"known_behaviors", "notes", "created_at", "updated_at",
	}
	now := time.Now()

	t.Run("success with pets", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		petRepo := repository.NewPetRepository(db)
		h := NewPetHandler(petRepo)

		mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, user_id, name, species, breed`)).
			WithArgs("usr_99XBYZ000000000000000000").
			WillReturnRows(sqlmock.NewRows(cols).
				AddRow("pet-1", "usr_99XBYZ000000000000000000", "Luna", "Dog", "Lab", nil, nil, nil, 40.0, true, 2, 0, []byte("[]"), "", now, now))

		req := httptest.NewRequest("GET", "/v1/pets", nil)
		rec := httptest.NewRecorder()

		h.ListPets(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", rec.Code)
		}

		var resp map[string][]domain.PetProfile
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}
		if len(resp["pets"]) != 1 {
			t.Errorf("Expected 1 pet, got %d", len(resp["pets"]))
		}
	})

	t.Run("empty list fallback []", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		petRepo := repository.NewPetRepository(db)
		h := NewPetHandler(petRepo)

		mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, user_id, name, species, breed`)).
			WithArgs("usr_99XBYZ000000000000000000").
			WillReturnRows(sqlmock.NewRows(cols))

		req := httptest.NewRequest("GET", "/v1/pets", nil)
		rec := httptest.NewRecorder()

		h.ListPets(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", rec.Code)
		}

		var resp map[string][]domain.PetProfile
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}
		if resp["pets"] == nil || len(resp["pets"]) != 0 {
			t.Errorf("Expected empty array, got %v", resp["pets"])
		}
	})

	t.Run("db failure", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		petRepo := repository.NewPetRepository(db)
		h := NewPetHandler(petRepo)

		mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, user_id, name, species, breed`)).
			WillReturnError(errors.New("db error"))

		req := httptest.NewRequest("GET", "/v1/pets", nil)
		rec := httptest.NewRecorder()

		h.ListPets(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("Expected status 500, got %d", rec.Code)
		}
	})
}

func TestGetPet(t *testing.T) {
	cols := []string{
		"id", "user_id", "name", "species", "breed", "birth_date", "adoption_date", "age",
		"weight_lbs", "is_rescue", "baseline_fas", "dunbar_bite_level",
		"known_behaviors", "notes", "created_at", "updated_at",
	}
	now := time.Now()

	t.Run("success 200 with full fields", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		petRepo := repository.NewPetRepository(db)
		h := NewPetHandler(petRepo)
		mux := http.NewServeMux()
		mux.HandleFunc("GET /v1/pets/{pet_id}", h.GetPet)

		mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, user_id, name, species, breed`)).
			WithArgs("pet-123").
			WillReturnRows(sqlmock.NewRows(cols).
				AddRow("pet-123", "usr_1", "Luna", "Dog", "Retriever", "2020-01-01", nil, 4, 45.0, true, 2, 0, []byte("[]"), "Notes", now, now))

		req := httptest.NewRequest("GET", "/v1/pets/pet-123", nil)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", rec.Code)
		}

		var pet domain.PetProfile
		if err := json.NewDecoder(rec.Body).Decode(&pet); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}
		if pet.ID != "pet-123" || pet.Name != "Luna" {
			t.Errorf("Unexpected pet: %+v", pet)
		}
	})

	t.Run("missing ID 400", func(t *testing.T) {
		db, _, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		petRepo := repository.NewPetRepository(db)
		h := NewPetHandler(petRepo)

		// Calling handler directly without pet_id path value
		req := httptest.NewRequest("GET", "/v1/pets/", nil)
		rec := httptest.NewRecorder()

		h.GetPet(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("Expected status 400, got %d", rec.Code)
		}
	})

	t.Run("not found 404", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		petRepo := repository.NewPetRepository(db)
		h := NewPetHandler(petRepo)
		mux := http.NewServeMux()
		mux.HandleFunc("GET /v1/pets/{pet_id}", h.GetPet)

		mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, user_id, name, species, breed`)).
			WithArgs("pet-unknown").
			WillReturnError(sql.ErrNoRows)

		req := httptest.NewRequest("GET", "/v1/pets/pet-unknown", nil)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("Expected status 404, got %d", rec.Code)
		}
	})
}

func TestDeletePetHandler(t *testing.T) {
	t.Run("success 204 No Content", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		petRepo := repository.NewPetRepository(db)
		h := NewPetHandler(petRepo)
		mux := http.NewServeMux()
		mux.HandleFunc("DELETE /v1/pets/{pet_id}", h.DeletePet)

		mock.ExpectExec(regexp.QuoteMeta(`DELETE FROM pet_profiles WHERE id = $1`)).
			WithArgs("pet-123").
			WillReturnResult(sqlmock.NewResult(1, 1))

		req := httptest.NewRequest("DELETE", "/v1/pets/pet-123", nil)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusNoContent {
			t.Fatalf("Expected status 204, got %d", rec.Code)
		}
	})

	t.Run("missing ID 400", func(t *testing.T) {
		db, _, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		petRepo := repository.NewPetRepository(db)
		h := NewPetHandler(petRepo)

		req := httptest.NewRequest("DELETE", "/v1/pets/", nil)
		rec := httptest.NewRecorder()

		h.DeletePet(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("Expected status 400, got %d", rec.Code)
		}
	})

	t.Run("DB failure 500", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		petRepo := repository.NewPetRepository(db)
		h := NewPetHandler(petRepo)
		mux := http.NewServeMux()
		mux.HandleFunc("DELETE /v1/pets/{pet_id}", h.DeletePet)

		mock.ExpectExec(regexp.QuoteMeta(`DELETE FROM pet_profiles WHERE id = $1`)).
			WithArgs("pet-123").
			WillReturnError(errors.New("db delete error"))

		req := httptest.NewRequest("DELETE", "/v1/pets/pet-123", nil)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("Expected status 500, got %d", rec.Code)
		}
	})
}

func TestUpdatePetHandler(t *testing.T) {
	t.Run("success 200 OK", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		petRepo := repository.NewPetRepository(db)
		h := NewPetHandler(petRepo)
		mux := http.NewServeMux()
		mux.HandleFunc("PUT /v1/pets/{pet_id}", h.UpdatePet)

		now := time.Now()
		mock.ExpectQuery(regexp.QuoteMeta(`UPDATE pet_profiles SET`)).
			WithArgs(
				"Luna Updated", domain.SpeciesDog, "Golden", nil, nil, nil,
				55.0, true, 3, 1, sqlmock.AnyArg(), "Updated notes",
				"pet-123", "usr_99XBYZ000000000000000000",
			).
			WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).
				AddRow("pet-123", now, now))

		body := `{"name": "Luna Updated", "breed": "Golden", "weight_lbs": 55.0, "is_rescue": true, "baseline_fas": 3, "dunbar_bite_level": 1, "notes": "Updated notes"}`
		req := httptest.NewRequest("PUT", "/v1/pets/pet-123", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d, body: %s", rec.Code, rec.Body.String())
		}

		var pet domain.PetProfile
		if err := json.NewDecoder(rec.Body).Decode(&pet); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}
		if pet.ID != "pet-123" || pet.Name != "Luna Updated" {
			t.Errorf("Unexpected updated pet: %+v", pet)
		}
	})

	t.Run("not found 404", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		petRepo := repository.NewPetRepository(db)
		h := NewPetHandler(petRepo)
		mux := http.NewServeMux()
		mux.HandleFunc("PUT /v1/pets/{pet_id}", h.UpdatePet)

		mock.ExpectQuery(regexp.QuoteMeta(`UPDATE pet_profiles SET`)).
			WillReturnError(sql.ErrNoRows)

		body := `{"name": "Ghost", "breed": "Unknown", "weight_lbs": 10.0}`
		req := httptest.NewRequest("PUT", "/v1/pets/non-existent", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("Expected status 404, got %d", rec.Code)
		}
	})
}
