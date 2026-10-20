package subscription

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"elephas/internal/domain"
)

var (
	ErrMockRejectedInProd = errors.New("local mock transaction verifier is strictly prohibited in production")
	ErrInvalidJWS         = errors.New("malformed or unparseable signed JWS transaction")
	ErrMissingX5C         = errors.New("missing x5c certificate chain in JWS header")
	ErrUntrustedCertChain = errors.New("untrusted or expired x5c certificate chain")
	ErrInvalidSignature   = errors.New("invalid JWS ES256 cryptographic signature")
	ErrBundleMismatch     = errors.New("transaction bundle_id does not match com.therapet.app")
	ErrXcodeInProduction  = errors.New("xcode simulated transaction rejected in production environment")
)

type StoreKitVerifier interface {
	VerifyTransaction(ctx context.Context, signedJWS string) (*domain.AppStoreTransaction, error)
	VerifyNotification(ctx context.Context, signedPayload string) (*domain.AppStoreNotification, error)
	VerifyRenewalInfo(ctx context.Context, signedRenewalInfo string) (*domain.AppStoreRenewalInfo, error)
}

// jwsHeader models the JOSE header of an Apple StoreKit 2 / ASSN V2 JWS.
type jwsHeader struct {
	Alg string   `json:"alg"`
	Typ string   `json:"typ,omitempty"`
	X5C []string `json:"x5c,omitempty"`
}

// AppStoreTransactionClaims models the decoded JWS transaction payload from Apple.
type AppStoreTransactionClaims struct {
	TransactionID         string `json:"transactionId"`
	OriginalTransactionID string `json:"originalTransactionId"`
	BundleID              string `json:"bundleId"`
	ProductID             string `json:"productId"`
	PurchaseDate          int64  `json:"purchaseDate"`                // Milliseconds epoch
	ExpiresDate           int64  `json:"expiresDate"`                 // Milliseconds epoch
	RevocationDate        int64  `json:"revocationDate,omitempty"`    // Milliseconds epoch
	OfferType             int    `json:"offerType,omitempty"`         // 1=intro, 2=promo, 3=offer code
	OfferDiscountType     string `json:"offerDiscountType,omitempty"` // "FREE_TRIAL", "PAY_AS_YOU_GO", "PAY_UP_FRONT"
	IsUpgraded            bool   `json:"isUpgraded,omitempty"`
	AppAccountToken       string `json:"appAccountToken,omitempty"`
	Environment           string `json:"environment"` // "Xcode", "Sandbox", "Production"
	Type                  string `json:"type,omitempty"`
}

// AppStoreRenewalInfoClaims models Apple's JWSRenewalInfoDecodedPayload.
type AppStoreRenewalInfoClaims struct {
	OriginalTransactionID  string `json:"originalTransactionId"`
	AutoRenewProductID     string `json:"autoRenewProductId"`
	ProductID              string `json:"productId"`
	AutoRenewStatus        int    `json:"autoRenewStatus"` // 1 = on, 0 = off
	IsInBillingRetryPeriod bool   `json:"isInBillingRetryPeriod,omitempty"`
	GracePeriodExpiresDate int64  `json:"gracePeriodExpiresDate,omitempty"` // Milliseconds epoch
	Environment            string `json:"environment"`
}

// AppStoreNotificationClaims models the decoded JWS server notification payload.
type AppStoreNotificationClaims struct {
	NotificationType string          `json:"notificationType"`
	Subtype          string          `json:"subtype,omitempty"`
	NotificationUUID string          `json:"notificationUUID"`
	Data             json.RawMessage `json:"data,omitempty"`
}

func claimsToTransaction(claims *AppStoreTransactionClaims, signedJWS string) *domain.AppStoreTransaction {
	tx := &domain.AppStoreTransaction{
		TransactionID:         claims.TransactionID,
		OriginalTransactionID: claims.OriginalTransactionID,
		ProductID:             claims.ProductID,
		PurchaseDate:          time.UnixMilli(claims.PurchaseDate),
		IsTrial:               claims.OfferDiscountType == "FREE_TRIAL" || claims.OfferType == 1,
		Environment:           claims.Environment,
		RawJWS:                signedJWS,
		VerifiedAt:            time.Now(),
	}

	if claims.ExpiresDate > 0 {
		exp := time.UnixMilli(claims.ExpiresDate)
		tx.ExpiresDate = &exp
	}
	if claims.RevocationDate > 0 {
		rev := time.UnixMilli(claims.RevocationDate)
		tx.RevokedAt = &rev
	}
	if claims.AppAccountToken != "" {
		token := claims.AppAccountToken
		tx.AppAccountToken = &token
	}

	return tx
}

