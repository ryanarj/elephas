package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAuthMiddleware_WithBearerToken(t *testing.T) {
	var capturedUserID string
	handler := AuthMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedUserID = GetUserID(r)
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set("Authorization", "Bearer user_custom_12345")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d", rec.Code)
	}
	if capturedUserID != "user_custom_12345" {
		t.Errorf("Expected capturedUserID 'user_custom_12345', got '%s'", capturedUserID)
	}
}

func TestAuthMiddleware_MissingToken(t *testing.T) {
	var capturedUserID string
	handler := AuthMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedUserID = GetUserID(r)
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/test", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d", rec.Code)
	}
	expectedDefault := "usr_99XBYZ000000000000000000"
	if capturedUserID != expectedDefault {
		t.Errorf("Expected fallback userID '%s', got '%s'", expectedDefault, capturedUserID)
	}
}

func TestGetUserID(t *testing.T) {
	// Case 1: When user ID is present in context
	req := httptest.NewRequest("GET", "/test", nil)
	ctx := context.WithValue(req.Context(), UserIDKey, "ctx_user_test")
	req = req.WithContext(ctx)

	uid := GetUserID(req)
	if uid != "ctx_user_test" {
		t.Errorf("Expected 'ctx_user_test', got '%s'", uid)
	}

	// Case 2: When user ID is empty or not in context
	reqEmpty := httptest.NewRequest("GET", "/test", nil)
	uidDefault := GetUserID(reqEmpty)
	expectedDefault := "usr_99XBYZ000000000000000000"
	if uidDefault != expectedDefault {
		t.Errorf("Expected '%s', got '%s'", expectedDefault, uidDefault)
	}
}
