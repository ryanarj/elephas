package auth

import (
	"context"
	"strings"

	"elephas/internal/domain"
)

// DevVerifier provides permissive fallback authentication for local development,
// offline iOS simulator runs, and backwards-compatible unit testing.
type DevVerifier struct {
	fallbackUserID string
	innerVerifier  TokenVerifier
}

// NewDevVerifier creates a DevVerifier with an optional inner verifier.
func NewDevVerifier(fallbackUserID string, inner TokenVerifier) *DevVerifier {
	if fallbackUserID == "" {
		fallbackUserID = "usr_99XBYZ000000000000000000"
	}
	return &DevVerifier{
		fallbackUserID: fallbackUserID,
		innerVerifier:  inner,
	}
}

// VerifyToken attempts verification using the inner verifier if available.
// If the token is empty, not a JWT, or verification fails in dev mode,
// it gracefully returns a development identity instead of rejecting.
func (v *DevVerifier) VerifyToken(ctx context.Context, tokenString string) (*domain.Identity, error) {
	tokenString = strings.TrimSpace(tokenString)

	// If inner verifier succeeds, use its verified identity
	if v.innerVerifier != nil && tokenString != "" && strings.Count(tokenString, ".") == 2 {
		if id, err := v.innerVerifier.VerifyToken(ctx, tokenString); err == nil {
			return id, nil
		}
	}

	// Dev fallback logic: accept custom bearer string or default user ID
	userID := v.fallbackUserID
	if tokenString != "" {
		userID = tokenString
	}

	return &domain.Identity{
		UserID:        userID,
		Email:         userID + "@dev.elephas.app",
		DisplayName:   "Development User",
		AuthProvider:  "dev",
		EmailVerified: true,
		Roles:         []string{"user", "admin"},
	}, nil
}
