package handler

import (
	"context"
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
	"elephas/internal/middleware"
	"elephas/internal/repository"
	"elephas/internal/subscription"
)

func setupAnalyticsHandler(db *sql.DB) (*AnalyticsHandler, *http.ServeMux) {
	petRepo := repository.NewPetRepository(db)
	checkInRepo := repository.NewCheckInRepository(db)
	incidentRepo := repository.NewIncidentRepository(db)
	trainingRepo := repository.NewTrainingRepository(db)

	h := NewAnalyticsHandler(petRepo, checkInRepo, incidentRepo, trainingRepo)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/pets/{pet_id}/metrics/summary", h.GetMetricsSummary)
	mux.HandleFunc("GET /api/v1/pets/{pet_id}/analytics/fas-trend", h.GetFASTrend)
	mux.HandleFunc("GET /api/v1/pets/{pet_id}/analytics/trigger-frequency", h.GetTriggerFrequency)
	mux.HandleFunc("GET /api/v1/pets/{pet_id}/clinical-report", h.GetClinicalReport)

	return h, mux
}

func TestGetMetricsSummary(t *testing.T) {
	now := time.Now()
	petCols := []string{
		"id", "user_id", "name", "species", "breed", "birth_date", "adoption_date", "age",
		"weight_lbs", "is_rescue", "baseline_fas", "dunbar_bite_level",
		"known_behaviors", "notes", "created_at", "updated_at",
	}
	checkInCols := []string{
		"id", "pet_id", "check_in_date", "fas_score", "exercise_minutes",
		"mental_enrichment_minutes", "sleep_quality", "raw_tags", "notes", "created_at",
	}
	sessionCols := []string{
		"id", "pet_id", "session_timestamp", "tool_type", "title",
		"target_duration_seconds", "actual_duration_seconds", "outcome_rating",
		"sound_trigger_name", "starting_volume", "ending_volume",
		"click_count", "treats_count", "raw_tags", "notes", "created_at",
	}

	t.Run("success with calculations and high risk bite level", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		_, mux := setupAnalyticsHandler(db)

		// 1. GetPetByID: dunbar_bite_level = 3 -> IsHighRiskBiteHistory = true
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, user_id, name, species, breed`)).
			WithArgs("pet-123").
			WillReturnRows(sqlmock.NewRows(petCols).
				AddRow("pet-123", "usr_1", "Luna", "Dog", "Lab", nil, nil, nil, 40.0, true, 2, 3, []byte("[]"), "", now, now))

		// 2. GetCheckInDatesDescending
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT check_in_date FROM daily_check_ins WHERE pet_id = $1 ORDER BY check_in_date DESC`)).
			WithArgs("pet-123").
			WillReturnRows(sqlmock.NewRows([]string{"check_in_date"}).
				AddRow(now).
				AddRow(now.AddDate(0, 0, -1)))

		// 3. GetCheckInsByPetID (7 days)
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, pet_id, check_in_date`)).
			WithArgs("pet-123", sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows(checkInCols).
				AddRow("ci-1", "pet-123", now, 2, 30, 20, "Normal", "", "", now).
				AddRow("ci-2", "pet-123", now.AddDate(0, 0, -1), 4, 30, 15, "Normal", "", "", now))

		// 4. GetIncidentCount (7 days)
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM trigger_incidents WHERE pet_id = $1 AND incident_timestamp >= $2`)).
			WithArgs("pet-123", sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))

		// 5. GetSessionsByPetID
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, pet_id, session_timestamp`)).
			WithArgs("pet-123").
			WillReturnRows(sqlmock.NewRows(sessionCols).
				AddRow("ts-1", "pet-123", now, "departure", "Session 1", 30, 30, "calm", nil, nil, nil, nil, nil, "", "", now))

		req := httptest.NewRequest("GET", "/api/v1/pets/pet-123/metrics/summary", nil)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", rec.Code)
		}

		var resp domain.MetricsSummaryResponse
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}

		if resp.PetID != "pet-123" || resp.PetName != "Luna" {
			t.Errorf("Unexpected pet ID/name: %s, %s", resp.PetID, resp.PetName)
		}
		if resp.Metrics.WeeklyEnrichmentMinutes != 35 { // 20 + 15
			t.Errorf("Expected 35 enrichment minutes, got %d", resp.Metrics.WeeklyEnrichmentMinutes)
		}
		if resp.Metrics.WeeklyAverageFAS != 3.0 { // (2 + 4) / 2
			t.Errorf("Expected 3.0 weekly avg FAS, got %f", resp.Metrics.WeeklyAverageFAS)
		}
		if !resp.Metrics.IsHighRiskBiteHistory {
			t.Errorf("Expected IsHighRiskBiteHistory to be true for bite level 3")
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})

	t.Run("missing pet 404", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		_, mux := setupAnalyticsHandler(db)

		mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, user_id, name, species, breed`)).
			WithArgs("pet-unknown").
			WillReturnError(sql.ErrNoRows)

		req := httptest.NewRequest("GET", "/api/v1/pets/pet-unknown/metrics/summary", nil)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusNotFound {
			t.Fatalf("Expected status 404, got %d", rec.Code)
		}
	})

	t.Run("missing pet_id 400", func(t *testing.T) {
		db, _, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		h, _ := setupAnalyticsHandler(db)
		req := httptest.NewRequest("GET", "/api/v1/pets//metrics/summary", nil)
		rec := httptest.NewRecorder()

		h.GetMetricsSummary(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("Expected status 400, got %d", rec.Code)
		}
	})
}

