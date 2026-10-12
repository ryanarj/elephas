package handler

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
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

func TestSubscriptionHandler_GetEntitlements(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	defer db.Close()

	subRepo := repository.NewSubscriptionRepository(db)
	catalogRepo := repository.NewTierCatalogRepository(db)
	usageRepo := repository.NewUsageCounterRepository(db)
	userRepo := repository.NewUserRepository(db)
	resolver := subscription.NewEntitlementResolver(subRepo, catalogRepo, usageRepo, userRepo)
	verifier, _ := subscription.NewDevMockStoreKitVerifier("development")

	h := NewSubscriptionHandler(resolver, subRepo, verifier, userRepo)
	userID := "usr_test_subscriber"
	now := time.Now()

	// Mock active Calm subscription
	mock.ExpectQuery("SELECT id::text, user_id, source, tier").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "user_id", "source", "tier", "product_id", "original_transaction_id",
			"status", "starts_at", "expires_at", "grace_period_expires_at", "cancelled_at",
			"comp_reason", "campaign_id", "environment", "created_at", "updated_at",
		}).AddRow(
			"sub_1", userID, "appstore", "tier1", "com.therapet.tier1.monthly", "tx_orig_1",
			"active", now, now.Add(30*24*time.Hour), nil, nil, nil, nil, "sandbox", now, now,
		))

	// Mock tier limits
	mock.ExpectQuery("SELECT tier_id, feature_key").
		WithArgs("tier1").
		WillReturnRows(sqlmock.NewRows([]string{
			"tier_id", "feature_key", "limit_kind", "limit_value", "window_type", "description", "created_at", "updated_at",
		}).
			AddRow("tier1", "clinical_report_view", "feature_access", 1, "none", "", now, now).
			AddRow("tier1", "clinical_pdf_export", "feature_access", 1, "none", "", now, now).
			AddRow("tier1", "daily_check_ins", "usage_quota", 2, "daily", "", now, now))

	mock.ExpectQuery("SELECT timezone FROM users").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow("UTC"))

	mock.ExpectQuery("SELECT feature_key, SUM").
		WillReturnRows(sqlmock.NewRows([]string{"feature_key", "total"}))

	req := httptest.NewRequest(http.MethodGet, "/v1/users/me/entitlements", nil)
	ctx := context.WithValue(req.Context(), middleware.UserIDKey, userID)
	req = req.WithContext(ctx)

	rec := httptest.NewRecorder()
	h.GetEntitlements(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var snap domain.EntitlementSnapshot
	if err := json.NewDecoder(rec.Body).Decode(&snap); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if snap.Tier != domain.TierCalm {
		t.Errorf("expected tier %s, got %s", domain.TierCalm, snap.Tier)
	}
	if !snap.Features["clinical_report_view"] {
		t.Errorf("expected clinical_report_view to be true")
	}
	if !snap.Features["clinical_pdf_export"] {
		t.Errorf("expected clinical_pdf_export to be true")
	}
}

func TestSubscriptionHandler_VerifyTransaction(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	defer db.Close()

	subRepo := repository.NewSubscriptionRepository(db)
	catalogRepo := repository.NewTierCatalogRepository(db)
	usageRepo := repository.NewUsageCounterRepository(db)
	userRepo := repository.NewUserRepository(db)
	resolver := subscription.NewEntitlementResolver(subRepo, catalogRepo, usageRepo, userRepo)
	verifier, _ := subscription.NewDevMockStoreKitVerifier("development")

	h := NewSubscriptionHandler(resolver, subRepo, verifier, userRepo)
	userID := "usr_buyer_1"
	appToken := "11111111-2222-3333-4444-555555555555"

	claims := subscription.AppStoreTransactionClaims{
		TransactionID:         "tx_verify_1",
		OriginalTransactionID: "tx_orig_verify_1",
		BundleID:              "com.therapet.app",
		ProductID:             domain.ProductTier1Monthly,
		PurchaseDate:          time.Now().UnixMilli(),
		ExpiresDate:           time.Now().Add(30 * 24 * time.Hour).UnixMilli(),
		AppAccountToken:       appToken,
		Environment:           "Sandbox",
	}
	jws := makeTestJWS(claims)

	// User app account token check
	mock.ExpectQuery("SELECT app_account_token::text FROM users").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"token"}).AddRow(appToken))

	// Record transaction
	mock.ExpectExec("INSERT INTO appstore_transactions").
		WithArgs(
			claims.TransactionID, claims.OriginalTransactionID, userID, claims.ProductID,
			sqlmock.AnyArg(), sqlmock.AnyArg(), appToken, claims.Environment, jws,
		).
		WillReturnResult(sqlmock.NewResult(1, 1))

	// Check existing subscription
	mock.ExpectQuery("SELECT id::text, user_id, source, tier").
		WithArgs(claims.OriginalTransactionID).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))

	// Upsert subscription
	now := time.Now()
	mock.ExpectQuery("INSERT INTO subscriptions").
		WithArgs(
			"", userID, domain.SubSourceAppStore, domain.TierCalm, claims.ProductID, claims.OriginalTransactionID,
			domain.SubStatusActive, sqlmock.AnyArg(), sqlmock.AnyArg(), nil, nil, nil, nil, claims.Environment,
		).
		WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).
			AddRow("sub_new_id", now, now))

	// Reload entitlements: active subscriptions
	mock.ExpectQuery("SELECT id::text, user_id, source, tier").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "user_id", "source", "tier", "product_id", "original_transaction_id",
			"status", "starts_at", "expires_at", "grace_period_expires_at", "cancelled_at",
			"comp_reason", "campaign_id", "environment", "created_at", "updated_at",
		}).AddRow(
			"sub_new_id", userID, "appstore", "tier1", claims.ProductID, claims.OriginalTransactionID,
			"active", now, now.Add(30*24*time.Hour), nil, nil, nil, nil, claims.Environment, now, now,
		))

	// Limits for tier1
	mock.ExpectQuery("SELECT tier_id, feature_key").
		WithArgs("tier1").
		WillReturnRows(sqlmock.NewRows([]string{
			"tier_id", "feature_key", "limit_kind", "limit_value", "window_type", "description", "created_at", "updated_at",
		}).AddRow("tier1", "clinical_report_view", "feature_access", 1, "none", "", now, now))

	mock.ExpectQuery("SELECT timezone FROM users").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow("UTC"))

	mock.ExpectQuery("SELECT feature_key, SUM").
		WillReturnRows(sqlmock.NewRows([]string{"feature_key", "total"}))

	body, _ := json.Marshal(VerifyTransactionRequest{SignedTransaction: jws})
	req := httptest.NewRequest(http.MethodPost, "/v1/subscriptions/verify", bytes.NewReader(body))
	ctx := context.WithValue(req.Context(), middleware.UserIDKey, userID)
	req = req.WithContext(ctx)

	rec := httptest.NewRecorder()
	h.VerifyTransaction(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unfulfilled expectations: %v", err)
	}
}