func claimsToRenewalInfo(claims *AppStoreRenewalInfoClaims) *domain.AppStoreRenewalInfo {
	info := &domain.AppStoreRenewalInfo{
		OriginalTransactionID:  claims.OriginalTransactionID,
		AutoRenewProductID:     claims.AutoRenewProductID,
		ProductID:              claims.ProductID,
		AutoRenewStatus:        claims.AutoRenewStatus,
		IsInBillingRetryPeriod: claims.IsInBillingRetryPeriod,
		Environment:            claims.Environment,
	}
	if claims.GracePeriodExpiresDate > 0 {
		grace := time.UnixMilli(claims.GracePeriodExpiresDate)
		info.GracePeriodExpiresDate = &grace
	}
	return info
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

	return claimsToTransaction(claims, signedJWS), nil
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

func (v *DevMockStoreKitVerifier) VerifyRenewalInfo(ctx context.Context, signedRenewalInfo string) (*domain.AppStoreRenewalInfo, error) {
	if v.appEnv == "production" {
		return nil, ErrMockRejectedInProd
	}

	claims, err := parseJWSPayload[AppStoreRenewalInfoClaims](signedRenewalInfo)
	if err != nil {
		return nil, err
	}

	return claimsToRenewalInfo(claims), nil
}

// AppleStoreKitVerifier verifies production/sandbox StoreKit 2 transactions and ASSN V2 payloads.
type AppleStoreKitVerifier struct {
	appEnv           string
	expectedBundleID string
	rootCAs          *x509.CertPool
	requireX5C       bool
	nowFunc          func() time.Time
}

func NewAppleStoreKitVerifier(appEnv string) *AppleStoreKitVerifier {
	return &AppleStoreKitVerifier{
		appEnv:           appEnv,
		expectedBundleID: "com.therapet.app",
		nowFunc:          time.Now,
	}
}

// WithBundleID overrides the expected Apple bundle identifier.
func (v *AppleStoreKitVerifier) WithBundleID(bundleID string) *AppleStoreKitVerifier {
	if bundleID != "" {
		v.expectedBundleID = bundleID
	}
	return v
}

// WithRootCAs configures the trusted Root CA pool for x5c chain verification and enforces x5c presence.
func (v *AppleStoreKitVerifier) WithRootCAs(pool *x509.CertPool) *AppleStoreKitVerifier {
	v.rootCAs = pool
	v.requireX5C = true
	return v
}

// WithRequireX5C controls whether JWS tokens without an x5c header are rejected.
func (v *AppleStoreKitVerifier) WithRequireX5C(require bool) *AppleStoreKitVerifier {
	v.requireX5C = require
	return v
}

// WithCurrentTime overrides the reference clock used for X.509 certificate validity checks.
func (v *AppleStoreKitVerifier) WithCurrentTime(fn func() time.Time) *AppleStoreKitVerifier {
	if fn != nil {
		v.nowFunc = fn
	}
	return v
}

func (v *AppleStoreKitVerifier) VerifyTransaction(ctx context.Context, signedJWS string) (*domain.AppStoreTransaction, error) {
	_, claims, err := verifyAndParseJWS[AppStoreTransactionClaims](v, signedJWS)
	if err != nil {
		return nil, err
	}

	if claims.BundleID != "" && claims.BundleID != v.expectedBundleID {
		return nil, fmt.Errorf("%w: got %s, expected %s", ErrBundleMismatch, claims.BundleID, v.expectedBundleID)
	}

	// Environment check: Xcode transactions cannot be verified in production.
	// Note: Apple App Review tests production builds against Apple's "Sandbox" environment, so "Sandbox" is allowed.
	if v.appEnv == "production" && claims.Environment == "Xcode" {
		return nil, ErrXcodeInProduction
	}

	return claimsToTransaction(claims, signedJWS), nil
}

func (v *AppleStoreKitVerifier) VerifyNotification(ctx context.Context, signedPayload string) (*domain.AppStoreNotification, error) {
	payloadBytes, claims, err := verifyAndParseJWS[AppStoreNotificationClaims](v, signedPayload)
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

func (v *AppleStoreKitVerifier) VerifyRenewalInfo(ctx context.Context, signedRenewalInfo string) (*domain.AppStoreRenewalInfo, error) {
	_, claims, err := verifyAndParseJWS[AppStoreRenewalInfoClaims](v, signedRenewalInfo)
	if err != nil {
		return nil, err
	}
	if v.appEnv == "production" && claims.Environment == "Xcode" {
		return nil, ErrXcodeInProduction
	}
	return claimsToRenewalInfo(claims), nil
}

// verifyAndParseJWS validates the JWS structure, verifies the x5c certificate chain and ES256 signature when present
// (or required), and unmarshals the payload claims.
func verifyAndParseJWS[T any](v *AppleStoreKitVerifier, jws string) ([]byte, *T, error) {
	parts := strings.Split(jws, ".")
	if len(parts) != 3 {
		return nil, nil, fmt.Errorf("%w: invalid compact JWS format: expected 3 dot-separated segments", ErrInvalidJWS)
	}

	headerBytes, err := decodeBase64URL(parts[0])
	if err != nil {
		return nil, nil, fmt.Errorf("%w: failed to decode JWS header: %v", ErrInvalidJWS, err)
	}

	var hdr jwsHeader
	if err := json.Unmarshal(headerBytes, &hdr); err != nil {
		return nil, nil, fmt.Errorf("%w: failed to unmarshal JWS header: %v", ErrInvalidJWS, err)
	}

	if len(hdr.X5C) > 0 || v.requireX5C {
		if err := v.verifyX5CAndSignature(&hdr, parts[0]+"."+parts[1], parts[2]); err != nil {
			return nil, nil, err
		}
	}

	payloadBytes, claims, err := parseJWSPayloadWithBytes[T](jws)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrInvalidJWS, err)
	}

	return payloadBytes, claims, nil
}

