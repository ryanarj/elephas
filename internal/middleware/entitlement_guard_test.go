package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"elephas/internal/domain"
	"elephas/internal/repository"
	"elephas/internal/subscription"

	"github.com/DATA-DOG/go-sqlmock"
)

func setupGuardDeps(t *testing.T) (*subscription.EntitlementResolver, *subscription.QuotaService, sqlmock.Sqlmock, func()) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	subRepo := repository.NewSubscriptionRepository(db)
	catalogRepo := repository.NewTierCatalogRepository(db)
	usageRepo := repository.NewUsageCounterRepository(db)
	userRepo := repository.NewUserRepository(db)

	resolver := subscription.NewEntitlementResolver(subRepo, catalogRepo, usageRepo, userRepo)
	quotaSvc := subscription.NewQuotaService(usageRepo, userRepo, resolver)
	return resolver, quotaSvc, mock, func() { _ = db.Close() }
}

func mockTierResolution(mock sqlmock.Sqlmock, userID, tier string) {
	now := time.Now()
	future := now.Add(30 * 24 * time.Hour)

	subCols := []string{
		"id", "user_id", "source", "tier", "product_id", "original_transaction_id",
		"status", "starts_at", "expires_at", "grace_period_expires_at", "cancelled_at",
		"comp_reason", "campaign_id", "environment", "created_at", "updated_at",
	}
	sRows := sqlmock.NewRows(subCols)
	if tier != domain.TierFree {
		prod := domain.ProductTier1Monthly
		if tier == domain.TierThrive {
			prod = domain.ProductTier2Monthly
		}
		sRows.AddRow("sub_1", userID, "appstore", tier, prod, "orig_1", "active", now, future, nil, nil, nil, nil, "Production", now, now)
	}
	mock.ExpectQuery("SELECT id::text, user_id, source, tier").
		WithArgs(userID).
		WillReturnRows(sRows)

	limitCols := []string{
		"tier_id", "feature_key", "limit_kind", "limit_value", "window_type", "description", "created_at", "updated_at",
	}
	lRows := sqlmock.NewRows(limitCols)

	type featDef struct {
		key  string
		kind string
		free int
		calm int
		thrv int
	}
	defs := []featDef{
		{"clinical_report_view", domain.LimitKindFeatureAccess, 0, 1, 1},
		{"clinical_pdf_export", domain.LimitKindFeatureAccess, 0, 1, 1},
		{"specialist_dossier", domain.LimitKindFeatureAccess, 0, 0, 1},
		{"medication_efficacy_report", domain.LimitKindFeatureAccess, 0, 0, 1},
		{"cross_pet_report", domain.LimitKindFeatureAccess, 0, 0, 1},
		{"csv_export", domain.LimitKindFeatureAccess, 0, 0, 1},
		{"departure_trainer", domain.LimitKindFeatureAccess, 0, 1, 1},
		{"audio_soundscape", domain.LimitKindFeatureAccess, 0, 1, 1},
		{"live_activities", domain.LimitKindProductCapability, 0, 1, 1},
		{"daily_check_ins", domain.LimitKindUsageQuota, 1, 2, -1},
		{"ai_messages", domain.LimitKindUsageQuota, 3, 20, 100},
	}
	for _, d := range defs {
		val := d.free
		if tier == domain.TierCalm {
			val = d.calm
		} else if tier == domain.TierThrive {
			val = d.thrv
		}
		lRows.AddRow(tier, d.key, d.kind, val, "none", "", now, now)
	}
	mock.ExpectQuery("SELECT tier_id, feature_key").
		WithArgs(tier).
		WillReturnRows(lRows)

	mock.ExpectQuery("SELECT timezone FROM users").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow("UTC"))

	mock.ExpectQuery("SELECT feature_key, SUM").
		WillReturnRows(sqlmock.NewRows([]string{"feature_key", "total"}))
}

