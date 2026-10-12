package repository

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestUsageCounterRepository_ConsumeUsage_Allowed(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	defer db.Close()

	repo := NewUsageCounterRepository(db)
	now := time.Now()
	windowStart := now.Truncate(24 * time.Hour)
	windowEnd := windowStart.Add(24 * time.Hour)

	mock.ExpectBegin()
	mock.ExpectQuery("INSERT INTO usage_counters").
		WithArgs("usr_1", "daily_check_ins", "", windowStart, windowEnd, 1).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectCommit()

	count, allowed, err := repo.ConsumeUsage(context.Background(), "usr_1", "daily_check_ins", "", windowStart, windowEnd, 1, 1)
	if err != nil {
		t.Fatalf("ConsumeUsage failed: %v", err)
	}
	if !allowed {
		t.Errorf("expected allowed=true for count=1, limit=1")
	}
	if count != 1 {
		t.Errorf("expected count=1, got %d", count)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}

func TestUsageCounterRepository_ConsumeUsage_Exceeded(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	defer db.Close()

	repo := NewUsageCounterRepository(db)
	now := time.Now()
	windowStart := now.Truncate(24 * time.Hour)
	windowEnd := windowStart.Add(24 * time.Hour)

	mock.ExpectBegin()
	// Incrementing beyond limit=1 yields count=2
	mock.ExpectQuery("INSERT INTO usage_counters").
		WithArgs("usr_1", "daily_check_ins", "", windowStart, windowEnd, 1).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	mock.ExpectRollback()

	count, allowed, err := repo.ConsumeUsage(context.Background(), "usr_1", "daily_check_ins", "", windowStart, windowEnd, 1, 1)
	if err != nil {
		t.Fatalf("ConsumeUsage failed: %v", err)
	}
	if allowed {
		t.Errorf("expected allowed=false when limit is exceeded")
	}
	if count != 1 {
		t.Errorf("expected previous count=1, got %d", count)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}
