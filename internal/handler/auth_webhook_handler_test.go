package handler

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"elephas/internal/auth"
	"elephas/internal/domain"
	"elephas/internal/repository"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestAuthWebhookHandler_UserCreated(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open sqlmock: %v", err)
	}
	defer db.Close()

	userRepo := repository.NewUserRepository(db)
	cache := auth.NewIdentityCache(0)
	secret := "webhook-secret-999"

	handler := NewAuthWebhookHandler(userRepo, cache, secret)

	event := WebhookEvent{
		Type: "user.created",
		Data: domain.User{
			UserID:        "usr_wh_1",
			Email:         "wh@example.com",
			DisplayName:   "Webhook User",
			AuthProvider:  "clerk",
			EmailVerified: true,
		},
	}

	payload, _ := json.Marshal(event)

	// Compute HMAC signature
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	sig := hex.EncodeToString(mac.Sum(nil))

	mock.ExpectExec("INSERT INTO users").
		WithArgs(
			event.Data.UserID,
			event.Data.Email,
			event.Data.DisplayName,
			event.Data.AuthProvider,
			event.Data.EmailVerified,
			true,
		).
		WillReturnResult(sqlmock.NewResult(1, 1))

	req := httptest.NewRequest("POST", "/v1/webhooks/auth", bytes.NewReader(payload))
	req.Header.Set("X-Webhook-Signature", sig)
	rec := httptest.NewRecorder()

	handler.HandleWebhook(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d. Body: %s", rec.Code, rec.Body.String())
	}

	if !cache.IsSynced("usr_wh_1") {
		t.Errorf("Expected user to be marked synced in cache")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unfulfilled expectations: %v", err)
	}
}

func TestAuthWebhookHandler_InvalidSignature(t *testing.T) {
	handler := NewAuthWebhookHandler(nil, nil, "valid-secret")

	req := httptest.NewRequest("POST", "/v1/webhooks/auth", bytes.NewReader([]byte(`{"type":"user.created"}`)))
	req.Header.Set("X-Webhook-Signature", "tampered-signature")
	rec := httptest.NewRecorder()

	handler.HandleWebhook(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("Expected status 401 Unauthorized, got %d", rec.Code)
	}
}

func TestAuthWebhookHandler_UserDeleted(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open sqlmock: %v", err)
	}
	defer db.Close()

	userRepo := repository.NewUserRepository(db)
	cache := auth.NewIdentityCache(0)
	cache.MarkSynced("usr_wh_delete")

	handler := NewAuthWebhookHandler(userRepo, cache, "") // No secret verification

	event := WebhookEvent{
		Type: "user.deleted",
		Data: domain.User{
			UserID: "usr_wh_delete",
		},
	}
	payload, _ := json.Marshal(event)

	mock.ExpectExec("DELETE FROM users WHERE user_id =").
		WithArgs("usr_wh_delete").
		WillReturnResult(sqlmock.NewResult(1, 1))

	req := httptest.NewRequest("POST", "/v1/webhooks/auth", bytes.NewReader(payload))
	rec := httptest.NewRecorder()

	handler.HandleWebhook(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK, got %d", rec.Code)
	}

	if cache.IsSynced("usr_wh_delete") {
		t.Errorf("Expected user to be evicted from cache after deletion")
	}
}
