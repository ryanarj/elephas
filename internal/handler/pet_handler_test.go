package handler

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"elephas/internal/domain"
	"elephas/internal/middleware"
	"elephas/internal/repository"
	"elephas/internal/subscription"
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

func TestCreatePet_MaxPetsCapacityByTier(t *testing.T) {
	petCols := []string{
		"id", "user_id", "name", "species", "breed", "birth_date", "adoption_date", "age",
		"weight_lbs", "is_rescue", "baseline_fas", "dunbar_bite_level",
		"known_behaviors", "notes", "created_at", "updated_at",
	}

	cases := []struct {
		name         string
		tier         string
		maxPets      int
		existingPets int
		incomingID   string
		wantStatus   int
	}{
		{
			name:         "Essentials (free) 1st pet allowed (0/1)",
			tier:         domain.TierFree,
			maxPets:      1,
			existingPets: 0,
			wantStatus:   http.StatusCreated,
		},
		{
			name:         "Essentials (free) 2nd pet blocked with 402 capacity_exceeded (1/1)",
			tier:         domain.TierFree,
			maxPets:      1,
			existingPets: 1,
			wantStatus:   http.StatusPaymentRequired,
		},
		{
			name:         "Calm (tier1) 1st pet allowed (0/1)",
			tier:         domain.TierCalm,
			maxPets:      1,
			existingPets: 0,
			wantStatus:   http.StatusCreated,
		},
		{
			name:         "Calm (tier1) 2nd pet blocked with 402 capacity_exceeded (1/1, requires Thrive)",
			tier:         domain.TierCalm,
			maxPets:      1,
			existingPets: 1,
			wantStatus:   http.StatusPaymentRequired,
		},
		{
			name:         "Thrive (tier2) 10th pet allowed (9/10)",
			tier:         domain.TierThrive,
			maxPets:      10,
			existingPets: 9,
			wantStatus:   http.StatusCreated,
		},
		{
			name:         "Thrive (tier2) 11th pet blocked with 402 capacity_exceeded (10/10)",
			tier:         domain.TierThrive,
			maxPets:      10,
			existingPets: 10,
			wantStatus:   http.StatusPaymentRequired,
		},
		{
			name:         "Calm (tier1) re-syncing existing pet_id at capacity is allowed (1/1)",
			tier:         domain.TierCalm,
			maxPets:      1,
			existingPets: 1,
			incomingID:   "existing-pet-0",
			wantStatus:   http.StatusCreated,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("failed to open sqlmock: %v", err)
			}
			defer db.Close()

			now := time.Now()
			future := now.Add(30 * 24 * time.Hour)
			userID := "usr_pet_" + tc.tier

			petRepo := repository.NewPetRepository(db)
			subRepo := repository.NewSubscriptionRepository(db)
			catalogRepo := repository.NewTierCatalogRepository(db)
			usageRepo := repository.NewUsageCounterRepository(db)
			userRepo := repository.NewUserRepository(db)
			resolver := subscription.NewEntitlementResolver(subRepo, catalogRepo, usageRepo, userRepo)

			h := NewPetHandler(petRepo).WithEntitlementResolver(resolver)

			// 1. CreateUser
			mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO users`)).
				WillReturnResult(sqlmock.NewResult(1, 1))

			// 2. ResolveEntitlements
			subRows := sqlmock.NewRows([]string{
				"id", "user_id", "source", "tier", "product_id", "original_transaction_id",
				"status", "starts_at", "expires_at", "grace_period_expires_at", "cancelled_at",
				"comp_reason", "campaign_id", "environment", "created_at", "updated_at",
			})
			if tc.tier != domain.TierFree {
				subRows.AddRow("sub_1", userID, "appstore", tc.tier, domain.ProductTier1Monthly, "orig_1", "active", now, future, nil, nil, nil, nil, "Production", now, now)
			}
			mock.ExpectQuery("SELECT id::text, user_id, source, tier").
				WithArgs(userID).
				WillReturnRows(subRows)

			mock.ExpectQuery("SELECT tier_id, feature_key").
				WithArgs(tc.tier).
				WillReturnRows(sqlmock.NewRows([]string{
					"tier_id", "feature_key", "limit_kind", "limit_value", "window_type", "description", "created_at", "updated_at",
				}).AddRow(tc.tier, "max_pets", domain.LimitKindCapacity, tc.maxPets, "none", "", now, now))

			mock.ExpectQuery("SELECT timezone FROM users").
				WithArgs(userID).
				WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow("UTC"))

			mock.ExpectQuery("SELECT feature_key, SUM").
				WillReturnRows(sqlmock.NewRows([]string{"feature_key", "total"}))

			// 3. ListPetsByUser
			existingRows := sqlmock.NewRows(petCols)
			for i := 0; i < tc.existingPets; i++ {
				existingRows.AddRow(fmt.Sprintf("existing-pet-%d", i), userID, "Buddy", "Dog", "Mix", nil, nil, nil, 30.0, true, 2, 0, []byte("[]"), "", now, now)
			}
			mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, user_id, name, species, breed`)).
				WithArgs(userID).
				WillReturnRows(existingRows)

			if tc.wantStatus == http.StatusCreated {
				mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO pet_profiles`)).
					WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).
						AddRow("new-pet-uuid", now, now))
			}

			payload := map[string]any{
				"name":       "Biscuit",
				"breed":      "Beagle",
				"weight_lbs": 25.0,
			}
			if tc.incomingID != "" {
				payload["pet_id"] = tc.incomingID
			}
			bodyBytes, _ := json.Marshal(payload)

			req := httptest.NewRequest(http.MethodPost, "/v1/pets", bytes.NewReader(bodyBytes))
			req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
			rec := httptest.NewRecorder()

			h.CreatePet(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, tc.wantStatus, rec.Body.String())
			}

			if tc.wantStatus == http.StatusPaymentRequired {
				var errResp domain.PaymentRequiredError
				if err := json.NewDecoder(rec.Body).Decode(&errResp); err != nil {
					t.Fatalf("failed to decode 402 body: %v", err)
				}
				if errResp.Error.Code != domain.ErrCodeCapacityExceeded {
					t.Errorf("code = %q, want %q", errResp.Error.Code, domain.ErrCodeCapacityExceeded)
				}
				if errResp.Error.Feature != "max_pets" {
					t.Errorf("feature = %q, want max_pets", errResp.Error.Feature)
				}
				if errResp.Error.RequiredTier != domain.TierThrive {
					t.Errorf("required_tier = %q, want %q", errResp.Error.RequiredTier, domain.TierThrive)
				}
				if errResp.Error.CurrentTier != tc.tier {
					t.Errorf("current_tier = %q, want %q", errResp.Error.CurrentTier, tc.tier)
				}
				if errResp.Error.Capacity == nil || errResp.Error.Capacity.Max != tc.maxPets || errResp.Error.Capacity.Current != tc.existingPets {
					t.Errorf("capacity = %+v, want Max=%d Current=%d", errResp.Error.Capacity, tc.maxPets, tc.existingPets)
				}
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unfulfilled expectations: %v", err)
			}
		})
	}
}
