package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"elephas/internal/domain"

	"github.com/golang-jwt/jwt/v5"
)

// HMACVerifier validates symmetric HS256 JWTs using a shared secret.
// Ideal for local development, automated integration tests, and standalone deployments.
type HMACVerifier struct {
	secret   []byte
	issuer   string
	audience string
}

// NewHMACVerifier creates a verifier with the given secret and optional issuer/audience.
func NewHMACVerifier(secret string, issuer string, audience string) *HMACVerifier {
	return &HMACVerifier{
		secret:   []byte(secret),
		issuer:   issuer,
		audience: audience,
	}
}

// VerifyToken decodes and cryptographically verifies the token signature and claims.
func (v *HMACVerifier) VerifyToken(ctx context.Context, tokenString string) (*domain.Identity, error) {
	if tokenString == "" {
		return nil, ErrMissingToken
	}

	token, err := jwt.Parse(tokenString, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return v.secret, nil
	},
		jwt.WithExpirationRequired(),
	)

	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrExpiredToken
		}
		return nil, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}

	if !token.Valid {
		return nil, ErrInvalidToken
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return nil, ErrInvalidToken
	}

	// Validate issuer if configured
	if v.issuer != "" {
		iss, _ := claims.GetIssuer()
		if iss != v.issuer {
			return nil, fmt.Errorf("%w: issuer mismatch", ErrInvalidToken)
		}
	}

	// Validate audience if configured
	if v.audience != "" {
		aud, _ := claims.GetAudience()
		var audMatch bool
		for _, a := range aud {
			if a == v.audience {
				audMatch = true
				break
			}
		}
		if !audMatch {
			return nil, fmt.Errorf("%w: audience mismatch", ErrInvalidToken)
		}
	}

	sub, _ := claims.GetSubject()
	if sub == "" {
		return nil, fmt.Errorf("%w: missing subject (sub) claim", ErrInvalidToken)
	}

	email, _ := claims["email"].(string)
	displayName, _ := claims["name"].(string)
	if displayName == "" {
		displayName, _ = claims["display_name"].(string)
	}

	authProvider, _ := claims["auth_provider"].(string)
	if authProvider == "" {
		authProvider = "local"
	}

	emailVerified, _ := claims["email_verified"].(bool)

	var roles []string
	if rawRoles, ok := claims["roles"].([]interface{}); ok {
		for _, r := range rawRoles {
			if roleStr, ok := r.(string); ok {
				roles = append(roles, roleStr)
			}
		}
	}

	return &domain.Identity{
		UserID:        sub,
		Email:         email,
		DisplayName:   displayName,
		AuthProvider:  authProvider,
		EmailVerified: emailVerified,
		Roles:         roles,
		RawClaims:     claims,
	}, nil
}

// GenerateToken generates a signed HS256 JWT for testing or local development.
func (v *HMACVerifier) GenerateToken(identity *domain.Identity, ttl time.Duration) (string, error) {
	if identity == nil || identity.UserID == "" {
		return "", errors.New("identity with valid user_id is required")
	}

	now := time.Now()
	claims := jwt.MapClaims{
		"sub":            identity.UserID,
		"email":          identity.Email,
		"name":           identity.DisplayName,
		"auth_provider":  identity.AuthProvider,
		"email_verified": identity.EmailVerified,
		"iat":            now.Unix(),
		"exp":            now.Add(ttl).Unix(),
	}

	if v.issuer != "" {
		claims["iss"] = v.issuer
	}
	if v.audience != "" {
		claims["aud"] = v.audience
	}
	if len(identity.Roles) > 0 {
		claims["roles"] = identity.Roles
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(v.secret)
}
