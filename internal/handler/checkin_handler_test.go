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

func TestPostCheckIn(t *testing.T) {
	t.Run("success 201 with returned ID and timestamps", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := repository.NewCheckInRepository(db)
		h := NewCheckInHandler(repo)
		now := time.Now()

		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO daily_check_ins`)).
			WithArgs("pet-1", "2026-09-28", 2, 30, 15, domain.SleepQualityNormal, "calm", "Good day").
			WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).AddRow("ci-100", now))

		body := `{
			"pet_id": "pet-1",
			"check_in_date": "2026-09-28",
			"fas_score": 2,
			"exercise_minutes": 30,
			"mental_enrichment_minutes": 15,
			"sleep_quality": "Normal",
			"raw_tags": "calm",
			"notes": "Good day"
		}`

		req := httptest.NewRequest("POST", "/api/v1/check-ins", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()

		h.PostCheckIn(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("Expected status 201, got %d", rec.Code)
		}

		var ci domain.DailyCheckIn
		if err := json.NewDecoder(rec.Body).Decode(&ci); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}
		if ci.ID != "ci-100" || ci.CheckInDate != "2026-09-28" {
			t.Errorf("Unexpected checkin: %+v", ci)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})

	t.Run("defaulting check_in_date to today if omitted", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := repository.NewCheckInRepository(db)
		h := NewCheckInHandler(repo)
		today := time.Now().Format("2006-01-02")
		now := time.Now()

		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO daily_check_ins`)).
			WithArgs("pet-1", today, 1, 0, 0, domain.SleepQualityNormal, "", "").
			WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).AddRow("ci-101", now))

		body := `{
			"pet_id": "pet-1",
			"fas_score": 1,
			"sleep_quality": "Normal"
		}`

		req := httptest.NewRequest("POST", "/api/v1/check-ins", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()

		h.PostCheckIn(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("Expected status 201, got %d", rec.Code)
		}

		var ci domain.DailyCheckIn
		if err := json.NewDecoder(rec.Body).Decode(&ci); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}
		if ci.CheckInDate != today {
			t.Errorf("Expected check-in date '%s', got '%s'", today, ci.CheckInDate)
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

		repo := repository.NewCheckInRepository(db)
		h := NewCheckInHandler(repo)

		body := `{"fas_score": 2}`
		req := httptest.NewRequest("POST", "/api/v1/check-ins", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()

		h.PostCheckIn(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("Expected status 400, got %d", rec.Code)
		}
	})

	t.Run("malformed JSON body 400", func(t *testing.T) {
		db, _, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := repository.NewCheckInRepository(db)
		h := NewCheckInHandler(repo)

		req := httptest.NewRequest("POST", "/api/v1/check-ins", bytes.NewBufferString("not valid json"))
		rec := httptest.NewRecorder()

		h.PostCheckIn(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("Expected status 400, got %d", rec.Code)
		}
	})

	t.Run("repository upsert failure 500", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := repository.NewCheckInRepository(db)
		h := NewCheckInHandler(repo)

		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO daily_check_ins`)).
			WillReturnError(errors.New("db write failed"))

		body := `{"pet_id": "pet-1", "fas_score": 2}`
		req := httptest.NewRequest("POST", "/api/v1/check-ins", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()

		h.PostCheckIn(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("Expected status 500, got %d", rec.Code)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})
}
