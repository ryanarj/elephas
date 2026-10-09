package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"elephas/internal/domain"
	"elephas/internal/middleware"
	"elephas/internal/repository"

	"github.com/DATA-DOG/go-sqlmock"
)

func withUserContext(r *http.Request, userID string) *http.Request {
	ctx := context.WithValue(r.Context(), middleware.UserIDKey, userID)
	return r.WithContext(ctx)
}

func TestOwnerHandler_Profile(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	userRepo := repository.NewUserRepository(db)
	houseRepo := repository.NewHouseholdRepository(db)
	h := NewOwnerHandler(userRepo, houseRepo)
	userID := "usr_test_1"
	now := time.Now()

	t.Run("GET /v1/users/me/profile success", func(t *testing.T) {
		rows := sqlmock.NewRows([]string{
			"user_id", "email", "display_name", "auth_provider", "email_verified", "is_active", "handler_experience", "created_at", "updated_at",
		}).AddRow(
			userID, "sarah@example.com", "Sarah Connor", "apple", true, true, "rescue_experienced", now, now,
		)

		mock.ExpectQuery("SELECT user_id, email, display_name").
			WithArgs(userID).
			WillReturnRows(rows)

		req := httptest.NewRequest("GET", "/v1/users/me/profile", nil)
		req = withUserContext(req, userID)
		rec := httptest.NewRecorder()

		h.GetProfile(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", rec.Code)
		}

		var u domain.User
		if err := json.NewDecoder(rec.Body).Decode(&u); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}
		if u.DisplayName != "Sarah Connor" || u.HandlerExperience != domain.HandlerRescueExperienced {
			t.Errorf("Unexpected user: %+v", u)
		}
	})

	t.Run("PATCH /v1/users/me/profile success", func(t *testing.T) {
		newName := "Sarah Reese"
		newExp := domain.HandlerProfessional

		mock.ExpectExec("UPDATE users SET").
			WithArgs(&newName, string(newExp), userID).
			WillReturnResult(sqlmock.NewResult(1, 1))

		rows := sqlmock.NewRows([]string{
			"user_id", "email", "display_name", "auth_provider", "email_verified", "is_active", "handler_experience", "created_at", "updated_at",
		}).AddRow(
			userID, "sarah@example.com", newName, "apple", true, true, string(newExp), now, now,
		)

		mock.ExpectQuery("SELECT user_id, email, display_name").
			WithArgs(userID).
			WillReturnRows(rows)

		body := `{"display_name": "Sarah Reese", "handler_experience": "professional"}`
		req := httptest.NewRequest("PATCH", "/v1/users/me/profile", bytes.NewBufferString(body))
		req = withUserContext(req, userID)
		rec := httptest.NewRecorder()

		h.PatchProfile(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("PATCH /v1/users/me/profile invalid experience", func(t *testing.T) {
		body := `{"handler_experience": "invalid_level"}`
		req := httptest.NewRequest("PATCH", "/v1/users/me/profile", bytes.NewBufferString(body))
		req = withUserContext(req, userID)
		rec := httptest.NewRecorder()

		h.PatchProfile(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("Expected status 400, got %d", rec.Code)
		}
	})
}

func TestOwnerHandler_Household(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	userRepo := repository.NewUserRepository(db)
	houseRepo := repository.NewHouseholdRepository(db)
	h := NewOwnerHandler(userRepo, houseRepo)
	userID := "usr_house_handler"
	now := time.Now()

	t.Run("GET /v1/users/me/household success", func(t *testing.T) {
		rows := sqlmock.NewRows([]string{
			"user_id", "environment", "has_children", "yard_access", "noise_level_rating", "handling_rules", "created_at", "updated_at",
		}).AddRow(
			userID, "rural_farm", false, true, 1, "Stay within perimeter", now, now,
		)

		mock.ExpectQuery("SELECT user_id, environment, has_children").
			WithArgs(userID).
			WillReturnRows(rows)

		req := httptest.NewRequest("GET", "/v1/users/me/household", nil)
		req = withUserContext(req, userID)
		rec := httptest.NewRecorder()

		h.GetHousehold(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", rec.Code)
		}

		var profile domain.HouseholdProfile
		if err := json.NewDecoder(rec.Body).Decode(&profile); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}
		if profile.Environment != domain.EnvRuralFarm || !profile.YardAccess {
			t.Errorf("Unexpected profile: %+v", profile)
		}
	})

	t.Run("PUT /v1/users/me/household success", func(t *testing.T) {
		rows := sqlmock.NewRows([]string{
			"user_id", "environment", "has_children", "yard_access", "noise_level_rating", "handling_rules", "created_at", "updated_at",
		}).AddRow(
			userID, "busy_urban_apartment", true, false, 4, "No hallway barking", now, now,
		)

		mock.ExpectQuery("INSERT INTO user_households").
			WithArgs(
				userID, "busy_urban_apartment", true, false, 4, "No hallway barking",
			).
			WillReturnRows(rows)

		body := `{
			"environment": "busy_urban_apartment",
			"has_children": true,
			"yard_access": false,
			"noise_level_rating": 4,
			"handling_rules": "No hallway barking"
		}`
		req := httptest.NewRequest("PUT", "/v1/users/me/household", bytes.NewBufferString(body))
		req = withUserContext(req, userID)
		rec := httptest.NewRecorder()

		h.PutHousehold(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}

func TestOwnerHandler_EmergencyContacts(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	userRepo := repository.NewUserRepository(db)
	houseRepo := repository.NewHouseholdRepository(db)
	h := NewOwnerHandler(userRepo, houseRepo)
	userID := "usr_emg_handler"
	now := time.Now()

	t.Run("GET & PUT emergency contacts", func(t *testing.T) {
		rows := sqlmock.NewRows([]string{
			"user_id", "primary_clinic_name", "primary_clinic_phone", "primary_clinic_address",
			"emergency_hospital_name", "emergency_hospital_phone", "emergency_hospital_address",
			"assigned_specialist_name", "assigned_specialist_phone", "poison_control_phone",
			"created_at", "updated_at",
		}).AddRow(
			userID, "Downtown Vet", "555-0001", "100 Pine St",
			"Metro ER", "555-0911", "200 Metro Way",
			"Dr. Jane", "555-0002", "888-426-4435",
			now, now,
		)

		mock.ExpectQuery("INSERT INTO emergency_contacts").
			WithArgs(
				userID, "Downtown Vet", "555-0001", "100 Pine St",
				"Metro ER", "555-0911", "200 Metro Way",
				"Dr. Jane", "555-0002", "888-426-4435",
			).
			WillReturnRows(rows)

		body := `{
			"primary_clinic_name": "Downtown Vet",
			"primary_clinic_phone": "555-0001",
			"primary_clinic_address": "100 Pine St",
			"emergency_hospital_name": "Metro ER",
			"emergency_hospital_phone": "555-0911",
			"emergency_hospital_address": "200 Metro Way",
			"assigned_specialist_name": "Dr. Jane",
			"assigned_specialist_phone": "555-0002",
			"poison_control_phone": "888-426-4435"
		}`
		req := httptest.NewRequest("PUT", "/v1/users/me/emergency-contacts", bytes.NewBufferString(body))
		req = withUserContext(req, userID)
		rec := httptest.NewRecorder()

		h.PutEmergencyContacts(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d: %s", rec.Code, rec.Body.String())
		}
	})
}

func TestOwnerHandler_Caregivers(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	userRepo := repository.NewUserRepository(db)
	houseRepo := repository.NewHouseholdRepository(db)
	h := NewOwnerHandler(userRepo, houseRepo)
	userID := "usr_cg_handler"
	now := time.Now()

	t.Run("POST /v1/users/me/caregivers success", func(t *testing.T) {
		rows := sqlmock.NewRows([]string{
			"id", "user_id", "name", "role", "phone", "email", "can_log_incidents", "created_at",
		}).AddRow(
			"cg-new-1", userID, "Jordan", "Dog Walker", "555-4321", "jordan@example.com", true, now,
		)

		mock.ExpectQuery("INSERT INTO household_caregivers").
			WithArgs(
				userID, "Jordan", "Dog Walker", "555-4321", "jordan@example.com", true,
			).
			WillReturnRows(rows)

		body := `{
			"name": "Jordan",
			"role": "Dog Walker",
			"phone": "555-4321",
			"email": "jordan@example.com",
			"can_log_incidents": true
		}`
		req := httptest.NewRequest("POST", "/v1/users/me/caregivers", bytes.NewBufferString(body))
		req = withUserContext(req, userID)
		rec := httptest.NewRecorder()

		h.AddCaregiver(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("Expected status 201, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("DELETE /v1/users/me/caregivers/{caregiver_id} success", func(t *testing.T) {
		mock.ExpectExec("DELETE FROM household_caregivers WHERE id = \\$1 AND user_id = \\$2").
			WithArgs("cg-new-1", userID).
			WillReturnResult(sqlmock.NewResult(1, 1))

		req := httptest.NewRequest("DELETE", "/v1/users/me/caregivers/cg-new-1", nil)
		req.SetPathValue("caregiver_id", "cg-new-1")
		req = withUserContext(req, userID)
		rec := httptest.NewRecorder()

		h.DeleteCaregiver(rec, req)

		if rec.Code != http.StatusNoContent {
			t.Fatalf("Expected status 204, got %d", rec.Code)
		}
	})
}

func TestOwnerHandler_AggregateStats(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	userRepo := repository.NewUserRepository(db)
	houseRepo := repository.NewHouseholdRepository(db)
	h := NewOwnerHandler(userRepo, houseRepo)
	userID := "usr_stats_handler"

	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM pet_profiles WHERE user_id = \\$1").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))

	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM training_sessions").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(24))

	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM pet_lifetime_badges").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(8))

	today := time.Now().Format("2006-01-02")
	mock.ExpectQuery("SELECT DISTINCT check_in_date FROM daily_check_ins").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"check_in_date"}).AddRow(today))

	req := httptest.NewRequest("GET", "/v1/users/me/aggregate-stats", nil)
	req = withUserContext(req, userID)
	rec := httptest.NewRecorder()

	h.GetAggregateStats(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var stats domain.AggregateHouseholdStats
	if err := json.NewDecoder(rec.Body).Decode(&stats); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}
	if stats.TotalPetsEnrolled != 3 || stats.TotalTrainingSessions != 24 || stats.TotalBadgesUnlocked != 8 || stats.CurrentCheckInStreakDays != 1 {
		t.Errorf("Unexpected stats: %+v", stats)
	}
}
