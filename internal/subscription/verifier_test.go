package subscription

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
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

// applePKIRig simulates Apple's 3-tier X.509 certificate hierarchy (Root CA G3 -> WWDR Intermediate -> Leaf Signing Cert)
// so we can test full cryptographic ES256 + x5c chain verification before App Store Connect subscriptions are live.
type applePKIRig struct {
	rootCert  *x509.Certificate
	rootPool  *x509.CertPool
	interCert *x509.Certificate
	leafCert  *x509.Certificate
	leafKey   *ecdsa.PrivateKey
	x5cChain  []string
}

func newApplePKIRig(t *testing.T, notBefore, notAfter time.Time) *applePKIRig {
	t.Helper()

	// 1. Root CA (Apple Root CA - G3)
	rootKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("failed to generate root key: %v", err)
	}
	rootTmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "Apple Root CA - G3 Test", Organization: []string{"Apple Inc."}},
		NotBefore:             notBefore,
		NotAfter:              notAfter,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            2,
	}
	rootDER, err := x509.CreateCertificate(rand.Reader, rootTmpl, rootTmpl, &rootKey.PublicKey, rootKey)
	if err != nil {
		t.Fatalf("failed to create root cert: %v", err)
	}
	rootCert, _ := x509.ParseCertificate(rootDER)

	// 2. Intermediate CA (Apple Worldwide Developer Relations)
	interKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("failed to generate intermediate key: %v", err)
	}
	interTmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(2),
		Subject:               pkix.Name{CommonName: "Apple Worldwide Developer Relations Certification Authority Test"},
		NotBefore:             notBefore,
		NotAfter:              notAfter,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            1,
	}
	interDER, err := x509.CreateCertificate(rand.Reader, interTmpl, rootCert, &interKey.PublicKey, rootKey)
	if err != nil {
		t.Fatalf("failed to create intermediate cert: %v", err)
	}
	interCert, _ := x509.ParseCertificate(interDER)

	// 3. Leaf Signing Certificate (Prod/Sandbox App Store Receipt Signing)
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("failed to generate leaf key: %v", err)
	}
	leafTmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(3),
		Subject:               pkix.Name{CommonName: "Mac App Store and iTunes Store Receipt Signing Test"},
		NotBefore:             notBefore,
		NotAfter:              notAfter,
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageAny},
		BasicConstraintsValid: true,
		IsCA:                  false,
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTmpl, interCert, &leafKey.PublicKey, interKey)
	if err != nil {
		t.Fatalf("failed to create leaf cert: %v", err)
	}
	leafCert, _ := x509.ParseCertificate(leafDER)

	pool := x509.NewCertPool()
	pool.AddCert(rootCert)

	return &applePKIRig{
		rootCert:  rootCert,
		rootPool:  pool,
		interCert: interCert,
		leafCert:  leafCert,
		leafKey:   leafKey,
		x5cChain: []string{
			base64.StdEncoding.EncodeToString(leafDER),
			base64.StdEncoding.EncodeToString(interDER),
			base64.StdEncoding.EncodeToString(rootDER),
		},
	}
}

// signJWS creates an authentic ES256 JWS signed by the rig's leaf private key with the 3-cert x5c chain in the header.
func (rig *applePKIRig) signJWS(t *testing.T, payload any) string {
	t.Helper()
	hdr := jwsHeader{
		Alg: "ES256",
		Typ: "JWT",
		X5C: rig.x5cChain,
	}
	hdrBytes, _ := json.Marshal(hdr)
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("failed to marshal payload: %v", err)
	}

	hdrSeg := base64.RawURLEncoding.EncodeToString(hdrBytes)
	payloadSeg := base64.RawURLEncoding.EncodeToString(payloadBytes)
	signingInput := hdrSeg + "." + payloadSeg

	digest := sha256.Sum256([]byte(signingInput))
	r, s, err := ecdsa.Sign(rand.Reader, rig.leafKey, digest[:])
	if err != nil {
		t.Fatalf("ecdsa.Sign failed: %v", err)
	}

	// Format as 64-byte JOSE raw R || S
	sigBytes := make([]byte, 64)
	rBytes := r.Bytes()
	sBytes := s.Bytes()
	copy(sigBytes[32-len(rBytes):32], rBytes)
	copy(sigBytes[64-len(sBytes):64], sBytes)

	sigSeg := base64.RawURLEncoding.EncodeToString(sigBytes)
	return signingInput + "." + sigSeg
}