func TestGetFASTrend(t *testing.T) {
	checkInCols := []string{
		"id", "pet_id", "check_in_date", "fas_score", "exercise_minutes",
		"mental_enrichment_minutes", "sleep_quality", "raw_tags", "notes", "created_at",
	}
	now := time.Now()

	t.Run("default days=30 and improving trend", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		_, mux := setupAnalyticsHandler(db)

		d1, _ := time.Parse("2006-01-02", "2026-09-01")
		d2, _ := time.Parse("2006-01-02", "2026-09-15")

		mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, pet_id, check_in_date`)).
			WithArgs("pet-123", sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows(checkInCols).
				AddRow("ci-1", "pet-123", d1, 4, 30, 15, "Normal", "", "", now).
				AddRow("ci-2", "pet-123", d2, 1, 40, 20, "Great", "", "", now))

		req := httptest.NewRequest("GET", "/api/v1/pets/pet-123/analytics/fas-trend", nil)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", rec.Code)
		}

		var resp domain.FASTrendResponse
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}
		if resp.TimeframeDays != 30 {
			t.Errorf("Expected default 30 days, got %d", resp.TimeframeDays)
		}
		if len(resp.DataPoints) != 2 {
			t.Errorf("Expected 2 data points, got %d", len(resp.DataPoints))
		}
		if resp.Summary.TrendDirection != "improving" {
			t.Errorf("Expected improving trend, got %s", resp.Summary.TrendDirection)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})

	t.Run("custom days=14", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		_, mux := setupAnalyticsHandler(db)

		mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, pet_id, check_in_date`)).
			WithArgs("pet-123", sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows(checkInCols))

		req := httptest.NewRequest("GET", "/api/v1/pets/pet-123/analytics/fas-trend?days=14", nil)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", rec.Code)
		}

		var resp domain.FASTrendResponse
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}
		if resp.TimeframeDays != 14 {
			t.Errorf("Expected 14 days, got %d", resp.TimeframeDays)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})

	t.Run("db error 500", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		_, mux := setupAnalyticsHandler(db)

		mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, pet_id, check_in_date`)).
			WillReturnError(errors.New("db error"))

		req := httptest.NewRequest("GET", "/api/v1/pets/pet-123/analytics/fas-trend", nil)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("Expected status 500, got %d", rec.Code)
		}
	})
}

func TestGetTriggerFrequency(t *testing.T) {
	triggerCols := []string{"trigger_name", "category", "incident_count", "avg_reaction_severity", "avg_recovery_minutes"}

	t.Run("success with triggers", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		_, mux := setupAnalyticsHandler(db)

		mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM trigger_incidents WHERE pet_id = $1`)).
			WithArgs("pet-123").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))

		mock.ExpectQuery(regexp.QuoteMeta(`SELECT ti.trigger_name`)).
			WithArgs("pet-123").
			WillReturnRows(sqlmock.NewRows(triggerCols).
				AddRow("Vacuum", "Auditory", 3, 3.0, 5.0))

		req := httptest.NewRequest("GET", "/api/v1/pets/pet-123/analytics/trigger-frequency", nil)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", rec.Code)
		}

		var resp domain.TriggerFrequencyResponse
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}
		if resp.TotalIncidentsLogged != 3 || len(resp.TopTriggers) != 1 {
			t.Errorf("Unexpected response: %+v", resp)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})

	t.Run("empty triggers fallback []", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		_, mux := setupAnalyticsHandler(db)

		mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM trigger_incidents WHERE pet_id = $1`)).
			WithArgs("pet-123").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))

		mock.ExpectQuery(regexp.QuoteMeta(`SELECT ti.trigger_name`)).
			WithArgs("pet-123").
			WillReturnRows(sqlmock.NewRows(triggerCols))

		req := httptest.NewRequest("GET", "/api/v1/pets/pet-123/analytics/trigger-frequency", nil)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", rec.Code)
		}

		var resp domain.TriggerFrequencyResponse
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}
		if resp.TopTriggers == nil || len(resp.TopTriggers) != 0 {
			t.Errorf("Expected empty array, got %v", resp.TopTriggers)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})
}

func TestGetClinicalReport(t *testing.T) {
	now := time.Now()
	petCols := []string{
		"id", "user_id", "name", "species", "breed", "birth_date", "adoption_date", "age",
		"weight_lbs", "is_rescue", "baseline_fas", "dunbar_bite_level",
		"known_behaviors", "notes", "created_at", "updated_at",
	}
	checkInCols := []string{
		"id", "pet_id", "check_in_date", "fas_score", "exercise_minutes",
		"mental_enrichment_minutes", "sleep_quality", "raw_tags", "notes", "created_at",
	}
	triggerCols := []string{"trigger_name", "category", "incident_count", "avg_reaction_severity", "avg_recovery_minutes"}
	sessionCols := []string{
		"id", "pet_id", "session_timestamp", "tool_type", "title",
		"target_duration_seconds", "actual_duration_seconds", "outcome_rating",
		"sound_trigger_name", "starting_volume", "ending_volume",
		"click_count", "treats_count", "raw_tags", "notes", "created_at",
	}

	t.Run("complete report assembly matching spec", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		_, mux := setupAnalyticsHandler(db)

		// 1. Pet
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, user_id, name, species, breed`)).
			WithArgs("pet-123").
			WillReturnRows(sqlmock.NewRows(petCols).
				AddRow("pet-123", "usr_1", "Luna", "Dog", "Lab", nil, nil, nil, 40.0, true, 2, 0, []byte("[]"), "", now, now))

		// 2. 30-day check-ins
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, pet_id, check_in_date`)).
			WithArgs("pet-123", sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows(checkInCols))

		// 3. Top triggers
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM trigger_incidents WHERE pet_id = $1`)).
			WithArgs("pet-123").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

		mock.ExpectQuery(regexp.QuoteMeta(`SELECT ti.trigger_name`)).
			WithArgs("pet-123").
			WillReturnRows(sqlmock.NewRows(triggerCols).
				AddRow("Doorbell", "Auditory", 1, 3.0, 5.0))

		// 4. Training sessions
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, pet_id, session_timestamp`)).
			WithArgs("pet-123").
			WillReturnRows(sqlmock.NewRows(sessionCols).
				AddRow("ts-1", "pet-123", now, "departure", "Session 1", 30, 30, "calm", nil, nil, nil, nil, nil, "", "", now))

		req := httptest.NewRequest("GET", "/api/v1/pets/pet-123/clinical-report", nil)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", rec.Code)
		}

		var report map[string]interface{}
		if err := json.NewDecoder(rec.Body).Decode(&report); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}

		if report["generatedAt"] == nil || report["petProfile"] == nil || report["longitudinal30DaySummary"] == nil {
			t.Errorf("Missing fields in clinical report: %+v", report)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})
}

func TestGetClinicalReport_Gating_FreeTier_Returns402(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	petRepo := repository.NewPetRepository(db)
	checkInRepo := repository.NewCheckInRepository(db)
	incidentRepo := repository.NewIncidentRepository(db)
	trainingRepo := repository.NewTrainingRepository(db)
	subRepo := repository.NewSubscriptionRepository(db)
	catalogRepo := repository.NewTierCatalogRepository(db)
	usageRepo := repository.NewUsageCounterRepository(db)
	userRepo := repository.NewUserRepository(db)
	resolver := subscription.NewEntitlementResolver(subRepo, catalogRepo, usageRepo, userRepo)

	h := NewAnalyticsHandler(petRepo, checkInRepo, incidentRepo, trainingRepo).
		WithEntitlementResolver(resolver)

	userID := "usr_free_tier"
	now := time.Now()

	// 1. Free tier: no active subscriptions
	mock.ExpectQuery("SELECT id::text, user_id, source, tier").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))

	// 2. Free tier limits: clinical_report_view = 0
	mock.ExpectQuery("SELECT tier_id, feature_key").
		WithArgs("free").
		WillReturnRows(sqlmock.NewRows([]string{
			"tier_id", "feature_key", "limit_kind", "limit_value", "window_type", "description", "created_at", "updated_at",
		}).AddRow("free", "clinical_report_view", "feature_access", 0, "none", "", now, now))

	mock.ExpectQuery("SELECT timezone FROM users").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow("UTC"))

	mock.ExpectQuery("SELECT feature_key, SUM").
		WillReturnRows(sqlmock.NewRows([]string{"feature_key", "total"}))

	req := httptest.NewRequest("GET", "/api/v1/pets/pet-123/clinical-report", nil)
	req.SetPathValue("pet_id", "pet-123")
	ctx := context.WithValue(req.Context(), middleware.UserIDKey, userID)
	req = req.WithContext(ctx)

	rec := httptest.NewRecorder()
	h.GetClinicalReport(rec, req)

	if rec.Code != http.StatusPaymentRequired {
		t.Fatalf("Expected status 402 for Free tier, got %d", rec.Code)
	}

	var errResp domain.PaymentRequiredError
	if err := json.NewDecoder(rec.Body).Decode(&errResp); err != nil {
		t.Fatalf("Failed to decode 402 error: %v", err)
	}
	if errResp.Error.Code != domain.ErrCodeFeatureLocked {
		t.Errorf("Expected error code %s, got %s", domain.ErrCodeFeatureLocked, errResp.Error.Code)
	}
}

func TestGetClinicalReport_Gating_CalmTier_Returns200(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	petRepo := repository.NewPetRepository(db)
	checkInRepo := repository.NewCheckInRepository(db)
	incidentRepo := repository.NewIncidentRepository(db)
	trainingRepo := repository.NewTrainingRepository(db)
	subRepo := repository.NewSubscriptionRepository(db)
	catalogRepo := repository.NewTierCatalogRepository(db)
	usageRepo := repository.NewUsageCounterRepository(db)
	userRepo := repository.NewUserRepository(db)
	resolver := subscription.NewEntitlementResolver(subRepo, catalogRepo, usageRepo, userRepo)

	h := NewAnalyticsHandler(petRepo, checkInRepo, incidentRepo, trainingRepo).
		WithEntitlementResolver(resolver)

	userID := "usr_calm_tier"
	now := time.Now()
	future := now.Add(30 * 24 * time.Hour)

	// 1. Calm subscription active
	mock.ExpectQuery("SELECT id::text, user_id, source, tier").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "user_id", "source", "tier", "product_id", "original_transaction_id",
			"status", "starts_at", "expires_at", "grace_period_expires_at", "cancelled_at",
			"comp_reason", "campaign_id", "environment", "created_at", "updated_at",
		}).AddRow(
			"sub_1", userID, "appstore", "tier1", "com.therapet.tier1.monthly", "tx_1",
			"active", now, future, nil, nil, nil, nil, "production", now, now,
		))

	// 2. Calm limits: clinical_report_view = 1 (Full Access!)
	mock.ExpectQuery("SELECT tier_id, feature_key").
		WithArgs("tier1").
		WillReturnRows(sqlmock.NewRows([]string{
			"tier_id", "feature_key", "limit_kind", "limit_value", "window_type", "description", "created_at", "updated_at",
		}).AddRow("tier1", "clinical_report_view", "feature_access", 1, "none", "", now, now))

	mock.ExpectQuery("SELECT timezone FROM users").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow("UTC"))

	mock.ExpectQuery("SELECT feature_key, SUM").
		WillReturnRows(sqlmock.NewRows([]string{"feature_key", "total"}))

	// 3. Clinical report data queries
	petCols := []string{
		"id", "user_id", "name", "species", "breed", "birth_date", "adoption_date", "age",
		"weight_lbs", "is_rescue", "baseline_fas", "dunbar_bite_level",
		"known_behaviors", "notes", "created_at", "updated_at",
	}
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, user_id, name, species, breed`)).
		WithArgs("pet-123").
		WillReturnRows(sqlmock.NewRows(petCols).
			AddRow("pet-123", userID, "Luna", "Dog", "Golden", nil, nil, nil, 60.0, true, 2, 0, []byte("[]"), "", now, now))

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, pet_id, check_in_date`)).
		WithArgs("pet-123", sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM trigger_incidents`)).
		WithArgs("pet-123").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT ti.trigger_name`)).
		WithArgs("pet-123").
		WillReturnRows(sqlmock.NewRows([]string{"trigger_name"}))

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, pet_id, session_timestamp`)).
		WithArgs("pet-123").
		WillReturnRows(sqlmock.NewRows([]string{"id"}))

	req := httptest.NewRequest("GET", "/api/v1/pets/pet-123/clinical-report", nil)
	req.SetPathValue("pet_id", "pet-123")
	ctx := context.WithValue(req.Context(), middleware.UserIDKey, userID)
	req = req.WithContext(ctx)

	rec := httptest.NewRecorder()
	h.GetClinicalReport(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Expected status 200 for Calm tier, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestGetClinicalReportPDF_Gating_CalmTier_CleanPDF200(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	petRepo := repository.NewPetRepository(db)
	checkInRepo := repository.NewCheckInRepository(db)
	incidentRepo := repository.NewIncidentRepository(db)
	trainingRepo := repository.NewTrainingRepository(db)
	subRepo := repository.NewSubscriptionRepository(db)
	catalogRepo := repository.NewTierCatalogRepository(db)
	usageRepo := repository.NewUsageCounterRepository(db)
	userRepo := repository.NewUserRepository(db)
	resolver := subscription.NewEntitlementResolver(subRepo, catalogRepo, usageRepo, userRepo)

	h := NewAnalyticsHandler(petRepo, checkInRepo, incidentRepo, trainingRepo).
		WithEntitlementResolver(resolver)

	userID := "usr_calm_tier"
	now := time.Now()
	future := now.Add(30 * 24 * time.Hour)

	// 1. Calm subscription active
	mock.ExpectQuery("SELECT id::text, user_id, source, tier").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "user_id", "source", "tier", "product_id", "original_transaction_id",
			"status", "starts_at", "expires_at", "grace_period_expires_at", "cancelled_at",
			"comp_reason", "campaign_id", "environment", "created_at", "updated_at",
		}).AddRow(
			"sub_1", userID, "appstore", "tier1", "com.therapet.tier1.monthly", "tx_1",
			"active", now, future, nil, nil, nil, nil, "production", now, now,
		))

	// 2. Calm limits: clinical_pdf_export = 1 (Clean PDF, no watermark!)
	mock.ExpectQuery("SELECT tier_id, feature_key").
		WithArgs("tier1").
		WillReturnRows(sqlmock.NewRows([]string{
			"tier_id", "feature_key", "limit_kind", "limit_value", "window_type", "description", "created_at", "updated_at",
		}).AddRow("tier1", "clinical_pdf_export", "feature_access", 1, "none", "", now, now))

	mock.ExpectQuery("SELECT timezone FROM users").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow("UTC"))

	mock.ExpectQuery("SELECT feature_key, SUM").
		WillReturnRows(sqlmock.NewRows([]string{"feature_key", "total"}))

	// 3. Pet query
	petCols := []string{
		"id", "user_id", "name", "species", "breed", "birth_date", "adoption_date", "age",
		"weight_lbs", "is_rescue", "baseline_fas", "dunbar_bite_level",
		"known_behaviors", "notes", "created_at", "updated_at",
	}
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, user_id, name, species, breed`)).
		WithArgs("pet-123").
		WillReturnRows(sqlmock.NewRows(petCols).
			AddRow("pet-123", userID, "Luna", "Dog", "Golden", nil, nil, nil, 60.0, true, 2, 0, []byte("[]"), "", now, now))

	req := httptest.NewRequest("GET", "/api/v1/pets/pet-123/clinical-report/pdf", nil)
	req.SetPathValue("pet_id", "pet-123")
	ctx := context.WithValue(req.Context(), middleware.UserIDKey, userID)
	req = req.WithContext(ctx)

	rec := httptest.NewRecorder()
	h.GetClinicalReportPDF(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Expected status 200 for Calm PDF export, got %d", rec.Code)
	}
	if rec.Header().Get("Content-Type") != "application/pdf" {
		t.Errorf("Expected Content-Type application/pdf, got %s", rec.Header().Get("Content-Type"))
	}
}
