package repository

import (
	"context"
	"strings"
	"testing"
	"time"

	"elephas/internal/domain"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestTierCatalogRepository_GetAllTiersAndLimits(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	defer db.Close()

	repo := NewTierCatalogRepository(db)
	now := time.Now()

	mock.ExpectQuery("SELECT tier_id, name, rank, description, created_at FROM tiers").
		WillReturnRows(sqlmock.NewRows([]string{"tier_id", "name", "rank", "description", "created_at"}).
			AddRow(domain.TierFree, "Essentials", 0, "Free tier", now).
			AddRow(domain.TierCalm, "Calm", 10, "Calm tier", now).
			AddRow(domain.TierThrive, "Thrive", 20, "Thrive tier", now))

	tiers, err := repo.GetAllTiers(context.Background())
	if err != nil {
		t.Fatalf("GetAllTiers failed: %v", err)
	}
	if len(tiers) != 3 || tiers[0].TierID != domain.TierFree || tiers[1].TierID != domain.TierCalm || tiers[2].TierID != domain.TierThrive {
		t.Errorf("unexpected tiers: %+v", tiers)
	}

	mock.ExpectQuery("SELECT tier_id, feature_key, limit_kind, limit_value").
		WithArgs(domain.TierCalm).
		WillReturnRows(sqlmock.NewRows([]string{
			"tier_id", "feature_key", "limit_kind", "limit_value", "window_type", "description", "created_at", "updated_at",
		}).
			AddRow(domain.TierCalm, "clinical_pdf_export", domain.LimitKindFeatureAccess, 1, "none", "", now, now).
			AddRow(domain.TierCalm, "daily_check_ins", domain.LimitKindUsageQuota, 2, "daily", "", now, now))

	limits, err := repo.GetTierLimitsByTier(context.Background(), domain.TierCalm)
	if err != nil {
		t.Fatalf("GetTierLimitsByTier failed: %v", err)
	}
	if len(limits) != 2 {
		t.Errorf("expected 2 limits, got %d", len(limits))
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}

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

func TestTierCatalogRepository_ValidateCompleteness_MissingFeaturePerTier(t *testing.T) {
	for _, missingTier := range []string{domain.TierFree, domain.TierCalm, domain.TierThrive} {
		t.Run("missing feature on "+missingTier, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("failed to open sqlmock: %v", err)
			}
			defer db.Close()

			repo := NewTierCatalogRepository(db)
			now := time.Now()

			rows := sqlmock.NewRows([]string{
				"tier_id", "feature_key", "limit_kind", "limit_value", "window_type", "description", "created_at", "updated_at",
			})
			for _, tier := range []string{domain.TierFree, domain.TierCalm, domain.TierThrive} {
				rows.AddRow(tier, "daily_check_ins", "usage_quota", 1, "daily", "", now, now)
				if tier != missingTier {
					rows.AddRow(tier, "ai_messages", "usage_quota", 3, "daily", "", now, now)
				}
			}

			mock.ExpectQuery("SELECT tier_id, feature_key").WillReturnRows(rows)

			err = repo.ValidateCompleteness(context.Background(), []string{"daily_check_ins", "ai_messages"})
			if err == nil || !strings.Contains(err.Error(), missingTier) {
				t.Fatalf("expected completeness error mentioning tier %q, got: %v", missingTier, err)
			}
		})
	}

	t.Run("missing entire tier fails closed", func(t *testing.T) {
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
			AddRow("tier1", "daily_check_ins", "usage_quota", 2, "daily", "", now, now)

		mock.ExpectQuery("SELECT tier_id, feature_key").WillReturnRows(rows)

		err = repo.ValidateCompleteness(context.Background(), []string{"daily_check_ins"})
		if err == nil || !strings.Contains(err.Error(), "tier2") {
			t.Fatalf("expected completeness error for missing tier2, got: %v", err)
		}
	})
}
