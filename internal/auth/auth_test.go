package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"elephas/internal/domain"

	"github.com/golang-jwt/jwt/v5"
)

func TestHMACVerifier_ValidToken(t *testing.T) {
	secret := "test-secret-key-1234567890123456"
	verifier := NewHMACVerifier(secret, "therapet-test", "therapet-api")

	identity := &domain.Identity{
		UserID:        "usr_123456",
		Email:         "petparent@example.com",
		DisplayName:   "Sarah Jenkins",
		AuthProvider:  "email",
		EmailVerified: true,
		Roles:         []string{"user"},
	}

	tokenStr, err := verifier.GenerateToken(identity, 1*time.Hour)
	if err != nil {
		t.Fatalf("Failed to generate token: %v", err)
	}

	verified, err := verifier.VerifyToken(context.Background(), tokenStr)
	if err != nil {
		t.Fatalf("Expected token to verify successfully, got: %v", err)
	}

	if verified.UserID != identity.UserID {
		t.Errorf("Expected UserID %s, got %s", identity.UserID, verified.UserID)
	}
	if verified.Email != identity.Email {
		t.Errorf("Expected Email %s, got %s", identity.Email, verified.Email)
	}
	if verified.DisplayName != identity.DisplayName {
		t.Errorf("Expected DisplayName %s, got %s", identity.DisplayName, verified.DisplayName)
	}
}

func TestHMACVerifier_ExpiredToken(t *testing.T) {
	secret := "test-secret-key-1234567890123456"
	verifier := NewHMACVerifier(secret, "", "")

	identity := &domain.Identity{
		UserID: "usr_expired",
		Email:  "expired@example.com",
	}

	// Generate token that expired 10 minutes ago
	tokenStr, err := verifier.GenerateToken(identity, -10*time.Minute)
	if err != nil {
		t.Fatalf("Failed to generate token: %v", err)
	}

	_, err = verifier.VerifyToken(context.Background(), tokenStr)
	if err == nil {
		t.Fatalf("Expected error for expired token, got nil")
	}
	if err != ErrExpiredToken {
		t.Errorf("Expected ErrExpiredToken, got: %v", err)
	}
}

func TestHMACVerifier_TamperedSignature(t *testing.T) {
	verifierA := NewHMACVerifier("secret-A-1234567890123456", "", "")
	verifierB := NewHMACVerifier("secret-B-1234567890123456", "", "")

	identity := &domain.Identity{UserID: "usr_tamper", Email: "tamper@example.com"}
	tokenStr, err := verifierA.GenerateToken(identity, 1*time.Hour)
	if err != nil {
		t.Fatalf("GenerateToken failed: %v", err)
	}

	_, err = verifierB.VerifyToken(context.Background(), tokenStr)
	if err == nil {
		t.Fatalf("Expected verification failure on signature mismatch, got nil")
	}
}

func TestDevVerifier(t *testing.T) {
	dev := NewDevVerifier("usr_default", nil)

	// 1. Missing token falls back to default user ID
	id1, err := dev.VerifyToken(context.Background(), "")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if id1.UserID != "usr_default" {
		t.Errorf("Expected 'usr_default', got '%s'", id1.UserID)
	}

	// 2. Custom string token is accepted as user ID
	id2, err := dev.VerifyToken(context.Background(), "custom_uuid_999")
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if id2.UserID != "custom_uuid_999" {
		t.Errorf("Expected 'custom_uuid_999', got '%s'", id2.UserID)
	}
}

func TestIdentityCache(t *testing.T) {
	cache := NewIdentityCache(50 * time.Millisecond)

	userID := "usr_cache_test"

	if cache.IsSynced(userID) {
		t.Errorf("Expected user not to be synced initially")
	}

	cache.MarkSynced(userID)
	if !cache.IsSynced(userID) {
		t.Errorf("Expected user to be synced after MarkSynced")
	}

	// Wait for TTL expiration
	time.Sleep(60 * time.Millisecond)
	if cache.IsSynced(userID) {
		t.Errorf("Expected cache entry to expire after TTL")
	}

	// Invalidate test
	cache.MarkSynced(userID)
	cache.Invalidate(userID)
	if cache.IsSynced(userID) {
		t.Errorf("Expected invalidated user not to be synced")
	}
}

func TestOIDCVerifier_WithMockJWKS(t *testing.T) {
	// Generate an RSA Key Pair for testing
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("Failed to generate RSA key: %v", err)
	}

	nStr := base64.RawURLEncoding.EncodeToString(privateKey.N.Bytes())
	eBytes := big.NewInt(int64(privateKey.E)).Bytes()
	eStr := base64.RawURLEncoding.EncodeToString(eBytes)

	kid := "test-key-id-1"

	// Mock JWKS HTTP server
	jwksHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		jwks := JWKS{
			Keys: []JWK{
				{
					Kty: "RSA",
					Kid: kid,
					Use: "sig",
					Alg: "RS256",
					N:   nStr,
					E:   eStr,
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jwks)
	})

	server := httptest.NewServer(jwksHandler)
	defer server.Close()

	verifier := NewOIDCVerifier(server.URL, "https://mock-auth.example.com", "therapet-app", 1*time.Hour)

	// Mint an RS256 token signed with privateKey
	claims := jwt.MapClaims{
		"sub":            "usr_oidc_999",
		"email":          "oidc_user@example.com",
		"name":           "Alex Rivera",
		"iss":            "https://mock-auth.example.com",
		"aud":            "therapet-app",
		"exp":            time.Now().Add(1 * time.Hour).Unix(),
		"auth_provider":  "supabase",
		"email_verified": true,
	}

	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = kid

	signedToken, err := token.SignedString(privateKey)
	if err != nil {
		t.Fatalf("Failed to sign token: %v", err)
	}

	// Concurrent verification test (simulating 20 parallel requests to test singleflight & caching)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id, err := verifier.VerifyToken(context.Background(), signedToken)
			if err != nil {
				t.Errorf("Concurrent verify failed: %v", err)
				return
			}
			if id.UserID != "usr_oidc_999" {
				t.Errorf("Expected UserID 'usr_oidc_999', got '%s'", id.UserID)
			}
			if id.AuthProvider != "supabase" {
				t.Errorf("Expected AuthProvider 'supabase', got '%s'", id.AuthProvider)
			}
		}()
	}
	wg.Wait()
}
