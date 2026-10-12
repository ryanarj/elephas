package subscription

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"elephas/internal/domain"
)

func makeTestJWS(payload interface{}) string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"ES256","typ":"JWT"}`))
	payloadBytes, _ := json.Marshal(payload)
	payloadEncoded := base64.RawURLEncoding.EncodeToString(payloadBytes)
	signature := base64.RawURLEncoding.EncodeToString([]byte("mock_signature"))
	return fmt.Sprintf("%s.%s.%s", header, payloadEncoded, signature)
}

func TestDevMockStoreKitVerifier_RejectsInProduction(t *testing.T) {
	_, err := NewDevMockStoreKitVerifier("production")
	if err == nil {
		t.Fatalf("expected NewDevMockStoreKitVerifier to fail in production")
	}
}

func TestDevMockStoreKitVerifier_ParsesTransaction(t *testing.T) {
	verifier, err := NewDevMockStoreKitVerifier("development")
	if err != nil {
		t.Fatalf("failed to create verifier: %v", err)
	}

	claims := AppStoreTransactionClaims{
		TransactionID:         "tx_123",
		OriginalTransactionID: "tx_orig_123",
		BundleID:              "com.therapet.app",
		ProductID:             domain.ProductTier1Monthly,
		PurchaseDate:          time.Now().UnixMilli(),
		ExpiresDate:           time.Now().Add(30 * 24 * time.Hour).UnixMilli(),
		AppAccountToken:       "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11",
		Environment:           "Xcode",
	}

	jws := makeTestJWS(claims)
	tx, err := verifier.VerifyTransaction(context.Background(), jws)
	if err != nil {
		t.Fatalf("VerifyTransaction failed: %v", err)
	}

	if tx.TransactionID != "tx_123" {
		t.Errorf("expected transaction_id tx_123, got %s", tx.TransactionID)
	}
	if tx.ProductID != domain.ProductTier1Monthly {
		t.Errorf("expected product_id %s, got %s", domain.ProductTier1Monthly, tx.ProductID)
	}
	if tx.AppAccountToken == nil || *tx.AppAccountToken != "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11" {
		t.Errorf("unexpected app account token: %v", tx.AppAccountToken)
	}
}

func TestAppleStoreKitVerifier_RejectsXcodeInProduction(t *testing.T) {
	verifier := NewAppleStoreKitVerifier("production")

	claims := AppStoreTransactionClaims{
		TransactionID:         "tx_xcode",
		OriginalTransactionID: "tx_orig_xcode",
		BundleID:              "com.therapet.app",
		ProductID:             domain.ProductTier1Monthly,
		PurchaseDate:          time.Now().UnixMilli(),
		Environment:           "Xcode",
	}

	jws := makeTestJWS(claims)
	_, err := verifier.VerifyTransaction(context.Background(), jws)
	if err == nil {
		t.Fatalf("expected Xcode transaction to be rejected in production")
	}
}

func TestAppleStoreKitVerifier_RejectsBundleMismatch(t *testing.T) {
	verifier := NewAppleStoreKitVerifier("sandbox")

	claims := AppStoreTransactionClaims{
		TransactionID:         "tx_invalid_bundle",
		OriginalTransactionID: "tx_orig",
		BundleID:              "com.another.app",
		ProductID:             domain.ProductTier1Monthly,
		PurchaseDate:          time.Now().UnixMilli(),
		Environment:           "Sandbox",
	}

	jws := makeTestJWS(claims)
	_, err := verifier.VerifyTransaction(context.Background(), jws)
	if err == nil {
		t.Fatalf("expected bundle mismatch to fail")
	}
}