func (v *AppleStoreKitVerifier) verifyX5CAndSignature(hdr *jwsHeader, signingInput string, sigSegment string) error {
	if len(hdr.X5C) == 0 {
		return ErrMissingX5C
	}
	if hdr.Alg != "ES256" {
		return fmt.Errorf("%w: unexpected JWS alg %q, want ES256", ErrInvalidSignature, hdr.Alg)
	}

	certs := make([]*x509.Certificate, 0, len(hdr.X5C))
	for i, rawCert := range hdr.X5C {
		derBytes, err := base64.StdEncoding.DecodeString(rawCert)
		if err != nil {
			return fmt.Errorf("%w: invalid base64 in x5c[%d]: %v", ErrUntrustedCertChain, i, err)
		}
		cert, err := x509.ParseCertificate(derBytes)
		if err != nil {
			return fmt.Errorf("%w: failed to parse certificate x5c[%d]: %v", ErrUntrustedCertChain, i, err)
		}
		certs = append(certs, cert)
	}

	leaf := certs[0]
	intermediates := x509.NewCertPool()
	for i := 1; i < len(certs); i++ {
		intermediates.AddCert(certs[i])
	}

	roots := v.rootCAs
	if roots == nil {
		sysPool, err := x509.SystemCertPool()
		if err != nil {
			sysPool = x509.NewCertPool()
		}
		roots = sysPool
	}

	verifyOpts := x509.VerifyOptions{
		Roots:         roots,
		Intermediates: intermediates,
		CurrentTime:   v.nowFunc(),
		KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageAny},
	}
	if _, err := leaf.Verify(verifyOpts); err != nil {
		return fmt.Errorf("%w: %v", ErrUntrustedCertChain, err)
	}

	pubKey, ok := leaf.PublicKey.(*ecdsa.PublicKey)
	if !ok {
		return fmt.Errorf("%w: leaf certificate public key is not ECDSA", ErrInvalidSignature)
	}

	sigBytes, err := decodeBase64URL(sigSegment)
	if err != nil {
		return fmt.Errorf("%w: failed to decode JWS signature: %v", ErrInvalidSignature, err)
	}

	digest := sha256.Sum256([]byte(signingInput))

	// JWS ES256 signatures are 64-byte raw R || S (32 bytes each), or ASN.1 DER
	verified := false
	if len(sigBytes) == 64 {
		r := new(big.Int).SetBytes(sigBytes[:32])
		s := new(big.Int).SetBytes(sigBytes[32:])
		verified = ecdsa.Verify(pubKey, digest[:], r, s)
	} else {
		verified = ecdsa.VerifyASN1(pubKey, digest[:], sigBytes)
	}

	if !verified {
		return ErrInvalidSignature
	}

	return nil
}

func decodeBase64URL(seg string) ([]byte, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(seg)
	if err != nil {
		decoded, err = base64.URLEncoding.DecodeString(seg)
		if err != nil {
			return nil, fmt.Errorf("failed to decode base64url segment: %w", err)
		}
	}
	return decoded, nil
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

	decoded, err := decodeBase64URL(parts[1])
	if err != nil {
		return nil, nil, err
	}

	var claims T
	if err := json.Unmarshal(decoded, &claims); err != nil {
		return nil, nil, fmt.Errorf("failed to unmarshal JWS claims: %w", err)
	}

	return decoded, &claims, nil
}
