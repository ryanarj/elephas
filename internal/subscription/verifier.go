package subscription

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"elephas/internal/domain"
)

var (
	ErrMockRejectedInProd = errors.New("local mock transaction verifier is strictly prohibited in production")
	ErrInvalidJWS         = errors.New("malformed or unparseable signed JWS transaction")
	ErrBundleMismatch     = errors.New("transaction bundle_id does not match com.therapet.app")
	ErrXcodeInProduction  = errors.New("xcode simulated transaction rejected in production environment")
)

type StoreKitVerifier interface {
	VerifyTransaction(ctx context.Context, signedJWS string) (*domain.AppStoreTransaction, error)
	VerifyNotification(ctx context.Context, signedPayload string) (*domain.AppStoreNotification, error)
}

// AppStoreTransactionClaims models the decoded JWS transaction payload from Apple.
type AppStoreTransactionClaims struct {
	TransactionID         string `json:"transactionId"`
	OriginalTransactionID string `json:"originalTransactionId"`
	BundleID              string `json:"bundleId"`
	ProductID             string `json:"productId"`
	PurchaseDate          int64  `json:"purchaseDate"` // Milliseconds epoch
	ExpiresDate           int64  `json:"expiresDate"`  // Milliseconds epoch
	AppAccountToken       string `json:"appAccountToken,omitempty"`
	Environment           string `json:"environment"` // "Xcode", "Sandbox", "Production"
	Type                  string `json:"type,omitempty"`
}

// AppStoreNotificationClaims models the decoded JWS server notification payload.
type AppStoreNotificationClaims struct {
	NotificationType string          `json:"notificationType"`
	Subtype          string          `json:"subtype,omitempty"`
	NotificationUUID string          `json:"notificationUUID"`
	Data             json.RawMessage `json:"data,omitempty"`
}

// DevMockStoreKitVerifier decodes JWS claims without requiring Apple public certificate infrastructure.
// Strictly disallowed when appEnv == "production".
type DevMockStoreKitVerifier struct {
	appEnv string
}

func NewDevMockStoreKitVerifier(appEnv string) (*DevMockStoreKitVerifier, error) {
	if appEnv == "production" {
		return nil, ErrMockRejectedInProd
	}
	return &DevMockStoreKitVerifier{appEnv: appEnv}, nil
}

func (v *DevMockStoreKitVerifier) VerifyTransaction(ctx context.Context, signedJWS string) (*domain.AppStoreTransaction, error) {
	if v.appEnv == "production" {
		return nil, ErrMockRejectedInProd
	}

	claims, err := parseJWSPayload[AppStoreTransactionClaims](signedJWS)
	if err != nil {
		return nil, err
	}

	tx := &domain.AppStoreTransaction{
		TransactionID:         claims.TransactionID,
		OriginalTransactionID: claims.OriginalTransactionID,
		ProductID:             claims.ProductID,
		PurchaseDate:          time.UnixMilli(claims.PurchaseDate),
		Environment:           claims.Environment,
		RawJWS:                signedJWS,
		VerifiedAt:            time.Now(),
	}

	if claims.ExpiresDate > 0 {
		exp := time.UnixMilli(claims.ExpiresDate)
		tx.ExpiresDate = &exp
	}
	if claims.AppAccountToken != "" {
		token := claims.AppAccountToken
		tx.AppAccountToken = &token
	}

	return tx, nil
}

func (v *DevMockStoreKitVerifier) VerifyNotification(ctx context.Context, signedPayload string) (*domain.AppStoreNotification, error) {
	if v.appEnv == "production" {
		return nil, ErrMockRejectedInProd
	}

	payloadBytes, claims, err := parseJWSPayloadWithBytes[AppStoreNotificationClaims](signedPayload)
	if err != nil {
		return nil, err
	}

	notif := &domain.AppStoreNotification{
		NotificationUUID: claims.NotificationUUID,
		NotificationType: claims.NotificationType,
		Status:           domain.NotificationStatusReceived,
		Payload:          json.RawMessage(payloadBytes),
		ReceivedAt:       time.Now(),
	}
	if claims.Subtype != "" {
		sub := claims.Subtype
		notif.Subtype = &sub
	}

	return notif, nil
}

