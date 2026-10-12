package repository

import (
	"context"
	"testing"
	"time"

	"elephas/internal/domain"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSubscriptionRepository_UpsertSubscription(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	defer db.Close()

	repo := NewSubscriptionRepository(db)
	now := time.Now()
	expires := now.Add(30 * 24 * time.Hour)

	sub := &domain.Subscription{
		ID:        "sub-uuid-1234",
		UserID:    "usr_test_123",
		Source:    domain.SubSourceAppStore,
		Tier:      domain.TierCalm,
		Status:    domain.SubStatusActive,
		StartsAt:  now,
		ExpiresAt: &expires,
	}

	mock.ExpectQuery("INSERT INTO subscriptions").
		WithArgs(
			sub.ID, sub.UserID, sub.Source, sub.Tier, sub.ProductID, sub.OriginalTransactionID,
			sub.Status, sub.StartsAt, sub.ExpiresAt, sub.GracePeriodExpiresAt, sub.CancelledAt,
			sub.CompReason, sub.CampaignID, sub.Environment,
		).
		WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).
			AddRow(sub.ID, now, now))

	err = repo.UpsertSubscription(context.Background(), sub)
	if err != nil {
		t.Fatalf("UpsertSubscription failed: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}

func TestSubscriptionRepository_GetActiveSubscriptions(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	defer db.Close()

	repo := NewSubscriptionRepository(db)
	now := time.Now()
	future := now.Add(30 * 24 * time.Hour)

	rows := sqlmock.NewRows([]string{
		"id", "user_id", "source", "tier", "product_id", "original_transaction_id",
		"status", "starts_at", "expires_at", "grace_period_expires_at", "cancelled_at",
		"comp_reason", "campaign_id", "environment", "created_at", "updated_at",
	}).AddRow(
		"sub-uuid-1", "usr_test_1", "appstore", "tier1", "com.therapet.tier1.monthly", "orig-tx-1",
		"active", now, future, nil, nil, nil, nil, "production", now, now,
	)

	mock.ExpectQuery("SELECT id::text, user_id, source, tier").
		WithArgs("usr_test_1").
		WillReturnRows(rows)

	subs, err := repo.GetActiveSubscriptionsByUserID(context.Background(), "usr_test_1")
	if err != nil {
		t.Fatalf("GetActiveSubscriptionsByUserID failed: %v", err)
	}

	if len(subs) != 1 {
		t.Fatalf("expected 1 active subscription, got %d", len(subs))
	}
	if subs[0].Tier != domain.TierCalm {
		t.Errorf("expected tier1, got %s", subs[0].Tier)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}
