package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"elephas/internal/auth"
	"elephas/internal/domain"
	"elephas/internal/repository"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestAuthMiddleware_WithBearerToken_DevMode(t *testing.T) {
	var capturedUserID string
	var capturedIdentity *domain.Identity

	handler := AuthMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedUserID = GetUserID(r)
		capturedIdentity = GetIdentity(r.Context())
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
	if capturedIdentity == nil || capturedIdentity.UserID != "user_custom_12345" {
		t.Errorf("Expected capturedIdentity to have UserID 'user_custom_12345'")
	}
}

func TestAuthMiddleware_MissingToken_DevMode(t *testing.T) {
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

func TestAuthMiddleware_StrictMode_UnauthorizedWhenMissing(t *testing.T) {
	hmacVerifier := auth.NewHMACVerifier("secret-key-1234567890123456", "", "")
	middleware := NewAuthMiddleware(AuthConfig{
		Verifier: hmacVerifier,
		DevMode:  false,
	})

	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/v1/pets", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("Expected status 401 Unauthorized, got %d", rec.Code)
	}
}

func TestAuthMiddleware_StrictMode_PublicRouteBypass(t *testing.T) {
	hmacVerifier := auth.NewHMACVerifier("secret-key-1234567890123456", "", "")
	middleware := NewAuthMiddleware(AuthConfig{
		Verifier:    hmacVerifier,
		DevMode:     false,
		PublicPaths: []string{"/health", "/metrics"},
	})

	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/health", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Expected status 200 for public route, got %d", rec.Code)
	}
}

func TestAuthMiddleware_JITSyncWithIdentityCache(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open sqlmock: %v", err)
	}
	defer db.Close()

	userRepo := repository.NewUserRepository(db)
	cache := auth.NewIdentityCache(1 * time.Hour)
	secret := "secret-key-1234567890123456"
	hmacVerifier := auth.NewHMACVerifier(secret, "", "")

	identity := &domain.Identity{
		UserID:       "usr_jit_123",
		Email:        "jit@example.com",
		DisplayName:  "JIT User",
		AuthProvider: "hmac",
	}

	tokenStr, err := hmacVerifier.GenerateToken(identity, 1*time.Hour)
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}

	middleware := NewAuthMiddleware(AuthConfig{
		Verifier: hmacVerifier,
		UserRepo: userRepo,
		Cache:    cache,
		DevMode:  false,
	})

	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Request 1: Should execute UpsertUser and mark in cache
	mock.ExpectExec("INSERT INTO users").
		WithArgs(
			identity.UserID,
			identity.Email,
			identity.DisplayName,
			identity.AuthProvider,
			identity.EmailVerified,
			true,
		).
		WillReturnResult(sqlmock.NewResult(1, 1))

	req1 := httptest.NewRequest("GET", "/v1/pets", nil)
	req1.Header.Set("Authorization", "Bearer "+tokenStr)
	rec1 := httptest.NewRecorder()

	handler.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("Request 1 failed: status %d", rec1.Code)
	}

	// Request 2: User is now in cache, should NOT execute any SQL query
	req2 := httptest.NewRequest("GET", "/v1/pets", nil)
	req2.Header.Set("Authorization", "Bearer "+tokenStr)
	rec2 := httptest.NewRecorder()

	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("Request 2 failed: status %d", rec2.Code)
	}

	// Verify that mock received exactly 1 SQL execution, not 2!
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Expectations error: %v", err)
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