func TestDevMockStoreKitVerifier_RejectsInProduction(t *testing.T) {
	_, err := NewDevMockStoreKitVerifier("production")
	if err == nil {
		t.Fatalf("expected NewDevMockStoreKitVerifier to fail in production")
	}

	// Direct struct instantiation in production also fails closed
	prodMock := &DevMockStoreKitVerifier{appEnv: "production"}
	if _, err := prodMock.VerifyTransaction(context.Background(), "a.b.c"); !errors.Is(err, ErrMockRejectedInProd) {
		t.Errorf("expected ErrMockRejectedInProd on VerifyTransaction, got: %v", err)
	}
	if _, err := prodMock.VerifyNotification(context.Background(), "a.b.c"); !errors.Is(err, ErrMockRejectedInProd) {
		t.Errorf("expected ErrMockRejectedInProd on VerifyNotification, got: %v", err)
	}
	if _, err := prodMock.VerifyRenewalInfo(context.Background(), "a.b.c"); !errors.Is(err, ErrMockRejectedInProd) {
		t.Errorf("expected ErrMockRejectedInProd on VerifyRenewalInfo, got: %v", err)
	}

	devMock, _ := NewDevMockStoreKitVerifier("development")
	if _, err := devMock.VerifyTransaction(context.Background(), "bad"); err == nil {
		t.Errorf("expected error for malformed transaction JWS")
	}
	if _, err := devMock.VerifyNotification(context.Background(), "bad"); err == nil {
		t.Errorf("expected error for malformed notification JWS")
	}
	if _, err := devMock.VerifyRenewalInfo(context.Background(), "bad"); err == nil {
		t.Errorf("expected error for malformed renewal JWS")
	}
}