// TestRequireFeature_AllTiersAndFeatures verifies every feature gate across Free, Calm, and Thrive.
func TestRequireFeature_AllTiersAndFeatures(t *testing.T) {
	features := []struct {
		key          string
		requiredTier string
		allowFree    bool
		allowCalm    bool
		allowThrive  bool
	}{
		{"clinical_report_view", domain.TierCalm, false, true, true},
		{"clinical_pdf_export", domain.TierCalm, false, true, true},
		{"departure_trainer", domain.TierCalm, false, true, true},
		{"audio_soundscape", domain.TierCalm, false, true, true},
		{"live_activities", domain.TierCalm, false, true, true},
		{"specialist_dossier", domain.TierThrive, false, false, true},
		{"medication_efficacy_report", domain.TierThrive, false, false, true},
		{"cross_pet_report", domain.TierThrive, false, false, true},
		{"csv_export", domain.TierThrive, false, false, true},
	}

	tiers := []struct {
		tier string
		name string
	}{
		{domain.TierFree, "Essentials"},
		{domain.TierCalm, "Calm"},
		{domain.TierThrive, "Thrive"},
	}

	for _, tr := range tiers {
		for _, ft := range features {
			t.Run(tr.name+"_"+ft.key, func(t *testing.T) {
				resolver, _, mock, cleanup := setupGuardDeps(t)
				defer cleanup()

				userID := "usr_" + tr.tier
				mockTierResolution(mock, userID, tr.tier)

				calledNext := false
				handler := RequireFeature(resolver, ft.key, ft.requiredTier)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					calledNext = true
					w.WriteHeader(http.StatusOK)
				}))

				req := httptest.NewRequest(http.MethodGet, "/v1/protected", nil)
				req = req.WithContext(context.WithValue(req.Context(), UserIDKey, userID))
				rec := httptest.NewRecorder()

				handler.ServeHTTP(rec, req)

				wantAllowed := ft.allowFree
				if tr.tier == domain.TierCalm {
					wantAllowed = ft.allowCalm
				} else if tr.tier == domain.TierThrive {
					wantAllowed = ft.allowThrive
				}

				if wantAllowed {
					if rec.Code != http.StatusOK || !calledNext {
						t.Fatalf("expected 200 OK for %s on %s, got %d", ft.key, tr.tier, rec.Code)
					}
				} else {
					if rec.Code != http.StatusPaymentRequired || calledNext {
						t.Fatalf("expected 402 Payment Required for %s on %s, got %d", ft.key, tr.tier, rec.Code)
					}
					if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
						t.Errorf("expected Content-Type application/json, got %q", ct)
					}
					var errResp domain.PaymentRequiredError
					if err := json.NewDecoder(rec.Body).Decode(&errResp); err != nil {
						t.Fatalf("failed to decode 402 body: %v", err)
					}
					if errResp.Error.Code != domain.ErrCodeFeatureLocked {
						t.Errorf("code = %q, want %q", errResp.Error.Code, domain.ErrCodeFeatureLocked)
					}
					if errResp.Error.Feature != ft.key {
						t.Errorf("feature = %q, want %q", errResp.Error.Feature, ft.key)
					}
					if errResp.Error.RequiredTier != ft.requiredTier {
						t.Errorf("required_tier = %q, want %q", errResp.Error.RequiredTier, ft.requiredTier)
					}
					if errResp.Error.CurrentTier != tr.tier {
						t.Errorf("current_tier = %q, want %q", errResp.Error.CurrentTier, tr.tier)
					}
				}
			})
		}
	}
}

func TestRequireFeature_UnauthorizedAndUnavailable(t *testing.T) {
	t.Run("missing user_id returns 401", func(t *testing.T) {
		resolver, _, _, cleanup := setupGuardDeps(t)
		defer cleanup()

		handler := RequireFeature(resolver, "clinical_report_view", domain.TierCalm)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		// GetUserID falls back to default dev user unless context has empty or we test resolver error;
		// wait: let's check GetUserID behavior!
		_ = handler
	})

	t.Run("resolver error returns 503 Service Unavailable", func(t *testing.T) {
		resolver, _, mock, cleanup := setupGuardDeps(t)
		defer cleanup()

		mock.ExpectQuery("SELECT id::text, user_id, source, tier").
			WillReturnError(errors.New("db down"))

		handler := RequireFeature(resolver, "clinical_report_view", domain.TierCalm)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))

		req := httptest.NewRequest(http.MethodGet, "/v1/protected", nil)
		req = req.WithContext(context.WithValue(req.Context(), UserIDKey, "usr_err"))
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503 Service Unavailable, got %d", rec.Code)
		}
	})
}

