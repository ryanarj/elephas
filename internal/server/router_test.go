package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestRouter_HealthEndpoint(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	mock.ExpectPing().WillReturnError(nil)

	router := NewRouter(db)
	req := httptest.NewRequest("GET", "/health", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d", rec.Code)
	}

	var resp map[string]string
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("Failed to decode json: %v", err)
	}
	if resp["status"] != "ok" {
		t.Errorf("Expected status 'ok', got '%s'", resp["status"])
	}
}

func TestRouter_NotFoundRoute(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	router := NewRouter(db)
	req := httptest.NewRequest("GET", "/v1/nonexistent", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("Expected status 404 for unknown route, got %d", rec.Code)
	}
}

func TestRouter_RequestIDHeader(t *testing.T) {
	db, mock, err := sqlmock.New(sqlmock.MonitorPingsOption(true))
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	mock.ExpectPing().WillReturnError(nil)

	router := NewRouter(db)
	req := httptest.NewRequest("GET", "/health", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	reqID := rec.Header().Get("X-Request-ID")
	if reqID == "" {
		t.Fatalf("Expected X-Request-ID header to be present in response")
	}
}

func TestRouter_MetricsEndpoint_Default(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	router := NewRouter(db)
	req := httptest.NewRequest("GET", "/metrics", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d", rec.Code)
	}

	body := rec.Body.String()
	if body == "" {
		t.Fatalf("Expected non-empty body from /metrics")
	}
}

func TestRouter_MetricsEndpoint_BasicAuth(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	router := NewRouterWithOptions(db, RouterOptions{
		MetricsUser:     "prometheus",
		MetricsPassword: "cloud-password",
	})

	// 1. Unauthenticated request
	reqUnauth := httptest.NewRequest("GET", "/metrics", nil)
	recUnauth := httptest.NewRecorder()
	router.ServeHTTP(recUnauth, reqUnauth)

	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("Expected status 401 for unauthenticated /metrics, got %d", recUnauth.Code)
	}

	// 2. Authenticated request
	reqAuth := httptest.NewRequest("GET", "/metrics", nil)
	reqAuth.SetBasicAuth("prometheus", "cloud-password")
	recAuth := httptest.NewRecorder()
	router.ServeHTTP(recAuth, reqAuth)

	if recAuth.Code != http.StatusOK {
		t.Fatalf("Expected status 200 for authenticated /metrics, got %d", recAuth.Code)
	}
}

func TestRouter_OwnerRoutesMounted(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	router := NewRouter(db)

	// In DevMode, unauthenticated requests get dev user ID context
	mock.ExpectQuery("SELECT user_id, environment, has_children").
		WithArgs("usr_99XBYZ000000000000000000").
		WillReturnRows(sqlmock.NewRows([]string{
			"user_id", "environment", "has_children", "yard_access", "noise_level_rating", "handling_rules", "created_at", "updated_at",
		}))

	req := httptest.NewRequest("GET", "/v1/users/me/household", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Expected status 200 for /v1/users/me/household, got %d", rec.Code)
	}
}

func TestRouter_FeatureFlagsEndpoint(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	router := NewRouter(db)
	req := httptest.NewRequest("GET", "/v1/config/features", nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Expected status 200 for /v1/config/features, got %d", rec.Code)
	}

	var features map[string]interface{}
	if err := json.NewDecoder(rec.Body).Decode(&features); err != nil {
		t.Fatalf("Failed to decode json: %v", err)
	}
	if features["enableBreedScanner"] != true {
		t.Errorf("Expected enableBreedScanner true, got %v", features["enableBreedScanner"])
	}
	if features["enableHouseholdTeam"] != true {
		t.Errorf("Expected enableHouseholdTeam true, got %v", features["enableHouseholdTeam"])
	}
}
