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

func setupMemoryHandler(db *sql.DB) (*MemoryHandler, *http.ServeMux) {
	repo := repository.NewMemoryRepository(db)
	h := NewMemoryHandler(repo)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/pets/{pet_id}/memories", h.GetMemories)
	mux.HandleFunc("PUT /v1/memories/{memory_id}", h.PutMemory)
	mux.HandleFunc("DELETE /v1/memories/{memory_id}", h.DeleteMemory)

	return h, mux
}

func TestGetMemories(t *testing.T) {
	cols := []string{
		"memory_id", "user_id", "pet_id", "type", "value", "status",
		"importance", "confidence", "source_conversation_id", "source_message_id",
		"expires_at", "created_at", "updated_at",
	}
	now := time.Now()

	t.Run("filter by status and type", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		_, mux := setupMemoryHandler(db)

		mock.ExpectQuery(regexp.QuoteMeta(`SELECT memory_id, user_id, pet_id`)).
			WithArgs("pet-1", "ACTIVE", "BEHAVIOR").
			WillReturnRows(sqlmock.NewRows(cols).
				AddRow("mem-1", "usr-1", "pet-1", "BEHAVIOR", "Reacts to vacuum", "ACTIVE", 0.8, 0.9, nil, nil, nil, now, now))

		req := httptest.NewRequest("GET", "/v1/pets/pet-1/memories?status=ACTIVE&type=BEHAVIOR", nil)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", rec.Code)
		}

		var resp map[string][]domain.Memory
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}
		if len(resp["memories"]) != 1 || resp["memories"][0].MemoryID != "mem-1" {
			t.Errorf("Unexpected memories response: %+v", resp)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})

	t.Run("empty fallback []", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		_, mux := setupMemoryHandler(db)

		mock.ExpectQuery(regexp.QuoteMeta(`SELECT memory_id, user_id, pet_id`)).
			WithArgs("pet-1").
			WillReturnRows(sqlmock.NewRows(cols))

		req := httptest.NewRequest("GET", "/v1/pets/pet-1/memories", nil)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", rec.Code)
		}

		var resp map[string][]domain.Memory
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}
		if resp["memories"] == nil || len(resp["memories"]) != 0 {
			t.Errorf("Expected empty array, got %v", resp["memories"])
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})

	t.Run("missing pet_id 400", func(t *testing.T) {
		db, _, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		h, _ := setupMemoryHandler(db)

		req := httptest.NewRequest("GET", "/v1/pets//memories", nil)
		rec := httptest.NewRecorder()

		h.GetMemories(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("Expected status 400, got %d", rec.Code)
		}
	})
}

func TestPutMemory(t *testing.T) {
	now := time.Now()

	t.Run("upsert memory with explicit memory_id and defaults applied", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		_, mux := setupMemoryHandler(db)

		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO memories`)).
			WithArgs("mem-custom-1", "usr_99XBYZ000000000000000000", "pet-1", domain.MemoryBehavior, "Barks at cats", domain.MemoryStatusActive, 0.7, 0.8, sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{"created_at", "updated_at"}).AddRow(now, now))

		body := `{
			"pet_id": "pet-1",
			"value": "Barks at cats",
			"importance": 0.7,
			"confidence": 0.8
		}`

		req := httptest.NewRequest("PUT", "/v1/memories/mem-custom-1", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", rec.Code)
		}

		var m domain.Memory
		if err := json.NewDecoder(rec.Body).Decode(&m); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}
		if m.MemoryID != "mem-custom-1" || m.Type != domain.MemoryBehavior || m.Status != domain.MemoryStatusActive {
			t.Errorf("Unexpected memory: %+v", m)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})

	t.Run("auto-generated memory_id when absent", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		h, _ := setupMemoryHandler(db)

		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO memories`)).
			WithArgs(sqlmock.AnyArg(), "usr_99XBYZ000000000000000000", "pet-1", domain.MemoryBehavior, "Afraid of heights", domain.MemoryStatusActive, 0.5, 0.6, sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{"created_at", "updated_at"}).AddRow(now, now))

		body := `{"pet_id": "pet-1", "value": "Afraid of heights", "importance": 0.5, "confidence": 0.6}`
		req := httptest.NewRequest("PUT", "/v1/memories/", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()

		h.PutMemory(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", rec.Code)
		}

		var m domain.Memory
		if err := json.NewDecoder(rec.Body).Decode(&m); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}
		if m.MemoryID == "" {
			t.Errorf("Expected auto-generated memory ID")
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})

	t.Run("invalid JSON body 400", func(t *testing.T) {
		db, _, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		h, _ := setupMemoryHandler(db)

		req := httptest.NewRequest("PUT", "/v1/memories/mem-1", bytes.NewBufferString("{bad json"))
		rec := httptest.NewRecorder()

		h.PutMemory(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("Expected status 400, got %d", rec.Code)
		}
	})
}

func TestDeleteMemoryHandler(t *testing.T) {
	t.Run("success 204 No Content", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		_, mux := setupMemoryHandler(db)

		mock.ExpectExec(regexp.QuoteMeta(`UPDATE memories SET status = 'ARCHIVED'`)).
			WithArgs("mem-1").
			WillReturnResult(sqlmock.NewResult(1, 1))

		req := httptest.NewRequest("DELETE", "/v1/memories/mem-1", nil)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusNoContent {
			t.Fatalf("Expected status 204, got %d", rec.Code)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})

	t.Run("missing memory_id 400", func(t *testing.T) {
		db, _, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		h, _ := setupMemoryHandler(db)

		req := httptest.NewRequest("DELETE", "/v1/memories/", nil)
		rec := httptest.NewRecorder()

		h.DeleteMemory(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("Expected status 400, got %d", rec.Code)
		}
	})

	t.Run("db failure 500", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		_, mux := setupMemoryHandler(db)

		mock.ExpectExec(regexp.QuoteMeta(`UPDATE memories SET status = 'ARCHIVED'`)).
			WithArgs("mem-1").
			WillReturnError(errors.New("db archive error"))

		req := httptest.NewRequest("DELETE", "/v1/memories/mem-1", nil)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("Expected status 500, got %d", rec.Code)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})
}
