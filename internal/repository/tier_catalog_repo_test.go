package repository

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestTierCatalogRepository_ValidateCompleteness(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	defer db.Close()

	repo := NewTierCatalogRepository(db)
	now := time.Now()

	rows := sqlmock.NewRows([]string{
		"tier_id", "feature_key", "limit_kind", "limit_value", "window_type", "description", "created_at", "updated_at",
	}).
		AddRow("free", "daily_check_ins", "usage_quota", 1, "daily", "", now, now).
		AddRow("free", "ai_messages", "usage_quota", 3, "daily", "", now, now).
		AddRow("tier1", "daily_check_ins", "usage_quota", 2, "daily", "", now, now).
		AddRow("tier1", "ai_messages", "usage_quota", 20, "daily", "", now, now).
		AddRow("tier2", "daily_check_ins", "usage_quota", -1, "daily", "", now, now).
		AddRow("tier2", "ai_messages", "usage_quota", 100, "daily", "", now, now)

	mock.ExpectQuery("SELECT tier_id, feature_key").WillReturnRows(rows)

	err = repo.ValidateCompleteness(context.Background(), []string{"daily_check_ins", "ai_messages"})
	if err != nil {
		t.Fatalf("expected completeness validation to pass, got: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}

func TestTierCatalogRepository_ValidateCompleteness_MissingFeature(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	defer db.Close()

	repo := NewTierCatalogRepository(db)
	now := time.Now()

	// Missing ai_messages on Free tier
	rows := sqlmock.NewRows([]string{
		"tier_id", "feature_key", "limit_kind", "limit_value", "window_type", "description", "created_at", "updated_at",
	}).
		AddRow("free", "daily_check_ins", "usage_quota", 1, "daily", "", now, now).
		AddRow("tier1", "daily_check_ins", "usage_quota", 2, "daily", "", now, now).
		AddRow("tier1", "ai_messages", "usage_quota", 20, "daily", "", now, now).
		AddRow("tier2", "daily_check_ins", "usage_quota", -1, "daily", "", now, now).
		AddRow("tier2", "ai_messages", "usage_quota", 100, "daily", "", now, now)

	mock.ExpectQuery("SELECT tier_id, feature_key").WillReturnRows(rows)

	err = repo.ValidateCompleteness(context.Background(), []string{"daily_check_ins", "ai_messages"})
	if err == nil {
		t.Fatalf("expected completeness validation to fail when feature is missing")
	}
}