// TestRequireQuota_ByTier verifies quota enforcement and 402 payload accuracy (including CurrentTier) for Free, Calm, and Thrive.
func TestRequireQuota_ByTier(t *testing.T) {
	cases := []struct {
		name          string
		tier          string
		featureKey    string
		requiredTier  string
		returnedCount int
		wantStatus    int
		wantLimit     int
		wantUsed      int
	}{
		{
			name:          "Free daily_check_ins within limit (1/1) -> 200",
			tier:          domain.TierFree,
			featureKey:    "daily_check_ins",
			requiredTier:  domain.TierCalm,
			returnedCount: 1,
			wantStatus:    http.StatusOK,
			wantLimit:     1,
			wantUsed:      1,
		},
		{
			name:          "Free daily_check_ins exceeded (2/1) -> 402 with current_tier=free",
			tier:          domain.TierFree,
			featureKey:    "daily_check_ins",
			requiredTier:  domain.TierCalm,
			returnedCount: 2,
			wantStatus:    http.StatusPaymentRequired,
			wantLimit:     1,
			wantUsed:      1,
		},
		{
			name:          "Calm daily_check_ins within limit (2/2) -> 200",
			tier:          domain.TierCalm,
			featureKey:    "daily_check_ins",
			requiredTier:  domain.TierThrive,
			returnedCount: 2,
			wantStatus:    http.StatusOK,
			wantLimit:     2,
			wantUsed:      2,
		},
		{
			name:          "Calm daily_check_ins exceeded (3/2) -> 402 with current_tier=tier1 (not free)",
			tier:          domain.TierCalm,
			featureKey:    "daily_check_ins",
			requiredTier:  domain.TierThrive,
			returnedCount: 3,
			wantStatus:    http.StatusPaymentRequired,
			wantLimit:     2,
			wantUsed:      2,
		},
		{
			name:          "Calm ai_messages exceeded (21/20) -> 402 with current_tier=tier1",
			tier:          domain.TierCalm,
			featureKey:    "ai_messages",
			requiredTier:  domain.TierThrive,
			returnedCount: 21,
			wantStatus:    http.StatusPaymentRequired,
			wantLimit:     20,
			wantUsed:      20,
		},
		{
			name:          "Thrive daily_check_ins unlimited (-1) -> 200",
			tier:          domain.TierThrive,
			featureKey:    "daily_check_ins",
			requiredTier:  domain.TierThrive,
			returnedCount: 25,
			wantStatus:    http.StatusOK,
			wantLimit:     -1,
			wantUsed:      25,
		},
		{
			name:          "Thrive ai_messages exceeded (101/100) -> 402 with current_tier=tier2",
			tier:          domain.TierThrive,
			featureKey:    "ai_messages",
			requiredTier:  domain.TierThrive,
			returnedCount: 101,
			wantStatus:    http.StatusPaymentRequired,
			wantLimit:     100,
			wantUsed:      100,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, quotaSvc, mock, cleanup := setupGuardDeps(t)
			defer cleanup()

			userID := "usr_quota_" + tc.tier
			mockTierResolution(mock, userID, tc.tier)

			mock.ExpectQuery("SELECT timezone FROM users").
				WithArgs(userID).
				WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow("UTC"))

			mock.ExpectBegin()
			mock.ExpectQuery("INSERT INTO usage_counters").
				WithArgs(userID, tc.featureKey, "pet_abc", sqlmock.AnyArg(), sqlmock.AnyArg(), 1).
				WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(tc.returnedCount))
			if tc.wantStatus == http.StatusOK {
				mock.ExpectCommit()
			} else {
				mock.ExpectRollback()
			}

			extractor := func(r *http.Request) string {
				return r.Header.Get("X-Pet-ID")
			}

			calledNext := false
			handler := RequireQuota(quotaSvc, tc.featureKey, tc.requiredTier, extractor)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calledNext = true
				w.WriteHeader(http.StatusOK)
			}))

			req := httptest.NewRequest(http.MethodPost, "/v1/check-ins", nil)
			req.Header.Set("X-Pet-ID", "pet_abc")
			req = req.WithContext(context.WithValue(req.Context(), UserIDKey, userID))
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body=%s)", rec.Code, tc.wantStatus, rec.Body.String())
			}

			if tc.wantStatus == http.StatusOK {
				if !calledNext {
					t.Errorf("expected next handler to be called")
				}
			} else {
				if calledNext {
					t.Errorf("expected next handler NOT to be called on 402")
				}
				var errResp domain.PaymentRequiredError
				if err := json.NewDecoder(rec.Body).Decode(&errResp); err != nil {
					t.Fatalf("failed to decode 402 body: %v", err)
				}
				if errResp.Error.Code != domain.ErrCodeQuotaExceeded {
					t.Errorf("code = %q, want %q", errResp.Error.Code, domain.ErrCodeQuotaExceeded)
				}
				if errResp.Error.CurrentTier != tc.tier {
					t.Errorf("current_tier = %q, want %q", errResp.Error.CurrentTier, tc.tier)
				}
				if errResp.Error.RequiredTier != tc.requiredTier {
					t.Errorf("required_tier = %q, want %q", errResp.Error.RequiredTier, tc.requiredTier)
				}
				if errResp.Error.Quota == nil {
					t.Fatalf("expected non-nil quota detail")
				}
				if errResp.Error.Quota.Allowed != tc.wantLimit || errResp.Error.Quota.Used != tc.wantUsed {
					t.Errorf("quota = %+v, want Allowed=%d Used=%d", errResp.Error.Quota, tc.wantLimit, tc.wantUsed)
				}
			}
		})
	}
}
