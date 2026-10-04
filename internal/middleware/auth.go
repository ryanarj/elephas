package middleware

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"elephas/internal/auth"
	"elephas/internal/domain"
	"elephas/internal/repository"
)

type contextKey string

const (
	UserIDKey   contextKey = "user_id"
	IdentityKey contextKey = "identity"
)

// AuthConfig configures the authentication middleware.
type AuthConfig struct {
	Verifier    auth.TokenVerifier
	UserRepo    *repository.UserRepository
	Cache       *auth.IdentityCache
	DevMode     bool
	PublicPaths []string
}

// NewAuthMiddleware creates a production-grade, high-scale authentication middleware.
func NewAuthMiddleware(cfg AuthConfig) func(http.Handler) http.Handler {
	if cfg.Cache == nil {
		cfg.Cache = auth.NewIdentityCache(0) // Default 15m TTL
	}
	if cfg.Verifier == nil {
		cfg.Verifier = auth.NewDevVerifier("usr_99XBYZ000000000000000000", nil)
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			path := r.URL.Path

			// Check if the current route is marked public
			isPublic := false
			for _, pub := range cfg.PublicPaths {
				if strings.HasPrefix(path, pub) {
					isPublic = true
					break
				}
			}

			authHeader := r.Header.Get("Authorization")
			var token string
			if authHeader != "" && strings.HasPrefix(authHeader, "Bearer ") {
				token = strings.TrimPrefix(authHeader, "Bearer ")
				token = strings.TrimSpace(token)
			}

			// If no token is provided
			if token == "" {
				if isPublic {
					next.ServeHTTP(w, r)
					return
				}

				if cfg.DevMode {
					// In dev mode, allow unauthenticated fallback for development ease
					devIdentity := &domain.Identity{
						UserID:        "usr_99XBYZ000000000000000000",
						Email:         "dev@elephas.app",
						DisplayName:   "Development User",
						AuthProvider:  "dev",
						EmailVerified: true,
						Roles:         []string{"user"},
					}
					ctx := context.WithValue(r.Context(), UserIDKey, devIdentity.UserID)
					ctx = context.WithValue(ctx, IdentityKey, devIdentity)
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}

				respondUnauthorized(w, "missing or malformed authorization bearer token")
				return
			}

			// Verify the token cryptographically
			identity, err := cfg.Verifier.VerifyToken(r.Context(), token)
			if err != nil {
				if isPublic {
					// If the route is public, proceed even if an optional token is invalid
					next.ServeHTTP(w, r)
					return
				}
				respondUnauthorized(w, err.Error())
				return
			}

			// Throttle Just-In-Time (JIT) user synchronization using IdentityCache
			if cfg.UserRepo != nil && !cfg.Cache.IsSynced(identity.UserID) {
				dbUser := &domain.User{
					UserID:        identity.UserID,
					Email:         identity.Email,
					DisplayName:   identity.DisplayName,
					AuthProvider:  identity.AuthProvider,
					EmailVerified: identity.EmailVerified,
					IsActive:      true,
				}
				if err := cfg.UserRepo.UpsertUser(r.Context(), dbUser); err == nil {
					cfg.Cache.MarkSynced(identity.UserID)
				}
			}

			// Inject UserID and full Identity into request context
			ctx := context.WithValue(r.Context(), UserIDKey, identity.UserID)
			ctx = context.WithValue(ctx, IdentityKey, identity)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// AuthMiddleware provides a backward-compatible wrapper using default DevMode.
func AuthMiddleware(next http.Handler) http.Handler {
	return NewAuthMiddleware(AuthConfig{
		DevMode:     true,
		PublicPaths: []string{"/health", "/metrics", "/v1/webhooks"},
	})(next)
}

// GetUserID retrieves the authenticated UserID from the request context.
// Returns a default fallback if not found.
func GetUserID(r *http.Request) string {
	if r == nil {
		return "usr_99XBYZ000000000000000000"
	}
	userID, ok := r.Context().Value(UserIDKey).(string)
	if !ok || userID == "" {
		return "usr_99XBYZ000000000000000000"
	}
	return userID
}

// GetIdentity retrieves the full domain.Identity from context, or nil if unauthenticated.
func GetIdentity(ctx context.Context) *domain.Identity {
	if ctx == nil {
		return nil
	}
	identity, ok := ctx.Value(IdentityKey).(*domain.Identity)
	if !ok {
		return nil
	}
	return identity
}

func respondUnauthorized(w http.ResponseWriter, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = w.Write([]byte(fmt.Sprintf(
		`{"type":"about:blank","title":"Unauthorized","status":401,"detail":"%s"}`,
		detail,
	)))
}
