package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestHealthEndpoint(t *testing.T) {
	t.Run("DB connected and responsive -> status: ok", func(t *testing.T) {
		db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		mock.ExpectPing().WillReturnError(nil)

		handlerFunc := HealthCheckHandler(db)
		req := httptest.NewRequest("GET", "/health", nil)
		rec := httptest.NewRecorder()

		handlerFunc(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", rec.Code)
		}

		var resp map[string]string
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}
		if resp["status"] != "ok" {
			t.Errorf("Expected status 'ok', got '%s'", resp["status"])
		}
		if resp["time"] == "" {
			t.Errorf("Expected time to be set")
		}
	})

	t.Run("DB handle open but ping failing -> status: db_unreachable", func(t *testing.T) {
		db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		mock.ExpectPing().WillReturnError(sqlmock.ErrCancelled)

		handlerFunc := HealthCheckHandler(db)
		req := httptest.NewRequest("GET", "/health", nil)
		rec := httptest.NewRecorder()

		handlerFunc(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", rec.Code)
		}

		var resp map[string]string
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}
		if resp["status"] != "db_unreachable" {
			t.Errorf("Expected status 'db_unreachable', got '%s'", resp["status"])
		}
	})

	t.Run("DB nil -> status: no_db", func(t *testing.T) {
		handlerFunc := HealthCheckHandler(nil)
		req := httptest.NewRequest("GET", "/health", nil)
		rec := httptest.NewRecorder()

		handlerFunc(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", rec.Code)
		}

		var resp map[string]string
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}
		if resp["status"] != "no_db" {
			t.Errorf("Expected status 'no_db', got '%s'", resp["status"])
		}
	})
}
