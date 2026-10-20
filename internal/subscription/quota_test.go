package subscription

import (
	"context"
	"errors"
	"testing"
	"time"

	"elephas/internal/domain"
	"elephas/internal/repository"

	"github.com/DATA-DOG/go-sqlmock"
)

func newTestQuotaService(t *testing.T) (*QuotaService, *EntitlementResolver, sqlmock.Sqlmock, func()) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	subRepo := repository.NewSubscriptionRepository(db)
	catalogRepo := repository.NewTierCatalogRepository(db)
	usageRepo := repository.NewUsageCounterRepository(db)
	userRepo := repository.NewUserRepository(db)

	resolver := NewEntitlementResolver(subRepo, catalogRepo, usageRepo, userRepo)
	svc := NewQuotaService(usageRepo, userRepo, resolver)
	return svc, resolver, mock, func() { _ = db.Close() }
}

func TestQuotaService_GetWindow_TimezoneCalculations(t *testing.T) {
	t.Run("New York EDT calculation", func(t *testing.T) {
		svc, _, mock, cleanup := newTestQuotaService(t)
		defer cleanup()

		mock.ExpectQuery("SELECT timezone FROM users").
			WithArgs("usr_ny").
			WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow("America/New_York"))

		fixedTime := time.Date(2026, 10, 10, 14, 0, 0, 0, time.UTC)
		winStart, winEnd, resetsAt, err := svc.GetWindow(context.Background(), "usr_ny", fixedTime)
		if err != nil {
			t.Fatalf("GetWindow failed: %v", err)
		}

		loc, _ := time.LoadLocation("America/New_York")
		expectedStart := time.Date(2026, 10, 10, 0, 0, 0, 0, loc).UTC()
		expectedReset := time.Date(2026, 10, 11, 0, 0, 0, 0, loc).UTC()

		if !winStart.Equal(expectedStart) || !winEnd.Equal(expectedReset) || !resetsAt.Equal(expectedReset) {
			t.Errorf("got (%v, %v, %v), want (%v, %v, %v)", winStart, winEnd, resetsAt, expectedStart, expectedReset, expectedReset)
		}
	})

	t.Run("DST transition day in America/New_York (2026-11-01)", func(t *testing.T) {
		svc, _, mock, cleanup := newTestQuotaService(t)
		defer cleanup()

		mock.ExpectQuery("SELECT timezone FROM users").
			WithArgs("usr_dst").
			WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow("America/New_York"))

		dstDay := time.Date(2026, 11, 1, 15, 0, 0, 0, time.UTC)
		winStart, winEnd, _, err := svc.GetWindow(context.Background(), "usr_dst", dstDay)
		if err != nil {
			t.Fatalf("GetWindow failed: %v", err)
		}
		// Fall-back day in NY is 25 hours long
		if dur := winEnd.Sub(winStart); dur != 25*time.Hour {
			t.Errorf("expected 25h window on DST fall-back day, got %v", dur)
		}
	})

	t.Run("invalid timezone or DB error falls back to UTC", func(t *testing.T) {
		svc, _, mock, cleanup := newTestQuotaService(t)
		defer cleanup()

		mock.ExpectQuery("SELECT timezone FROM users").
			WithArgs("usr_bad_tz").
			WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow("Mars/Olympus_Mons"))

		fixedTime := time.Date(2026, 10, 10, 14, 30, 0, 0, time.UTC)
		winStart, winEnd, _, err := svc.GetWindow(context.Background(), "usr_bad_tz", fixedTime)
		if err != nil {
			t.Fatalf("GetWindow failed: %v", err)
		}
		if winStart.Hour() != 0 || winEnd.Sub(winStart) != 24*time.Hour {
			t.Errorf("expected UTC 24h window starting at 00:00, got %v -> %v", winStart, winEnd)
		}
	})
}

