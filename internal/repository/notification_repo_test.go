package repository

import (
	"context"
	"encoding/json"
	"testing"

	"elephas/internal/domain"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestNotificationRepository_SaveNotification_New(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	defer db.Close()

	repo := NewNotificationRepository(db)
	payload := json.RawMessage(`{"notificationType":"SUBSCRIBED"}`)

	notif := &domain.AppStoreNotification{
		NotificationUUID: "notif-uuid-1234",
		NotificationType: "SUBSCRIBED",
		Payload:          payload,
	}

	mock.ExpectQuery("INSERT INTO appstore_notifications").
		WithArgs(notif.NotificationUUID, notif.NotificationType, notif.Subtype, domain.NotificationStatusReceived, notif.Payload).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("row-id-123"))

	isNew, err := repo.SaveNotification(context.Background(), notif)
	if err != nil {
		t.Fatalf("SaveNotification failed: %v", err)
	}
	if !isNew {
		t.Errorf("expected isNew=true for first-time notification")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}

func TestNotificationRepository_SaveNotification_Duplicate(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	defer db.Close()

	repo := NewNotificationRepository(db)
	payload := json.RawMessage(`{"notificationType":"SUBSCRIBED"}`)

	notif := &domain.AppStoreNotification{
		NotificationUUID: "notif-uuid-1234",
		NotificationType: "SUBSCRIBED",
		Payload:          payload,
	}

	// Duplicate row on conflict returns no rows
	mock.ExpectQuery("INSERT INTO appstore_notifications").
		WithArgs(notif.NotificationUUID, notif.NotificationType, notif.Subtype, domain.NotificationStatusReceived, notif.Payload).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))

	isNew, err := repo.SaveNotification(context.Background(), notif)
	if err != nil {
		t.Fatalf("SaveNotification failed: %v", err)
	}
	if isNew {
		t.Errorf("expected isNew=false for duplicate notification")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}