func TestDevMockStoreKitVerifier_ParsesTransactionAndRenewal(t *testing.T) {
	verifier, err := NewDevMockStoreKitVerifier("development")
	if err != nil {
		t.Fatalf("failed to create verifier: %v", err)
	}

	now := time.Now()
	claims := AppStoreTransactionClaims{
		TransactionID:         "tx_123",
		OriginalTransactionID: "tx_orig_123",
		BundleID:              "com.therapet.app",
		ProductID:             domain.ProductTier1Monthly,
		PurchaseDate:          now.UnixMilli(),
		ExpiresDate:           now.Add(7 * 24 * time.Hour).UnixMilli(),
		OfferType:             1,
		OfferDiscountType:     "FREE_TRIAL",
		AppAccountToken:       "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11",
		Environment:           "Xcode",
	}

	jws := makeTestJWS(claims)
	tx, err := verifier.VerifyTransaction(context.Background(), jws)
	if err != nil {
		t.Fatalf("VerifyTransaction failed: %v", err)
	}

	if tx.TransactionID != "tx_123" || tx.ProductID != domain.ProductTier1Monthly {
		t.Errorf("unexpected transaction fields: %+v", tx)
	}
	if !tx.IsTrial {
		t.Errorf("expected IsTrial=true for OfferDiscountType=FREE_TRIAL")
	}
	if tx.AppAccountToken == nil || *tx.AppAccountToken != "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11" {
		t.Errorf("unexpected app account token: %v", tx.AppAccountToken)
	}

	graceExp := now.Add(16 * 24 * time.Hour).UnixMilli()
	renewalClaims := AppStoreRenewalInfoClaims{
		OriginalTransactionID:  "tx_orig_123",
		AutoRenewProductID:     domain.ProductTier1Yearly,
		ProductID:              domain.ProductTier1Monthly,
		AutoRenewStatus:        1,
		IsInBillingRetryPeriod: true,
		GracePeriodExpiresDate: graceExp,
		Environment:            "Sandbox",
	}
	renewal, err := verifier.VerifyRenewalInfo(context.Background(), makeTestJWS(renewalClaims))
	if err != nil {
		t.Fatalf("VerifyRenewalInfo failed: %v", err)
	}
	if renewal.AutoRenewProductID != domain.ProductTier1Yearly || renewal.GracePeriodExpiresDate == nil {
		t.Errorf("unexpected renewal info: %+v", renewal)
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

// TestAppleStoreKitVerifier_X5CCryptographicVerification tests authentic x5c certificate chain + ES256 signature verification.
func TestAppleStoreKitVerifier_X5CCryptographicVerification(t *testing.T) {
	now := time.Now()
	trustedRig := newApplePKIRig(t, now.Add(-1*time.Hour), now.Add(24*time.Hour))
	verifier := NewAppleStoreKitVerifier("production").WithRootCAs(trustedRig.rootPool)

	t.Run("valid x5c-signed Production and Sandbox (App Review) transactions succeed", func(t *testing.T) {
		for _, env := range []string{"Production", "Sandbox"} {
			claims := AppStoreTransactionClaims{
				TransactionID:         "tx_x5c_" + env,
				OriginalTransactionID: "orig_x5c_" + env,
				BundleID:              "com.therapet.app",
				ProductID:             domain.ProductTier2Monthly,
				PurchaseDate:          now.UnixMilli(),
				ExpiresDate:           now.Add(30 * 24 * time.Hour).UnixMilli(),
				OfferDiscountType:     "FREE_TRIAL",
				AppAccountToken:       "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11",
				Environment:           env,
			}
			signed := trustedRig.signJWS(t, claims)
			tx, err := verifier.VerifyTransaction(context.Background(), signed)
			if err != nil {
				t.Fatalf("expected valid x5c-signed %s transaction to pass, got: %v", env, err)
			}
			if tx.ProductID != domain.ProductTier2Monthly || !tx.IsTrial {
				t.Errorf("unexpected parsed tx: %+v", tx)
			}
		}
	})

	t.Run("valid x5c-signed Notification and RenewalInfo succeed", func(t *testing.T) {
		notifClaims := AppStoreNotificationClaims{
			NotificationType: "DID_FAIL_TO_RENEW",
			Subtype:          "GRACE_PERIOD",
			NotificationUUID: "notif_x5c_1",
		}
		notif, err := verifier.VerifyNotification(context.Background(), trustedRig.signJWS(t, notifClaims))
		if err != nil {
			t.Fatalf("VerifyNotification failed: %v", err)
		}
		if notif.NotificationUUID != "notif_x5c_1" || notif.Subtype == nil || *notif.Subtype != "GRACE_PERIOD" {
			t.Errorf("unexpected notif: %+v", notif)
		}

		renewalClaims := AppStoreRenewalInfoClaims{
			OriginalTransactionID:  "orig_x5c_1",
			AutoRenewProductID:     domain.ProductTier2Monthly,
			ProductID:              domain.ProductTier2Monthly,
			AutoRenewStatus:        1,
			GracePeriodExpiresDate: now.Add(16 * 24 * time.Hour).UnixMilli(),
			Environment:            "Production",
		}
		ren, err := verifier.VerifyRenewalInfo(context.Background(), trustedRig.signJWS(t, renewalClaims))
		if err != nil {
			t.Fatalf("VerifyRenewalInfo failed: %v", err)
		}
		if ren.GracePeriodExpiresDate == nil {
			t.Errorf("expected GracePeriodExpiresDate to be parsed")
		}
	})

	t.Run("tampered payload with valid x5c chain is rejected with ErrInvalidSignature", func(t *testing.T) {
		claims := AppStoreTransactionClaims{
			TransactionID: "tx_honest",
			BundleID:      "com.therapet.app",
			ProductID:     domain.ProductTier1Monthly,
			PurchaseDate:  now.UnixMilli(),
			Environment:   "Production",
		}
		signed := trustedRig.signJWS(t, claims)

		// Replace payload segment with upgraded tier2 claim without re-signing
		forgedClaims := claims
		forgedClaims.ProductID = domain.ProductTier2Yearly
		forgedBytes, _ := json.Marshal(forgedClaims)
		forgedSeg := base64.RawURLEncoding.EncodeToString(forgedBytes)

		var parts [3]string
		_, _ = fmt.Sscanf(signed, "%s", &parts[0])
		segs := splitThree(signed)
		tamperedJWS := segs[0] + "." + forgedSeg + "." + segs[2]

		_, err := verifier.VerifyTransaction(context.Background(), tamperedJWS)
		if !errors.Is(err, ErrInvalidSignature) {
			t.Fatalf("expected ErrInvalidSignature on tampered payload, got: %v", err)
		}
	})

	t.Run("JWS signed by untrusted rogue Root CA is rejected with ErrUntrustedCertChain", func(t *testing.T) {
		rogueRig := newApplePKIRig(t, now.Add(-1*time.Hour), now.Add(24*time.Hour))
		claims := AppStoreTransactionClaims{
			TransactionID: "tx_rogue",
			BundleID:      "com.therapet.app",
			ProductID:     domain.ProductTier2Yearly,
			PurchaseDate:  now.UnixMilli(),
			Environment:   "Production",
		}
		rogueJWS := rogueRig.signJWS(t, claims)

		_, err := verifier.VerifyTransaction(context.Background(), rogueJWS)
		if !errors.Is(err, ErrUntrustedCertChain) {
			t.Fatalf("expected ErrUntrustedCertChain for rogue root CA, got: %v", err)
		}
	})

	t.Run("expired x5c certificate chain is rejected with ErrUntrustedCertChain", func(t *testing.T) {
		expiredRig := newApplePKIRig(t, now.Add(-48*time.Hour), now.Add(-24*time.Hour))
		expVerifier := NewAppleStoreKitVerifier("production").
			WithRootCAs(expiredRig.rootPool).
			WithCurrentTime(func() time.Time { return now })

		claims := AppStoreTransactionClaims{
			TransactionID: "tx_exp_cert",
			BundleID:      "com.therapet.app",
			ProductID:     domain.ProductTier1Monthly,
			PurchaseDate:  now.UnixMilli(),
			Environment:   "Production",
		}
		_, err := expVerifier.VerifyTransaction(context.Background(), expiredRig.signJWS(t, claims))
		if !errors.Is(err, ErrUntrustedCertChain) {
			t.Fatalf("expected ErrUntrustedCertChain for expired certificate, got: %v", err)
		}
	})

	t.Run("unsigned JWS without x5c header is rejected when x5c is required", func(t *testing.T) {
		claims := AppStoreTransactionClaims{
			TransactionID: "tx_no_x5c",
			BundleID:      "com.therapet.app",
			ProductID:     domain.ProductTier2Yearly,
			PurchaseDate:  now.UnixMilli(),
			Environment:   "Production",
		}
		_, err := verifier.VerifyTransaction(context.Background(), makeTestJWS(claims))
		if !errors.Is(err, ErrMissingX5C) {
			t.Fatalf("expected ErrMissingX5C when x5c header is absent, got: %v", err)
		}
	})

	t.Run("malformed JWS strings fail closed", func(t *testing.T) {
		for _, bad := range []string{"only_one_part", "a.!!!bad_base64!!!.c", "a." + base64.RawURLEncoding.EncodeToString([]byte("{bad_json")) + ".c"} {
			if _, err := verifier.VerifyTransaction(context.Background(), bad); err == nil {
				t.Errorf("expected VerifyTransaction error for %q", bad)
			}
			if _, err := verifier.VerifyNotification(context.Background(), bad); err == nil {
				t.Errorf("expected VerifyNotification error for %q", bad)
			}
			if _, err := verifier.VerifyRenewalInfo(context.Background(), bad); err == nil {
				t.Errorf("expected VerifyRenewalInfo error for %q", bad)
			}
		}
	})

	t.Run("WithBundleID, WithRequireX5C, RevocationDate, and OfferType=1", func(t *testing.T) {
		customV := NewAppleStoreKitVerifier("production").
			WithBundleID("com.therapet.custom").
			WithRequireX5C(false)

		revMs := now.UnixMilli()
		claims := AppStoreTransactionClaims{
			TransactionID:         "tx_custom",
			OriginalTransactionID: "orig_custom",
			BundleID:              "com.therapet.custom",
			ProductID:             domain.ProductTier1Monthly,
			PurchaseDate:          now.UnixMilli(),
			RevocationDate:        revMs,
			OfferType:             1,
			Environment:           "Production",
		}
		tx, err := customV.VerifyTransaction(context.Background(), makeTestJWS(claims))
		if err != nil {
			t.Fatalf("expected custom bundle ID to pass, got: %v", err)
		}
		if !tx.IsTrial || tx.RevokedAt == nil {
			t.Errorf("expected IsTrial=true and RevokedAt!=nil, got: %+v", tx)
		}

		// VerifyRenewalInfo rejects Xcode in production
		_, err = customV.VerifyRenewalInfo(context.Background(), makeTestJWS(AppStoreRenewalInfoClaims{
			OriginalTransactionID: "orig_custom",
			Environment:           "Xcode",
		}))
		if !errors.Is(err, ErrXcodeInProduction) {
			t.Errorf("expected ErrXcodeInProduction for VerifyRenewalInfo, got: %v", err)
		}
	})
}

func splitThree(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '.' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	out = append(out, s[start:])
	return out
}