// TestQuotaService_CheckQuota_ByTier tests non-mutating CheckQuota across Free, Calm, and Thrive for daily_check_ins and ai_messages.
func TestQuotaService_CheckQuota_ByTier(t *testing.T) {
	cases := []struct {
		name        string
		tier        string
		subs        []domain.Subscription
		featureKey  string
		currentUsed int
		wantAllowed bool
		wantLimit   int
	}{
		// Essentials (free): daily_check_ins=1, ai_messages=3
		{name: "Free daily_check_ins 0/1 allowed", tier: domain.TierFree, featureKey: "daily_check_ins", currentUsed: 0, wantAllowed: true, wantLimit: 1},
		{name: "Free daily_check_ins 1/1 exhausted", tier: domain.TierFree, featureKey: "daily_check_ins", currentUsed: 1, wantAllowed: false, wantLimit: 1},
		{name: "Free ai_messages 2/3 allowed", tier: domain.TierFree, featureKey: "ai_messages", currentUsed: 2, wantAllowed: true, wantLimit: 3},
		{name: "Free ai_messages 3/3 exhausted", tier: domain.TierFree, featureKey: "ai_messages", currentUsed: 3, wantAllowed: false, wantLimit: 3},

		// Calm (tier1): daily_check_ins=2, ai_messages=20
		{name: "Calm daily_check_ins 1/2 allowed", tier: domain.TierCalm, subs: []domain.Subscription{makeSub(domain.TierCalm, domain.SubStatusActive)}, featureKey: "daily_check_ins", currentUsed: 1, wantAllowed: true, wantLimit: 2},
		{name: "Calm daily_check_ins 2/2 exhausted", tier: domain.TierCalm, subs: []domain.Subscription{makeSub(domain.TierCalm, domain.SubStatusActive)}, featureKey: "daily_check_ins", currentUsed: 2, wantAllowed: false, wantLimit: 2},
		{name: "Calm ai_messages 19/20 allowed", tier: domain.TierCalm, subs: []domain.Subscription{makeSub(domain.TierCalm, domain.SubStatusActive)}, featureKey: "ai_messages", currentUsed: 19, wantAllowed: true, wantLimit: 20},
		{name: "Calm ai_messages 20/20 exhausted", tier: domain.TierCalm, subs: []domain.Subscription{makeSub(domain.TierCalm, domain.SubStatusActive)}, featureKey: "ai_messages", currentUsed: 20, wantAllowed: false, wantLimit: 20},

		// Thrive (tier2): daily_check_ins=-1 (unlimited), ai_messages=100
		{name: "Thrive daily_check_ins unlimited (-1) always allowed", tier: domain.TierThrive, subs: []domain.Subscription{makeSub(domain.TierThrive, domain.SubStatusActive)}, featureKey: "daily_check_ins", currentUsed: 99, wantAllowed: true, wantLimit: -1},
		{name: "Thrive ai_messages 99/100 allowed", tier: domain.TierThrive, subs: []domain.Subscription{makeSub(domain.TierThrive, domain.SubStatusActive)}, featureKey: "ai_messages", currentUsed: 99, wantAllowed: true, wantLimit: 100},
		{name: "Thrive ai_messages 100/100 exhausted", tier: domain.TierThrive, subs: []domain.Subscription{makeSub(domain.TierThrive, domain.SubStatusActive)}, featureKey: "ai_messages", currentUsed: 100, wantAllowed: false, wantLimit: 100},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, _, mock, cleanup := newTestQuotaService(t)
			defer cleanup()

			userID := "usr_check_" + tc.tier
			expectResolve(mock, userID, tc.subs, tc.tier, "UTC", nil)

			// GetWindow timezone query
			mock.ExpectQuery("SELECT timezone FROM users").
				WithArgs(userID).
				WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow("UTC"))

			if tc.wantLimit != -1 {
				mock.ExpectQuery("SELECT count FROM usage_counters").
					WithArgs(userID, tc.featureKey, "pet_1", sqlmock.AnyArg()).
					WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(tc.currentUsed))
			}

			allowed, status, err := svc.CheckQuota(context.Background(), userID, tc.featureKey, "pet_1")
			if err != nil {
				t.Fatalf("CheckQuota failed: %v", err)
			}
			if allowed != tc.wantAllowed {
				t.Errorf("allowed = %v, want %v", allowed, tc.wantAllowed)
			}
			if status.Allowed != tc.wantLimit {
				t.Errorf("status.Allowed = %d, want %d", status.Allowed, tc.wantLimit)
			}
			if tc.wantLimit != -1 && status.Used != tc.currentUsed {
				t.Errorf("status.Used = %d, want %d", status.Used, tc.currentUsed)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unfulfilled expectations: %v", err)
			}
		})
	}
}

