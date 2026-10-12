package subscription

import (
	"context"
	"testing"
	"time"

	"elephas/internal/repository"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestQuotaService_GetWindow_TimezoneCalculations(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	defer db.Close()

	userRepo := repository.NewUserRepository(db)
	svc := NewQuotaService(nil, userRepo, nil)

	// User in New York (EDT, UTC-4)
	mock.ExpectQuery("SELECT timezone FROM users").
		WithArgs("usr_ny").
		WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow("America/New_York"))

	// Test at 2026-10-10 14:00 UTC (10:00 AM EDT)
	fixedTime := time.Date(2026, 10, 10, 14, 0, 0, 0, time.UTC)

	winStart, winEnd, resetsAt, err := svc.GetWindow(context.Background(), "usr_ny", fixedTime)
	if err != nil {
		t.Fatalf("GetWindow failed: %v", err)
	}

	loc, _ := time.LoadLocation("America/New_York")
	expectedStart := time.Date(2026, 10, 10, 0, 0, 0, 0, loc).UTC()
	expectedReset := time.Date(2026, 10, 11, 0, 0, 0, 0, loc).UTC()

	if !winStart.Equal(expectedStart) {
		t.Errorf("expected winStart %v, got %v", expectedStart, winStart)
	}
	if !winEnd.Equal(expectedReset) {
		t.Errorf("expected winEnd %v, got %v", expectedReset, winEnd)
	}
	if !resetsAt.Equal(expectedReset) {
		t.Errorf("expected resetsAt %v, got %v", expectedReset, resetsAt)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}