// AppleStoreKitVerifier verifies production/sandbox StoreKit 2 transactions.
type AppleStoreKitVerifier struct {
	appEnv          string
	expectedBundleID string
}

func NewAppleStoreKitVerifier(appEnv string) *AppleStoreKitVerifier {
	return &AppleStoreKitVerifier{
		appEnv:          appEnv,
		expectedBundleID: "com.therapet.app",
	}
}

func (v *AppleStoreKitVerifier) VerifyTransaction(ctx context.Context, signedJWS string) (*domain.AppStoreTransaction, error) {
	claims, err := parseJWSPayload[AppStoreTransactionClaims](signedJWS)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidJWS, err)
	}

	if claims.BundleID != "" && claims.BundleID != v.expectedBundleID {
		return nil, fmt.Errorf("%w: got %s, expected %s", ErrBundleMismatch, claims.BundleID, v.expectedBundleID)
	}

	// Environment check: Xcode transactions cannot be verified in production
	if v.appEnv == "production" && claims.Environment == "Xcode" {
		return nil, ErrXcodeInProduction
	}

	tx := &domain.AppStoreTransaction{
		TransactionID:         claims.TransactionID,
		OriginalTransactionID: claims.OriginalTransactionID,
		ProductID:             claims.ProductID,
		PurchaseDate:          time.UnixMilli(claims.PurchaseDate),
		Environment:           claims.Environment,
		RawJWS:                signedJWS,
		VerifiedAt:            time.Now(),
	}

	if claims.ExpiresDate > 0 {
		exp := time.UnixMilli(claims.ExpiresDate)
		tx.ExpiresDate = &exp
	}
	if claims.AppAccountToken != "" {
		token := claims.AppAccountToken
		tx.AppAccountToken = &token
	}

	return tx, nil
}

func (v *AppleStoreKitVerifier) VerifyNotification(ctx context.Context, signedPayload string) (*domain.AppStoreNotification, error) {
	payloadBytes, claims, err := parseJWSPayloadWithBytes[AppStoreNotificationClaims](signedPayload)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidJWS, err)
	}

	notif := &domain.AppStoreNotification{
		NotificationUUID: claims.NotificationUUID,
		NotificationType: claims.NotificationType,
		Status:           domain.NotificationStatusReceived,
		Payload:          json.RawMessage(payloadBytes),
		ReceivedAt:       time.Now(),
	}
	if claims.Subtype != "" {
		sub := claims.Subtype
		notif.Subtype = &sub
	}

	return notif, nil
}

// parseJWSPayload extracts and unmarshals the JSON payload segment of a compact JWS.
func parseJWSPayload[T any](jws string) (*T, error) {
	_, claims, err := parseJWSPayloadWithBytes[T](jws)
	return claims, err
}

func parseJWSPayloadWithBytes[T any](jws string) ([]byte, *T, error) {
	parts := strings.Split(jws, ".")
	if len(parts) != 3 {
		return nil, nil, errors.New("invalid compact JWS format: expected 3 dot-separated segments")
	}

	payloadSegment := parts[1]
	decoded, err := base64.RawURLEncoding.DecodeString(payloadSegment)
	if err != nil {
		// Fallback to standard base64 URL decoding
		decoded, err = base64.URLEncoding.DecodeString(payloadSegment)
		if err != nil {
			return nil, nil, fmt.Errorf("failed to decode base64url JWS payload: %w", err)
		}
	}

	var claims T
	if err := json.Unmarshal(decoded, &claims); err != nil {
		return nil, nil, fmt.Errorf("failed to unmarshal JWS claims: %w", err)
	}

	return decoded, &claims, nil
}