// TestQuotaService_ConsumeQuota_ByTier tests atomic quota consumption at and over the limit for each tier.
func TestQuotaService_ConsumeQuota_ByTier(t *testing.T) {
	cases := []struct {
		name          string
		tier          string
		subs          []domain.Subscription
		featureKey    string
		returnedCount int // count returned by INSERT ... RETURNING count
		wantAllowed   bool
		wantLimit     int
		wantUsed      int
	}{
		// Free tier
		{name: "Free 1st check-in allowed (1/1)", tier: domain.TierFree, featureKey: "daily_check_ins", returnedCount: 1, wantAllowed: true, wantLimit: 1, wantUsed: 1},
		{name: "Free 2nd check-in denied (1/1)", tier: domain.TierFree, featureKey: "daily_check_ins", returnedCount: 2, wantAllowed: false, wantLimit: 1, wantUsed: 1},
		{name: "Free 3rd AI message allowed (3/3)", tier: domain.TierFree, featureKey: "ai_messages", returnedCount: 3, wantAllowed: true, wantLimit: 3, wantUsed: 3},
		{name: "Free 4th AI message denied (3/3)", tier: domain.TierFree, featureKey: "ai_messages", returnedCount: 4, wantAllowed: false, wantLimit: 3, wantUsed: 3},

		// Calm tier
		{name: "Calm 2nd check-in allowed (2/2)", tier: domain.TierCalm, subs: []domain.Subscription{makeSub(domain.TierCalm, domain.SubStatusActive)}, featureKey: "daily_check_ins", returnedCount: 2, wantAllowed: true, wantLimit: 2, wantUsed: 2},
		{name: "Calm 3rd check-in denied (2/2)", tier: domain.TierCalm, subs: []domain.Subscription{makeSub(domain.TierCalm, domain.SubStatusActive)}, featureKey: "daily_check_ins", returnedCount: 3, wantAllowed: false, wantLimit: 2, wantUsed: 2},
		{name: "Calm 20th AI message allowed (20/20)", tier: domain.TierCalm, subs: []domain.Subscription{makeSub(domain.TierCalm, domain.SubStatusActive)}, featureKey: "ai_messages", returnedCount: 20, wantAllowed: true, wantLimit: 20, wantUsed: 20},
		{name: "Calm 21st AI message denied (20/20)", tier: domain.TierCalm, subs: []domain.Subscription{makeSub(domain.TierCalm, domain.SubStatusActive)}, featureKey: "ai_messages", returnedCount: 21, wantAllowed: false, wantLimit: 20, wantUsed: 20},

		// Thrive tier
		{name: "Thrive 50th check-in allowed (-1 unlimited)", tier: domain.TierThrive, subs: []domain.Subscription{makeSub(domain.TierThrive, domain.SubStatusActive)}, featureKey: "daily_check_ins", returnedCount: 50, wantAllowed: true, wantLimit: -1, wantUsed: 50},
		{name: "Thrive 100th AI message allowed (100/100)", tier: domain.TierThrive, subs: []domain.Subscription{makeSub(domain.TierThrive, domain.SubStatusActive)}, featureKey: "ai_messages", returnedCount: 100, wantAllowed: true, wantLimit: 100, wantUsed: 100},
		{name: "Thrive 101st AI message denied (100/100)", tier: domain.TierThrive, subs: []domain.Subscription{makeSub(domain.TierThrive, domain.SubStatusActive)}, featureKey: "ai_messages", returnedCount: 101, wantAllowed: false, wantLimit: 100, wantUsed: 100},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, _, mock, cleanup := newTestQuotaService(t)
			defer cleanup()

			userID := "usr_consume_" + tc.tier
			expectResolve(mock, userID, tc.subs, tc.tier, "UTC", nil)

			mock.ExpectQuery("SELECT timezone FROM users").
				WithArgs(userID).
				WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow("UTC"))

			mock.ExpectBegin()
			mock.ExpectQuery("INSERT INTO usage_counters").
				WithArgs(userID, tc.featureKey, "", sqlmock.AnyArg(), sqlmock.AnyArg(), 1).
				WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(tc.returnedCount))
			if tc.wantAllowed {
				mock.ExpectCommit()
			} else {
				mock.ExpectRollback()
			}

			allowed, status, err := svc.ConsumeQuota(context.Background(), userID, tc.featureKey, "", 1)
			if err != nil {
				t.Fatalf("ConsumeQuota failed: %v", err)
			}
			if allowed != tc.wantAllowed {
				t.Errorf("allowed = %v, want %v", allowed, tc.wantAllowed)
			}
			if status.Allowed != tc.wantLimit {
				t.Errorf("status.Allowed = %d, want %d", status.Allowed, tc.wantLimit)
			}
			if status.Used != tc.wantUsed {
				t.Errorf("status.Used = %d, want %d", status.Used, tc.wantUsed)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unfulfilled expectations: %v", err)
			}
		})
	}
}

