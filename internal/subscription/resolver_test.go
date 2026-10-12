package subscription

import (
	"context"
	"testing"
	"time"

	"elephas/internal/domain"
	"elephas/internal/repository"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestEntitlementResolver_ResolveEntitlements_FreeDefault(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	defer db.Close()

	subRepo := repository.NewSubscriptionRepository(db)
	catalogRepo := repository.NewTierCatalogRepository(db)
	usageRepo := repository.NewUsageCounterRepository(db)
	userRepo := repository.NewUserRepository(db)

	resolver := NewEntitlementResolver(subRepo, catalogRepo, usageRepo, userRepo)
	now := time.Now()

	// 1. No active subscriptions for user
	mock.ExpectQuery("SELECT id::text, user_id, source, tier").
		WithArgs("usr_free_user").
		WillReturnRows(sqlmock.NewRows([]string{"id"}))

	// 2. Query limits for free tier
	limitsRows := sqlmock.NewRows([]string{
		"tier_id", "feature_key", "limit_kind", "limit_value", "window_type", "description", "created_at", "updated_at",
	}).
		AddRow("free", "clinical_report_view", "feature_access", 0, "none", "", now, now).
		AddRow("free", "clinical_pdf_export", "feature_access", 0, "none", "", now, now).
		AddRow("free", "daily_check_ins", "usage_quota", 1, "daily", "", now, now).
		AddRow("free", "max_pets", "capacity", 1, "none", "", now, now)

	mock.ExpectQuery("SELECT tier_id, feature_key").
		WithArgs("free").
		WillReturnRows(limitsRows)

	// 3. User timezone
	mock.ExpectQuery("SELECT timezone FROM users").
		WithArgs("usr_free_user").
		WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow("UTC"))

	// 4. Usage summary
	mock.ExpectQuery("SELECT feature_key, SUM").
		WillReturnRows(sqlmock.NewRows([]string{"feature_key", "total"}))

	snap, err := resolver.ResolveEntitlements(context.Background(), "usr_free_user")
	if err != nil {
		t.Fatalf("ResolveEntitlements failed: %v", err)
	}

	if snap.Tier != domain.TierFree {
		t.Errorf("expected tier %s, got %s", domain.TierFree, snap.Tier)
	}
	if snap.Features["clinical_report_view"] != false {
		t.Errorf("expected clinical_report_view to be false on free tier")
	}
	if snap.Features["clinical_pdf_export"] != false {
		t.Errorf("expected clinical_pdf_export to be false on free tier")
	}
	if snap.Quotas["daily_check_ins"].Allowed != 1 {
		t.Errorf("expected daily_check_ins quota 1, got %d", snap.Quotas["daily_check_ins"].Allowed)
	}
	if snap.Capacities["max_pets"] != 1 {
		t.Errorf("expected max_pets capacity 1, got %d", snap.Capacities["max_pets"])
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}

func TestEntitlementResolver_ResolveEntitlements_CalmFullReportAccess(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	defer db.Close()

	subRepo := repository.NewSubscriptionRepository(db)
	catalogRepo := repository.NewTierCatalogRepository(db)
	usageRepo := repository.NewUsageCounterRepository(db)
	userRepo := repository.NewUserRepository(db)

	resolver := NewEntitlementResolver(subRepo, catalogRepo, usageRepo, userRepo)
	now := time.Now()
	future := now.Add(30 * 24 * time.Hour)

	// 1. Active Calm subscription
	subsRows := sqlmock.NewRows([]string{
		"id", "user_id", "source", "tier", "product_id", "original_transaction_id",
		"status", "starts_at", "expires_at", "grace_period_expires_at", "cancelled_at",
		"comp_reason", "campaign_id", "environment", "created_at", "updated_at",
	}).AddRow(
		"sub_calm_1", "usr_calm_user", "appstore", "tier1", "com.therapet.tier1.monthly", "tx_1",
		"active", now, future, nil, nil, nil, nil, "production", now, now,
	)

	mock.ExpectQuery("SELECT id::text, user_id, source, tier").
		WithArgs("usr_calm_user").
		WillReturnRows(subsRows)

	// 2. Calm limits: report view and pdf export are both 1 (Full Access!)
	limitsRows := sqlmock.NewRows([]string{
		"tier_id", "feature_key", "limit_kind", "limit_value", "window_type", "description", "created_at", "updated_at",
	}).
		AddRow("tier1", "clinical_report_view", "feature_access", 1, "none", "", now, now).
		AddRow("tier1", "clinical_pdf_export", "feature_access", 1, "none", "", now, now).
		AddRow("tier1", "specialist_dossier", "feature_access", 0, "none", "", now, now).
		AddRow("tier1", "daily_check_ins", "usage_quota", 2, "daily", "", now, now)

	mock.ExpectQuery("SELECT tier_id, feature_key").
		WithArgs("tier1").
		WillReturnRows(limitsRows)

	// 3. User timezone
	mock.ExpectQuery("SELECT timezone FROM users").
		WithArgs("usr_calm_user").
		WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow("UTC"))

	// 4. Usage summary
	mock.ExpectQuery("SELECT feature_key, SUM").
		WillReturnRows(sqlmock.NewRows([]string{"feature_key", "total"}))

	snap, err := resolver.ResolveEntitlements(context.Background(), "usr_calm_user")
	if err != nil {
		t.Fatalf("ResolveEntitlements failed: %v", err)
	}

	if snap.Tier != domain.TierCalm {
		t.Errorf("expected tier %s, got %s", domain.TierCalm, snap.Tier)
	}
	if !snap.Features["clinical_report_view"] {
		t.Errorf("expected clinical_report_view to be true on Calm tier")
	}
	if !snap.Features["clinical_pdf_export"] {
		t.Errorf("expected clinical_pdf_export to be true on Calm tier (no watermark/restriction)")
	}
	if snap.Features["specialist_dossier"] {
		t.Errorf("expected specialist_dossier to be locked on Calm tier (Tier 2 only)")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}
