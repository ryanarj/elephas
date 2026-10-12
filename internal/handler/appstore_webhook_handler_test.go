package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"elephas/internal/repository"
	"elephas/internal/subscription"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestAppStoreWebhookHandler_HandleWebhook(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	defer db.Close()

	notifRepo := repository.NewNotificationRepository(db)
	subRepo := repository.NewSubscriptionRepository(db)
	userRepo := repository.NewUserRepository(db)
	verifier, _ := subscription.NewDevMockStoreKitVerifier("development")
	processor := subscription.NewNotificationProcessor(notifRepo, subRepo, userRepo, verifier, nil)

	h := NewAppStoreWebhookHandler(processor)

	claims := subscription.AppStoreNotificationClaims{
		NotificationType: "TEST_NOTIFICATION",
		NotificationUUID: "notif_uuid_test_99",
	}
	jws := makeTestJWS(claims)

	// Save notification in inbox
	mock.ExpectQuery("INSERT INTO appstore_notifications").
		WithArgs(claims.NotificationUUID, claims.NotificationType, nil, "received", sqlmock.AnyArg()).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("row_id_1"))

	mock.ExpectExec("UPDATE appstore_notifications").
		WithArgs("processing", nil, claims.NotificationUUID).
		WillReturnResult(sqlmock.NewResult(1, 1))

	mock.ExpectExec("UPDATE appstore_notifications").
		WithArgs("processed", nil, claims.NotificationUUID).
		WillReturnResult(sqlmock.NewResult(1, 1))

	body, _ := json.Marshal(AppStoreNotificationRequest{SignedPayload: jws})
	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/appstore", bytes.NewReader(body))
	rec := httptest.NewRecorder()

	h.HandleWebhook(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rec.Code, rec.Body.String())
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}
