package handler

import (
	"bytes"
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

func TestPostTrainingSession(t *testing.T) {
	cols := []string{
		"id", "pet_id", "session_timestamp", "tool_type", "title",
		"target_duration_seconds", "actual_duration_seconds", "outcome_rating",
		"sound_trigger_name", "starting_volume", "ending_volume",
		"click_count", "treats_count", "raw_tags", "notes", "created_at",
	}

	t.Run("success 201 with TrainingSessionResponse and adaptive metrics", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := repository.NewTrainingRepository(db)
		h := NewTrainingHandler(repo)
		now := time.Now()

		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO training_sessions`)).
			WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).AddRow("ts-100", now))

		// GetSessionsByPetID returning 3 calm departures to verify adaptive calculations
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, pet_id, session_timestamp`)).
			WithArgs("pet-1").
			WillReturnRows(sqlmock.NewRows(cols).
				AddRow("ts-100", "pet-1", now, "departure", "Session 3", 60, 60, "calm", nil, nil, nil, nil, nil, "", "", now).
				AddRow("ts-99", "pet-1", now.Add(-time.Hour), "departure", "Session 2", 60, 60, "calm", nil, nil, nil, nil, nil, "", "", now).
				AddRow("ts-98", "pet-1", now.Add(-2*time.Hour), "departure", "Session 1", 60, 60, "calm", nil, nil, nil, nil, nil, "", "", now))

		body := `{
			"pet_id": "pet-1",
			"tool_type": "departure",
			"title": "Session 3",
			"target_duration_seconds": 60,
			"actual_duration_seconds": 60,
			"outcome_rating": "calm"
		}`

		req := httptest.NewRequest("POST", "/api/v1/training-sessions", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()

		h.PostTrainingSession(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("Expected status 201, got %d", rec.Code)
		}

		var resp domain.TrainingSessionResponse
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}
		if resp.SessionID != "ts-100" || resp.Status != "success" {
			t.Errorf("Unexpected session response: %+v", resp)
		}
		if resp.UpdatedAdaptiveMetrics.ConsecutiveCalmDepartures != 3 {
			t.Errorf("Expected 3 consecutive calm departures, got %d", resp.UpdatedAdaptiveMetrics.ConsecutiveCalmDepartures)
		}
		if resp.UpdatedAdaptiveMetrics.NextSuggestedDurationSeconds <= 0 {
			t.Errorf("Expected positive next suggested duration, got %d", resp.UpdatedAdaptiveMetrics.NextSuggestedDurationSeconds)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})

	t.Run("missing pet_id validation 400", func(t *testing.T) {
		db, _, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := repository.NewTrainingRepository(db)
		h := NewTrainingHandler(repo)

		body := `{"tool_type": "departure", "target_duration_seconds": 60}`
		req := httptest.NewRequest("POST", "/api/v1/training-sessions", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()

		h.PostTrainingSession(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("Expected status 400, got %d", rec.Code)
		}
	})

	t.Run("malformed JSON 400", func(t *testing.T) {
		db, _, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := repository.NewTrainingRepository(db)
		h := NewTrainingHandler(repo)

		req := httptest.NewRequest("POST", "/api/v1/training-sessions", bytes.NewBufferString("{bad json"))
		rec := httptest.NewRecorder()

		h.PostTrainingSession(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("Expected status 400, got %d", rec.Code)
		}
	})

	t.Run("repository create failure 500", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := repository.NewTrainingRepository(db)
		h := NewTrainingHandler(repo)

		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO training_sessions`)).
			WillReturnError(errors.New("db insert training error"))

		body := `{"pet_id": "pet-1", "tool_type": "departure", "target_duration_seconds": 60}`
		req := httptest.NewRequest("POST", "/api/v1/training-sessions", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()

		h.PostTrainingSession(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("Expected status 500, got %d", rec.Code)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})
}