// TestQuotaService_ReserveAndFinalize tests async reservation and finalization across tiers.
func TestQuotaService_ReserveAndFinalize(t *testing.T) {
	t.Run("ReserveQuota within limit vs exceeded on Free tier", func(t *testing.T) {
		svc, _, mock, cleanup := newTestQuotaService(t)
		defer cleanup()

		userID := "usr_res_free"
		expectResolve(mock, userID, nil, domain.TierFree, "UTC", nil)

		// 1st reservation: allowed (count=3 <= limit=3)
		mock.ExpectQuery("SELECT timezone FROM users").
			WithArgs(userID).
			WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow("UTC"))
		mock.ExpectBegin()
		mock.ExpectQuery("INSERT INTO usage_counters").
			WithArgs(userID, "ai_messages", "", sqlmock.AnyArg(), sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
		mock.ExpectCommit()

		allowed, resetsAt, err := svc.ReserveQuota(context.Background(), userID, "ai_messages", "")
		if err != nil || !allowed || resetsAt.IsZero() {
			t.Fatalf("expected reservation allowed, got allowed=%v, err=%v", allowed, err)
		}

		// 2nd reservation (cached entitlements): denied (count=4 > limit=3)
		mock.ExpectQuery("SELECT timezone FROM users").
			WithArgs(userID).
			WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow("UTC"))
		mock.ExpectBegin()
		mock.ExpectQuery("INSERT INTO usage_counters").
			WithArgs(userID, "ai_messages", "", sqlmock.AnyArg(), sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(4))
		mock.ExpectRollback()

		allowed2, _, err := svc.ReserveQuota(context.Background(), userID, "ai_messages", "")
		if err != nil || allowed2 {
			t.Fatalf("expected reservation denied at 4/3, got allowed=%v, err=%v", allowed2, err)
		}

		// Finalize success=true and success=false
		mock.ExpectQuery("SELECT timezone FROM users").
			WithArgs(userID).
			WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow("UTC"))
		mock.ExpectExec("UPDATE usage_counters SET reserved = GREATEST").
			WithArgs(userID, "ai_messages", "", sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(0, 1))
		if err := svc.FinalizeQuota(context.Background(), userID, "ai_messages", "", true); err != nil {
			t.Fatalf("FinalizeQuota(true) failed: %v", err)
		}

		mock.ExpectQuery("SELECT timezone FROM users").
			WithArgs(userID).
			WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow("UTC"))
		mock.ExpectExec("UPDATE usage_counters SET count = GREATEST").
			WithArgs(userID, "ai_messages", "", sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(0, 1))
		if err := svc.FinalizeQuota(context.Background(), userID, "ai_messages", "", false); err != nil {
			t.Fatalf("FinalizeQuota(false) failed: %v", err)
		}
	})

	t.Run("ReserveQuota on Thrive unlimited feature (-1) succeeds without DB write", func(t *testing.T) {
		svc, _, mock, cleanup := newTestQuotaService(t)
		defer cleanup()

		userID := "usr_res_thrive"
		thriveSub := makeSub(domain.TierThrive, domain.SubStatusActive, withUser(userID))
		expectResolve(mock, userID, []domain.Subscription{thriveSub}, domain.TierThrive, "UTC", nil)

		mock.ExpectQuery("SELECT timezone FROM users").
			WithArgs(userID).
			WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow("UTC"))

		allowed, resetsAt, err := svc.ReserveQuota(context.Background(), userID, "daily_check_ins", "pet_1")
		if err != nil || !allowed || resetsAt.IsZero() {
			t.Fatalf("expected unlimited ReserveQuota to succeed, got allowed=%v, err=%v", allowed, err)
		}
	})
}

// TestQuotaService_FailClosedOnUnconfiguredOrError verifies fail-closed behavior.
func TestQuotaService_FailClosedOnUnconfiguredOrError(t *testing.T) {
	svc, _, mock, cleanup := newTestQuotaService(t)
	defer cleanup()

	userID := "usr_unconf"
	expectResolve(mock, userID, nil, domain.TierFree, "UTC", nil)

	if allowed, _, err := svc.CheckQuota(context.Background(), userID, "unknown_quota_key", ""); err == nil || allowed {
		t.Errorf("expected CheckQuota to fail closed on unconfigured quota key")
	}
	if allowed, _, err := svc.ConsumeQuota(context.Background(), userID, "unknown_quota_key", "", 1); err == nil || allowed {
		t.Errorf("expected ConsumeQuota to fail closed on unconfigured quota key")
	}
	if allowed, _, err := svc.ReserveQuota(context.Background(), userID, "unknown_quota_key", ""); err == nil || allowed {
		t.Errorf("expected ReserveQuota to fail closed on unconfigured quota key")
	}

	// Resolver error propagates
	mock.ExpectQuery("SELECT id::text, user_id, source, tier").
		WithArgs("usr_db_err").
		WillReturnError(errors.New("db down"))
	if _, _, err := svc.ConsumeQuota(context.Background(), "usr_db_err", "daily_check_ins", "", 1); err == nil {
		t.Errorf("expected ConsumeQuota to fail when resolver fails")
	}

	// ResolveTier returns cached tier or falls back to TierFree on error/nil resolver
	if got := svc.ResolveTier(context.Background(), userID); got != domain.TierFree {
		t.Errorf("ResolveTier(%q) = %q, want %q", userID, got, domain.TierFree)
	}
	nilSvc := NewQuotaService(nil, nil, nil)
	if got := nilSvc.ResolveTier(context.Background(), "any"); got != domain.TierFree {
		t.Errorf("nil resolver ResolveTier = %q, want %q", got, domain.TierFree)
	}
}
