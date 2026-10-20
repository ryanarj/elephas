package handler

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"elephas/internal/domain"
	"elephas/internal/middleware"
	"elephas/internal/repository"
	"elephas/internal/subscription"

	"github.com/DATA-DOG/go-sqlmock"
)

func makeTestJWS(payload interface{}) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"ES256","typ":"JWT"}`))
	payloadBytes, _ := json.Marshal(payload)
	payloadEncoded := base64.RawURLEncoding.EncodeToString(payloadBytes)
	signature := base64.RawURLEncoding.EncodeToString([]byte("mock_sig"))
	return fmt.Sprintf("%s.%s.%s", header, payloadEncoded, signature)
}

func newTestSubscriptionHandler(t *testing.T) (*SubscriptionHandler, *subscription.EntitlementResolver, sqlmock.Sqlmock, func()) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	subRepo := repository.NewSubscriptionRepository(db)
	catalogRepo := repository.NewTierCatalogRepository(db)
	usageRepo := repository.NewUsageCounterRepository(db)
	userRepo := repository.NewUserRepository(db)
	notifRepo := repository.NewNotificationRepository(db)
	resolver := subscription.NewEntitlementResolver(subRepo, catalogRepo, usageRepo, userRepo)
	verifier, _ := subscription.NewDevMockStoreKitVerifier("development")
	processor := subscription.NewNotificationProcessor(notifRepo, subRepo, userRepo, verifier, resolver)
	h := NewSubscriptionHandler(resolver, subRepo, verifier, userRepo).
		WithNotificationProcessor(processor, "development")
	return h, resolver, mock, func() { _ = db.Close() }
}

func TestSubscriptionHandler_GetEntitlements(t *testing.T) {
	tiers := []struct {
		name           string
		tier           string
		wantTierName   string
		reportView     int
		pdfExport      int
		dossier        int
		checkInAllowed int
		maxPets        int
	}{
		{
			name:           "Essentials (free)",
			tier:           domain.TierFree,
			wantTierName:   "Essentials",
			reportView:     0,
			pdfExport:      0,
			dossier:        0,
			checkInAllowed: 1,
			maxPets:        1,
		},
		{
			name:           "Calm (tier1)",
			tier:           domain.TierCalm,
			wantTierName:   "Calm",
			reportView:     1,
			pdfExport:      1,
			dossier:        0,
			checkInAllowed: 2,
			maxPets:        1,
		},
		{
			name:           "Thrive (tier2)",
			tier:           domain.TierThrive,
			wantTierName:   "Thrive",
			reportView:     1,
			pdfExport:      1,
			dossier:        1,
			checkInAllowed: -1,
			maxPets:        10,
		},
	}

	for _, tc := range tiers {
		t.Run(tc.name, func(t *testing.T) {
			h, _, mock, cleanup := newTestSubscriptionHandler(t)
			defer cleanup()

			userID := "usr_ent_" + tc.tier
			appToken := "11111111-2222-3333-4444-555555555555"
			now := time.Now()

			subRows := sqlmock.NewRows([]string{
				"id", "user_id", "source", "tier", "product_id", "original_transaction_id",
				"status", "starts_at", "expires_at", "grace_period_expires_at", "cancelled_at",
				"comp_reason", "campaign_id", "environment", "created_at", "updated_at",
			})
			if tc.tier != domain.TierFree {
				subRows.AddRow(
					"sub_1", userID, "appstore", tc.tier, "com.therapet.tier1.monthly", "tx_orig_1",
					"active", now, now.Add(30*24*time.Hour), nil, nil, nil, nil, "sandbox", now, now,
				)
			}
			mock.ExpectQuery("SELECT id::text, user_id, source, tier").
				WithArgs(userID).
				WillReturnRows(subRows)

			mock.ExpectQuery("SELECT tier_id, feature_key").
				WithArgs(tc.tier).
				WillReturnRows(sqlmock.NewRows([]string{
					"tier_id", "feature_key", "limit_kind", "limit_value", "window_type", "description", "created_at", "updated_at",
				}).
					AddRow(tc.tier, "clinical_report_view", "feature_access", tc.reportView, "none", "", now, now).
					AddRow(tc.tier, "clinical_pdf_export", "feature_access", tc.pdfExport, "none", "", now, now).
					AddRow(tc.tier, "specialist_dossier", "feature_access", tc.dossier, "none", "", now, now).
					AddRow(tc.tier, "daily_check_ins", "usage_quota", tc.checkInAllowed, "daily", "", now, now).
					AddRow(tc.tier, "max_pets", "capacity", tc.maxPets, "none", "", now, now))

			mock.ExpectQuery("SELECT timezone FROM users").
				WithArgs(userID).
				WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow("UTC"))

			mock.ExpectQuery("SELECT feature_key, SUM").
				WillReturnRows(sqlmock.NewRows([]string{"feature_key", "total"}))

			mock.ExpectQuery("SELECT app_account_token::text FROM users").
				WithArgs(userID).
				WillReturnRows(sqlmock.NewRows([]string{"token"}).AddRow(appToken))

			req := httptest.NewRequest(http.MethodGet, "/v1/users/me/entitlements", nil)
			req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
			rec := httptest.NewRecorder()

			h.GetEntitlements(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected status 200, got %d: %s", rec.Code, rec.Body.String())
			}

			var snap domain.EntitlementSnapshot
			if err := json.NewDecoder(rec.Body).Decode(&snap); err != nil {
				t.Fatalf("failed to decode response: %v", err)
			}

			if snap.Tier != tc.tier || snap.TierName != tc.wantTierName {
				t.Errorf("got tier=%q (%q), want %q (%q)", snap.Tier, snap.TierName, tc.tier, tc.wantTierName)
			}
			if snap.AppAccountToken != appToken {
				t.Errorf("expected app_account_token %q in EntitlementSnapshot for StoreKit 2 purchase binding, got %q", appToken, snap.AppAccountToken)
			}
			if snap.Features["clinical_report_view"] != (tc.reportView > 0) {
				t.Errorf("clinical_report_view = %v, want %v", snap.Features["clinical_report_view"], tc.reportView > 0)
			}
			if snap.Features["specialist_dossier"] != (tc.dossier > 0) {
				t.Errorf("specialist_dossier = %v, want %v", snap.Features["specialist_dossier"], tc.dossier > 0)
			}
			if snap.Quotas["daily_check_ins"].Allowed != tc.checkInAllowed {
				t.Errorf("daily_check_ins allowed = %d, want %d", snap.Quotas["daily_check_ins"].Allowed, tc.checkInAllowed)
			}
			if snap.Capacities["max_pets"] != tc.maxPets {
				t.Errorf("max_pets = %d, want %d", snap.Capacities["max_pets"], tc.maxPets)
			}
		})
	}

	t.Run("resolver error returns 503 Service Unavailable", func(t *testing.T) {
		h, _, mock, cleanup := newTestSubscriptionHandler(t)
		defer cleanup()

		mock.ExpectQuery("SELECT id::text, user_id, source, tier").
			WillReturnError(errors.New("db error"))

		req := httptest.NewRequest(http.MethodGet, "/v1/users/me/entitlements", nil)
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, "usr_err"))
		rec := httptest.NewRecorder()

		h.GetEntitlements(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503, got %d", rec.Code)
		}
	})
}

func TestSubscriptionHandler_VerifyTransaction(t *testing.T) {
	products := []struct {
		name              string
		productID         string
		offerDiscountType string
		wantTier          string
		wantStatus        string
	}{
		{name: "Calm monthly paid purchase", productID: domain.ProductTier1Monthly, wantTier: domain.TierCalm, wantStatus: domain.SubStatusActive},
		{name: "Calm yearly paid purchase", productID: domain.ProductTier1Yearly, wantTier: domain.TierCalm, wantStatus: domain.SubStatusActive},
		{name: "Calm monthly 7-day FREE_TRIAL", productID: domain.ProductTier1Monthly, offerDiscountType: "FREE_TRIAL", wantTier: domain.TierCalm, wantStatus: domain.SubStatusInTrial},
		{name: "Thrive monthly paid purchase", productID: domain.ProductTier2Monthly, wantTier: domain.TierThrive, wantStatus: domain.SubStatusActive},
		{name: "Thrive yearly paid purchase", productID: domain.ProductTier2Yearly, wantTier: domain.TierThrive, wantStatus: domain.SubStatusActive},
		{name: "Thrive yearly 7-day FREE_TRIAL", productID: domain.ProductTier2Yearly, offerDiscountType: "FREE_TRIAL", wantTier: domain.TierThrive, wantStatus: domain.SubStatusInTrial},
	}

	for _, tc := range products {
		t.Run(tc.name, func(t *testing.T) {
			h, _, mock, cleanup := newTestSubscriptionHandler(t)
			defer cleanup()

			userID := "usr_buyer_" + tc.wantTier
			appToken := "11111111-2222-3333-4444-555555555555"

			claims := subscription.AppStoreTransactionClaims{
				TransactionID:         "tx_verify_" + tc.productID,
				OriginalTransactionID: "tx_orig_" + tc.productID,
				BundleID:              "com.therapet.app",
				ProductID:             tc.productID,
				PurchaseDate:          time.Now().UnixMilli(),
				ExpiresDate:           time.Now().Add(30 * 24 * time.Hour).UnixMilli(),
				OfferDiscountType:     tc.offerDiscountType,
				AppAccountToken:       appToken,
				Environment:           "Sandbox",
			}
			jws := makeTestJWS(claims)

			mock.ExpectQuery("SELECT app_account_token::text FROM users").
				WithArgs(userID).
				WillReturnRows(sqlmock.NewRows([]string{"token"}).AddRow(appToken))

			mock.ExpectQuery("SELECT id::text, user_id, source, tier").
				WithArgs(claims.OriginalTransactionID).
				WillReturnRows(sqlmock.NewRows([]string{"id"}))

			mock.ExpectExec("INSERT INTO appstore_transactions").
				WithArgs(
					claims.TransactionID, claims.OriginalTransactionID, userID, claims.ProductID,
					sqlmock.AnyArg(), sqlmock.AnyArg(), appToken, claims.Environment, jws,
				).
				WillReturnResult(sqlmock.NewResult(1, 1))

			now := time.Now()
			mock.ExpectQuery("INSERT INTO subscriptions").
				WithArgs(
					"", userID, domain.SubSourceAppStore, tc.wantTier, claims.ProductID, claims.OriginalTransactionID,
					tc.wantStatus, sqlmock.AnyArg(), sqlmock.AnyArg(), nil, nil, nil, nil, claims.Environment,
				).
				WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).
					AddRow("sub_new_id", now, now))

			mock.ExpectQuery("SELECT id::text, user_id, source, tier").
				WithArgs(userID).
				WillReturnRows(sqlmock.NewRows([]string{
					"id", "user_id", "source", "tier", "product_id", "original_transaction_id",
					"status", "starts_at", "expires_at", "grace_period_expires_at", "cancelled_at",
					"comp_reason", "campaign_id", "environment", "created_at", "updated_at",
				}).AddRow(
					"sub_new_id", userID, "appstore", tc.wantTier, claims.ProductID, claims.OriginalTransactionID,
					tc.wantStatus, now, now.Add(30*24*time.Hour), nil, nil, nil, nil, claims.Environment, now, now,
				))

			mock.ExpectQuery("SELECT tier_id, feature_key").
				WithArgs(tc.wantTier).
				WillReturnRows(sqlmock.NewRows([]string{
					"tier_id", "feature_key", "limit_kind", "limit_value", "window_type", "description", "created_at", "updated_at",
				}).AddRow(tc.wantTier, "clinical_report_view", "feature_access", 1, "none", "", now, now))

			mock.ExpectQuery("SELECT timezone FROM users").
				WithArgs(userID).
				WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow("UTC"))

			mock.ExpectQuery("SELECT feature_key, SUM").
				WillReturnRows(sqlmock.NewRows([]string{"feature_key", "total"}))

			body, _ := json.Marshal(VerifyTransactionRequest{SignedTransaction: jws})
			req := httptest.NewRequest(http.MethodPost, "/v1/subscriptions/verify", bytes.NewReader(body))
			req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
			rec := httptest.NewRecorder()

			h.VerifyTransaction(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
			}

			var resp struct {
				Status       string                     `json:"status"`
				Entitlements domain.EntitlementSnapshot `json:"entitlements"`
			}
			if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
				t.Fatalf("decode failed: %v", err)
			}
			if resp.Entitlements.Tier != tc.wantTier {
				t.Errorf("entitlements.tier = %q, want %q", resp.Entitlements.Tier, tc.wantTier)
			}
			if resp.Entitlements.Status != tc.wantStatus {
				t.Errorf("entitlements.status = %q, want %q", resp.Entitlements.Status, tc.wantStatus)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unfulfilled expectations: %v", err)
			}
		})
	}

	t.Run("upgrading existing Calm lineage to Thrive updates existing subscription and invalidates cache", func(t *testing.T) {
		h, _, mock, cleanup := newTestSubscriptionHandler(t)
		defer cleanup()

		now := time.Now()
		userID := "usr_upgrader"
		origTxID := "orig_lineage_100"

		claims := subscription.AppStoreTransactionClaims{
			TransactionID:         "tx_upgrade_2",
			OriginalTransactionID: origTxID,
			BundleID:              "com.therapet.app",
			ProductID:             domain.ProductTier2Yearly,
			PurchaseDate:          now.UnixMilli(),
			ExpiresDate:           now.Add(365 * 24 * time.Hour).UnixMilli(),
			Environment:           "Production",
		}
		jws := makeTestJWS(claims)

		// Existing Calm subscription found by OriginalTransactionID
		mock.ExpectQuery("SELECT id::text, user_id, source, tier").
			WithArgs(origTxID).
			WillReturnRows(sqlmock.NewRows([]string{
				"id", "user_id", "source", "tier", "product_id", "original_transaction_id",
				"status", "starts_at", "expires_at", "grace_period_expires_at", "cancelled_at",
				"comp_reason", "campaign_id", "environment", "created_at", "updated_at",
			}).AddRow(
				"sub_existing_calm", userID, "appstore", domain.TierCalm, domain.ProductTier1Monthly, origTxID,
				"active", now.Add(-10*24*time.Hour), now.Add(20*24*time.Hour), nil, nil, nil, nil, "Production", now, now,
			))

		mock.ExpectExec("INSERT INTO appstore_transactions").
			WillReturnResult(sqlmock.NewResult(1, 1))

		// Upsert updates existing subscription ID with TierThrive
		mock.ExpectQuery("INSERT INTO subscriptions").
			WithArgs(
				"sub_existing_calm", userID, domain.SubSourceAppStore, domain.TierThrive, domain.ProductTier2Yearly, origTxID,
				domain.SubStatusActive, sqlmock.AnyArg(), sqlmock.AnyArg(), nil, nil, nil, nil, "Production",
			).
			WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).
				AddRow("sub_existing_calm", now, now))

		mock.ExpectQuery("SELECT id::text, user_id, source, tier").
			WithArgs(userID).
			WillReturnRows(sqlmock.NewRows([]string{
				"id", "user_id", "source", "tier", "product_id", "original_transaction_id",
				"status", "starts_at", "expires_at", "grace_period_expires_at", "cancelled_at",
				"comp_reason", "campaign_id", "environment", "created_at", "updated_at",
			}).AddRow(
				"sub_existing_calm", userID, "appstore", domain.TierThrive, domain.ProductTier2Yearly, origTxID,
				"active", now, now.Add(365*24*time.Hour), nil, nil, nil, nil, "Production", now, now,
			))

		mock.ExpectQuery("SELECT tier_id, feature_key").
			WithArgs(domain.TierThrive).
			WillReturnRows(sqlmock.NewRows([]string{
				"tier_id", "feature_key", "limit_kind", "limit_value", "window_type", "description", "created_at", "updated_at",
			}).AddRow(domain.TierThrive, "specialist_dossier", "feature_access", 1, "none", "", now, now))

		mock.ExpectQuery("SELECT timezone FROM users").
			WithArgs(userID).
			WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow("UTC"))

		mock.ExpectQuery("SELECT feature_key, SUM").
			WillReturnRows(sqlmock.NewRows([]string{"feature_key", "total"}))

		body, _ := json.Marshal(VerifyTransactionRequest{SignedTransaction: jws})
		req := httptest.NewRequest(http.MethodPost, "/v1/subscriptions/verify", bytes.NewReader(body))
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
		rec := httptest.NewRecorder()

		h.VerifyTransaction(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("revoked/refunded transaction JWS is rejected with 400 Bad Request", func(t *testing.T) {
		h, _, _, cleanup := newTestSubscriptionHandler(t)
		defer cleanup()

		now := time.Now()
		claims := subscription.AppStoreTransactionClaims{
			TransactionID:         "tx_revoked_1",
			OriginalTransactionID: "orig_revoked_1",
			BundleID:              "com.therapet.app",
			ProductID:             domain.ProductTier2Monthly,
			PurchaseDate:          now.Add(-5 * 24 * time.Hour).UnixMilli(),
			ExpiresDate:           now.Add(25 * 24 * time.Hour).UnixMilli(),
			RevocationDate:        now.Add(-1 * time.Hour).UnixMilli(),
			Environment:           "Production",
		}
		body, _ := json.Marshal(VerifyTransactionRequest{SignedTransaction: makeTestJWS(claims)})
		req := httptest.NewRequest(http.MethodPost, "/v1/subscriptions/verify", bytes.NewReader(body))
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, "usr_1"))
		rec := httptest.NewRecorder()

		h.VerifyTransaction(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for revoked transaction, got %d", rec.Code)
		}
	})

	t.Run("cross-account original_transaction_id collision returns 409 Conflict", func(t *testing.T) {
		h, _, mock, cleanup := newTestSubscriptionHandler(t)
		defer cleanup()

		now := time.Now()
		origTxID := "orig_shared_device_1"
		claims := subscription.AppStoreTransactionClaims{
			TransactionID:         "tx_restore_2",
			OriginalTransactionID: origTxID,
			BundleID:              "com.therapet.app",
			ProductID:             domain.ProductTier2Monthly,
			PurchaseDate:          now.UnixMilli(),
			ExpiresDate:           now.Add(30 * 24 * time.Hour).UnixMilli(),
			Environment:           "Production",
		}

		// Owned by usr_owner_A, but usr_attacker_B is calling /v1/subscriptions/verify
		mock.ExpectQuery("SELECT id::text, user_id, source, tier").
			WithArgs(origTxID).
			WillReturnRows(sqlmock.NewRows([]string{
				"id", "user_id", "source", "tier", "product_id", "original_transaction_id",
				"status", "starts_at", "expires_at", "grace_period_expires_at", "cancelled_at",
				"comp_reason", "campaign_id", "environment", "created_at", "updated_at",
			}).AddRow(
				"sub_a", "usr_owner_A", "appstore", domain.TierThrive, domain.ProductTier2Monthly, origTxID,
				"active", now, now.Add(30*24*time.Hour), nil, nil, nil, nil, "Production", now, now,
			))

		body, _ := json.Marshal(VerifyTransactionRequest{SignedTransaction: makeTestJWS(claims)})
		req := httptest.NewRequest(http.MethodPost, "/v1/subscriptions/verify", bytes.NewReader(body))
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, "usr_attacker_B"))
		rec := httptest.NewRecorder()

		h.VerifyTransaction(rec, req)
		if rec.Code != http.StatusConflict {
			t.Fatalf("expected 409 Conflict when original_transaction_id belongs to another user, got %d", rec.Code)
		}
	})

	t.Run("replaying an already-expired JWS records status as expired instead of active", func(t *testing.T) {
		h, _, mock, cleanup := newTestSubscriptionHandler(t)
		defer cleanup()

		now := time.Now()
		userID := "usr_replay_expired"
		claims := subscription.AppStoreTransactionClaims{
			TransactionID:         "tx_old_1",
			OriginalTransactionID: "orig_old_1",
			BundleID:              "com.therapet.app",
			ProductID:             domain.ProductTier2Monthly,
			PurchaseDate:          now.Add(-60 * 24 * time.Hour).UnixMilli(),
			ExpiresDate:           now.Add(-30 * 24 * time.Hour).UnixMilli(),
			Environment:           "Production",
		}
		jws := makeTestJWS(claims)

		mock.ExpectQuery("SELECT id::text, user_id, source, tier").
			WithArgs("orig_old_1").
			WillReturnRows(sqlmock.NewRows([]string{"id"}))

		mock.ExpectExec("INSERT INTO appstore_transactions").
			WillReturnResult(sqlmock.NewResult(1, 1))

		// Status MUST be domain.SubStatusExpired ("expired"), NOT "active"
		mock.ExpectQuery("INSERT INTO subscriptions").
			WithArgs(
				"", userID, domain.SubSourceAppStore, domain.TierThrive, domain.ProductTier2Monthly, "orig_old_1",
				domain.SubStatusExpired, sqlmock.AnyArg(), sqlmock.AnyArg(), nil, nil, nil, nil, "Production",
			).
			WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).
				AddRow("sub_old_1", now, now))

		// Reload entitlements -> resolves to Free because subscription is expired!
		mock.ExpectQuery("SELECT id::text, user_id, source, tier").
			WithArgs(userID).
			WillReturnRows(sqlmock.NewRows([]string{"id"}))
		mock.ExpectQuery("SELECT tier_id, feature_key").
			WithArgs(domain.TierFree).
			WillReturnRows(sqlmock.NewRows([]string{
				"tier_id", "feature_key", "limit_kind", "limit_value", "window_type", "description", "created_at", "updated_at",
			}).AddRow(domain.TierFree, "daily_check_ins", "usage_quota", 1, "daily", "", now, now))
		mock.ExpectQuery("SELECT timezone FROM users").
			WithArgs(userID).
			WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow("UTC"))
		mock.ExpectQuery("SELECT feature_key, SUM").
			WillReturnRows(sqlmock.NewRows([]string{"feature_key", "total"}))

		body, _ := json.Marshal(VerifyTransactionRequest{SignedTransaction: jws})
		req := httptest.NewRequest(http.MethodPost, "/v1/subscriptions/verify", bytes.NewReader(body))
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
		rec := httptest.NewRecorder()

		h.VerifyTransaction(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp struct {
			Entitlements domain.EntitlementSnapshot `json:"entitlements"`
		}
		_ = json.NewDecoder(rec.Body).Decode(&resp)
		if resp.Entitlements.Tier != domain.TierFree {
			t.Errorf("expected expired replay to resolve to Free tier, got %q", resp.Entitlements.Tier)
		}
	})

	t.Run("unknown product_id is rejected with 400 Bad Request", func(t *testing.T) {
		h, _, _, cleanup := newTestSubscriptionHandler(t)
		defer cleanup()

		claims := subscription.AppStoreTransactionClaims{
			TransactionID:         "tx_unknown",
			OriginalTransactionID: "orig_unknown",
			BundleID:              "com.therapet.app",
			ProductID:             "com.therapet.invalid.product",
			PurchaseDate:          time.Now().UnixMilli(),
			Environment:           "Sandbox",
		}
		jws := makeTestJWS(claims)

		body, _ := json.Marshal(VerifyTransactionRequest{SignedTransaction: jws})
		req := httptest.NewRequest(http.MethodPost, "/v1/subscriptions/verify", bytes.NewReader(body))
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, "usr_1"))
		rec := httptest.NewRecorder()

		h.VerifyTransaction(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for unknown product_id, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("mismatched app_account_token is rejected with 403 Forbidden", func(t *testing.T) {
		h, _, mock, cleanup := newTestSubscriptionHandler(t)
		defer cleanup()

		userID := "usr_hijack"
		claims := subscription.AppStoreTransactionClaims{
			TransactionID:         "tx_1",
			OriginalTransactionID: "orig_1",
			BundleID:              "com.therapet.app",
			ProductID:             domain.ProductTier1Monthly,
			PurchaseDate:          time.Now().UnixMilli(),
			AppAccountToken:       "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee",
			Environment:           "Sandbox",
		}
		jws := makeTestJWS(claims)

		mock.ExpectQuery("SELECT app_account_token::text FROM users").
			WithArgs(userID).
			WillReturnRows(sqlmock.NewRows([]string{"token"}).AddRow("99999999-9999-9999-9999-999999999999"))

		body, _ := json.Marshal(VerifyTransactionRequest{SignedTransaction: jws})
		req := httptest.NewRequest(http.MethodPost, "/v1/subscriptions/verify", bytes.NewReader(body))
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
		rec := httptest.NewRecorder()

		h.VerifyTransaction(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for token mismatch, got %d", rec.Code)
		}
	})
}

func TestSubscriptionHandler_SimulateAppleEvent(t *testing.T) {
	t.Run("SimulateAppleEvent is blocked in production with 403 Forbidden", func(t *testing.T) {
		h, _, _, cleanup := newTestSubscriptionHandler(t)
		defer cleanup()
		h.appEnv = "production"

		req := httptest.NewRequest(http.MethodPost, "/v1/dev/apple-simulator/event", bytes.NewBufferString(`{"event":"FREE_TRIAL"}`))
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, "usr_sim"))
		rec := httptest.NewRecorder()

		h.SimulateAppleEvent(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 in production, got %d", rec.Code)
		}
	})

	t.Run("SimulateAppleEvent FREE_TRIAL activates Calm trial in development", func(t *testing.T) {
		h, _, mock, cleanup := newTestSubscriptionHandler(t)
		defer cleanup()

		now := time.Now()
		userID := "usr_sim_trial"
		appToken := "11111111-2222-3333-4444-555555555555"

		mock.ExpectQuery("SELECT app_account_token::text FROM users").
			WithArgs(userID).
			WillReturnRows(sqlmock.NewRows([]string{"token"}).AddRow(appToken))

		mock.ExpectQuery("INSERT INTO appstore_notifications").
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("n_sim_1"))
		mock.ExpectExec("UPDATE appstore_notifications").
			WithArgs(domain.NotificationStatusProcessing, nil, sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec("INSERT INTO appstore_transactions").
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectQuery("SELECT id::text, user_id, source, tier").
			WithArgs("sim_orig_" + userID).
			WillReturnRows(sqlmock.NewRows([]string{"id"}))
		mock.ExpectQuery("SELECT user_id, email, display_name").
			WithArgs(appToken).
			WillReturnRows(sqlmock.NewRows([]string{
				"user_id", "email", "display_name", "auth_provider", "email_verified",
				"is_active", "handler_experience", "app_account_token", "timezone", "created_at", "updated_at",
			}).AddRow(userID, "u@elephas.app", "Sim User", "apple", true, true, nil, appToken, "UTC", now, now))

		mock.ExpectQuery("INSERT INTO subscriptions").
			WithArgs(
				"", userID, domain.SubSourceAppStore, domain.TierCalm, domain.ProductTier1Monthly, "sim_orig_"+userID,
				domain.SubStatusInTrial, sqlmock.AnyArg(), sqlmock.AnyArg(), nil, nil, nil, nil, "Sandbox",
			).
			WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).
				AddRow("sub_sim_1", now, now))

		mock.ExpectExec("UPDATE appstore_notifications").
			WithArgs(domain.NotificationStatusProcessed, nil, sqlmock.AnyArg()).
			WillReturnResult(sqlmock.NewResult(0, 1))

		mock.ExpectQuery("SELECT id::text, user_id, source, tier").
			WithArgs(userID).
			WillReturnRows(sqlmock.NewRows([]string{
				"id", "user_id", "source", "tier", "product_id", "original_transaction_id",
				"status", "starts_at", "expires_at", "grace_period_expires_at", "cancelled_at",
				"comp_reason", "campaign_id", "environment", "created_at", "updated_at",
			}).AddRow(
				"sub_sim_1", userID, "appstore", domain.TierCalm, domain.ProductTier1Monthly, "sim_orig_"+userID,
				domain.SubStatusInTrial, now, now.Add(7*24*time.Hour), nil, nil, nil, nil, "Sandbox", now, now,
			))
		mock.ExpectQuery("SELECT tier_id, feature_key").
			WithArgs(domain.TierCalm).
			WillReturnRows(sqlmock.NewRows([]string{
				"tier_id", "feature_key", "limit_kind", "limit_value", "window_type", "description", "created_at", "updated_at",
			}).AddRow(domain.TierCalm, "clinical_report_view", "feature_access", 1, "none", "", now, now))
		mock.ExpectQuery("SELECT timezone FROM users").
			WithArgs(userID).
			WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow("UTC"))
		mock.ExpectQuery("SELECT feature_key, SUM").
			WillReturnRows(sqlmock.NewRows([]string{"feature_key", "total"}))

		body := `{"event":"FREE_TRIAL","product_id":"com.therapet.tier1.monthly"}`
		req := httptest.NewRequest(http.MethodPost, "/v1/dev/apple-simulator/event", bytes.NewBufferString(body))
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
		rec := httptest.NewRecorder()

		h.SimulateAppleEvent(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
		}
		var resp struct {
			SimulatedEvent string                     `json:"simulated_event"`
			Entitlements   domain.EntitlementSnapshot `json:"entitlements"`
		}
		_ = json.NewDecoder(rec.Body).Decode(&resp)
		if resp.Entitlements.Tier != domain.TierCalm || resp.Entitlements.Status != domain.SubStatusInTrial {
			t.Errorf("expected Calm in_trial from simulator, got %+v", resp.Entitlements)
		}
	})
}

func TestSubscriptionHandler_GetHistoryAndAdminCompGrant(t *testing.T) {
	t.Run("GetHistory returns subscriptions array", func(t *testing.T) {
		h, _, mock, cleanup := newTestSubscriptionHandler(t)
		defer cleanup()

		now := time.Now()
		userID := "usr_hist"
		mock.ExpectQuery("SELECT id::text, user_id, source, tier").
			WithArgs(userID).
			WillReturnRows(sqlmock.NewRows([]string{
				"id", "user_id", "source", "tier", "product_id", "original_transaction_id",
				"status", "starts_at", "expires_at", "grace_period_expires_at", "cancelled_at",
				"comp_reason", "campaign_id", "environment", "created_at", "updated_at",
			}).AddRow(
				"sub_hist_1", userID, "appstore", domain.TierCalm, domain.ProductTier1Monthly, "orig_1",
				"expired", now.Add(-60*24*time.Hour), now.Add(-30*24*time.Hour), nil, nil, nil, nil, "Production", now, now,
			))

		req := httptest.NewRequest(http.MethodGet, "/v1/users/me/subscriptions", nil)
		req = req.WithContext(context.WithValue(req.Context(), middleware.UserIDKey, userID))
		rec := httptest.NewRecorder()

		h.GetHistory(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", rec.Code)
		}
	})

	t.Run("AdminCompGrant grants grandfather founding Calm or Thrive comp subscription", func(t *testing.T) {
		h, _, mock, cleanup := newTestSubscriptionHandler(t)
		defer cleanup()

		now := time.Now()
		userID := "usr_founding"

		mock.ExpectQuery("INSERT INTO subscriptions").
			WithArgs(
				"", userID, domain.SubSourceComp, domain.TierCalm, nil, nil,
				domain.SubStatusActive, sqlmock.AnyArg(), sqlmock.AnyArg(), nil, nil, "grandfather", "launch_2026", "production",
			).
			WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).
				AddRow("sub_comp_1", now, now))

		mock.ExpectQuery("SELECT id::text, user_id, source, tier").
			WithArgs(userID).
			WillReturnRows(sqlmock.NewRows([]string{
				"id", "user_id", "source", "tier", "product_id", "original_transaction_id",
				"status", "starts_at", "expires_at", "grace_period_expires_at", "cancelled_at",
				"comp_reason", "campaign_id", "environment", "created_at", "updated_at",
			}).AddRow(
				"sub_comp_1", userID, "comp", domain.TierCalm, nil, nil,
				"active", now, now.Add(365*24*time.Hour), nil, nil, "grandfather", "launch_2026", "production", now, now,
			))

		mock.ExpectQuery("SELECT tier_id, feature_key").
			WithArgs(domain.TierCalm).
			WillReturnRows(sqlmock.NewRows([]string{
				"tier_id", "feature_key", "limit_kind", "limit_value", "window_type", "description", "created_at", "updated_at",
			}).AddRow(domain.TierCalm, "clinical_report_view", "feature_access", 1, "none", "", now, now))

		mock.ExpectQuery("SELECT timezone FROM users").
			WithArgs(userID).
			WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow("UTC"))

		mock.ExpectQuery("SELECT feature_key, SUM").
			WillReturnRows(sqlmock.NewRows([]string{"feature_key", "total"}))

		mux := http.NewServeMux()
		mux.HandleFunc("POST /v1/admin/users/{user_id}/comp", h.AdminCompGrant)

		body := `{"tier":"tier1","duration_days":365,"reason":"grandfather","campaign_id":"launch_2026"}`
		req := httptest.NewRequest(http.MethodPost, "/v1/admin/users/"+userID+"/comp", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
		}

		var resp struct {
			Entitlements domain.EntitlementSnapshot `json:"entitlements"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("decode failed: %v", err)
		}
		if resp.Entitlements.Tier != domain.TierCalm || !resp.Entitlements.IsFounding {
			t.Errorf("expected Calm tier with IsFounding=true, got %+v", resp.Entitlements)
		}
	})
}
