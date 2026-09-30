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

func TestPostIncident(t *testing.T) {
	t.Run("success 201 with generated UUID", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := repository.NewIncidentRepository(db)
		h := NewIncidentHandler(repo)
		now := time.Now()

		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO trigger_incidents`)).
			WithArgs("pet-1", sqlmock.AnyArg(), "Bicycle", 3, sqlmock.AnyArg(), 5, "Scatter feed & U-turn", "Near park").
			WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).AddRow("inc-uuid-1", now))

		body := `{
			"pet_id": "pet-1",
			"trigger_name": "Bicycle",
			"reaction_severity": 3,
			"recovery_minutes": 5,
			"deescalation_strategy": "Scatter feed & U-turn",
			"notes": "Near park"
		}`

		req := httptest.NewRequest("POST", "/api/v1/incidents", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()

		h.PostIncident(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("Expected status 201, got %d", rec.Code)
		}

		var inc domain.TriggerIncident
		if err := json.NewDecoder(rec.Body).Decode(&inc); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}
		if inc.ID != "inc-uuid-1" || inc.TriggerName != "Bicycle" {
			t.Errorf("Unexpected incident: %+v", inc)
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

		repo := repository.NewIncidentRepository(db)
		h := NewIncidentHandler(repo)

		body := `{"trigger_name": "Bicycle"}`
		req := httptest.NewRequest("POST", "/api/v1/incidents", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()

		h.PostIncident(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("Expected status 400, got %d", rec.Code)
		}
	})

	t.Run("missing trigger_name validation 400", func(t *testing.T) {
		db, _, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := repository.NewIncidentRepository(db)
		h := NewIncidentHandler(repo)

		body := `{"pet_id": "pet-1"}`
		req := httptest.NewRequest("POST", "/api/v1/incidents", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()

		h.PostIncident(rec, req)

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

		repo := repository.NewIncidentRepository(db)
		h := NewIncidentHandler(repo)

		req := httptest.NewRequest("POST", "/api/v1/incidents", bytes.NewBufferString("{bad json"))
		rec := httptest.NewRecorder()

		h.PostIncident(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("Expected status 400, got %d", rec.Code)
		}
	})

	t.Run("repository failure 500", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := repository.NewIncidentRepository(db)
		h := NewIncidentHandler(repo)

		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO trigger_incidents`)).
			WillReturnError(errors.New("db insert incident error"))

		body := `{"pet_id": "pet-1", "trigger_name": "Bicycle", "reaction_severity": 3}`
		req := httptest.NewRequest("POST", "/api/v1/incidents", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()

		h.PostIncident(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("Expected status 500, got %d", rec.Code)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})
}
