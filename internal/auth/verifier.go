package auth

import (
	"context"
	"errors"

	"elephas/internal/domain"
)

var (
	ErrMissingToken = errors.New("authorization header is missing or malformed")
	ErrInvalidToken = errors.New("token signature or claims are invalid")
	ErrExpiredToken = errors.New("token has expired")
	ErrUserInactive = errors.New("user account is deactivated")
)

// TokenVerifier defines the provider-agnostic interface for verifying incoming bearer tokens.
// Implementations can be local HMAC (for dev/tests), OIDC/JWKS (for external IdPs like Supabase,
// Clerk, Auth0, Firebase), or Dev fallback (for offline development).
type TokenVerifier interface {
	VerifyToken(ctx context.Context, tokenString string) (*domain.Identity, error)
}
