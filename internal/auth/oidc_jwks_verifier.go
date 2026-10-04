package auth

import (
	"context"
	"crypto"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"sync"
	"time"

	"elephas/internal/domain"

	"github.com/golang-jwt/jwt/v5"
)

// JWK represents a single JSON Web Key from a standard JWKS endpoint.
type JWK struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
}

// JWKS represents a JSON Web Key Set.
type JWKS struct {
	Keys []JWK `json:"keys"`
}

// OIDCVerifier validates asymmetric RS256/ES256 tokens issued by any standard
// OpenID Connect (OIDC) or OAuth2 Identity Provider (Supabase, Clerk, Auth0, Firebase, Keycloak).
// Public keys are downloaded and cached in-memory with thread-safe refresh, ensuring
// zero-hop local verification at wire speed without calling the external IdP per request.
type OIDCVerifier struct {
	jwksURL    string
	issuer     string
	audience   string
	httpClient *http.Client

	mu        sync.RWMutex
	keys      map[string]crypto.PublicKey
	fetchedAt time.Time
	cacheTTL  time.Duration

	// singleflight group to deduplicate concurrent JWKS fetches
	sfMu sync.Mutex
	sf   map[string]chan struct{}
}

// NewOIDCVerifier creates an OIDC verifier configured for the remote JWKS endpoint.
func NewOIDCVerifier(jwksURL string, issuer string, audience string, cacheTTL time.Duration) *OIDCVerifier {
	if cacheTTL <= 0 {
		cacheTTL = 1 * time.Hour
	}
	return &OIDCVerifier{
		jwksURL:    jwksURL,
		issuer:     issuer,
		audience:   audience,
		httpClient: &http.Client{Timeout: 10 * time.Second},
		keys:       make(map[string]crypto.PublicKey),
		cacheTTL:   cacheTTL,
		sf:         make(map[string]chan struct{}),
	}
}

// VerifyToken cryptographically validates an asymmetric JWT using cached public keys.
func (v *OIDCVerifier) VerifyToken(ctx context.Context, tokenString string) (*domain.Identity, error) {
	if tokenString == "" {
		return nil, ErrMissingToken
	}

	token, err := jwt.Parse(tokenString, func(t *jwt.Token) (interface{}, error) {
		kid, _ := t.Header["kid"].(string)
		if kid == "" {
			return nil, fmt.Errorf("%w: token missing kid header", ErrInvalidToken)
		}

		key, err := v.getKey(ctx, kid)
		if err != nil {
			return nil, err
		}
		return key, nil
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
			return nil, fmt.Errorf("%w: issuer mismatch (%s != %s)", ErrInvalidToken, iss, v.issuer)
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
		return nil, fmt.Errorf("%w: missing subject claim", ErrInvalidToken)
	}

	email, _ := claims["email"].(string)
	displayName, _ := claims["name"].(string)
	if displayName == "" {
		displayName, _ = claims["display_name"].(string)
	}

	authProvider, _ := claims["auth_provider"].(string)
	if authProvider == "" {
		authProvider = "oidc"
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

// getKey returns the public key for the given key ID, refreshing the cache if needed.
func (v *OIDCVerifier) getKey(ctx context.Context, kid string) (crypto.PublicKey, error) {
	v.mu.RLock()
	key, exists := v.keys[kid]
	fresh := time.Since(v.fetchedAt) < v.cacheTTL
	v.mu.RUnlock()

	if exists && fresh {
		return key, nil
	}

	// Key not found or cache expired: perform singleflight refresh
	if err := v.refreshKeysSingleflight(ctx); err != nil {
		// If refresh failed but we have a stale key, proceed gracefully
		if exists {
			return key, nil
		}
		return nil, fmt.Errorf("failed to fetch JWKS keys: %w", err)
	}

	v.mu.RLock()
	key, exists = v.keys[kid]
	v.mu.RUnlock()

	if !exists {
		return nil, fmt.Errorf("%w: unknown key ID (kid: %s)", ErrInvalidToken, kid)
	}

	return key, nil
}

// refreshKeysSingleflight ensures only one concurrent HTTP request fetches the JWKS.
func (v *OIDCVerifier) refreshKeysSingleflight(ctx context.Context) error {
	v.sfMu.Lock()
	if waitChan, inProgress := v.sf["refresh"]; inProgress {
		v.sfMu.Unlock()
		select {
		case <-waitChan:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	waitChan := make(chan struct{})
	v.sf["refresh"] = waitChan
	v.sfMu.Unlock()

	defer func() {
		v.sfMu.Lock()
		delete(v.sf, "refresh")
		close(waitChan)
		v.sfMu.Unlock()
	}()

	return v.fetchAndStoreJWKS(ctx)
}

func (v *OIDCVerifier) fetchAndStoreJWKS(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.jwksURL, nil)
	if err != nil {
		return err
	}

	resp, err := v.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected JWKS HTTP status: %d", resp.StatusCode)
	}

	var jwks JWKS
	if err := json.NewDecoder(resp.Body).Decode(&jwks); err != nil {
		return fmt.Errorf("failed to decode JWKS JSON: %w", err)
	}

	newKeys := make(map[string]crypto.PublicKey)
	for _, k := range jwks.Keys {
		if k.Kty == "RSA" && k.N != "" && k.E != "" {
			pubKey, err := parseRSAPublicKey(k.N, k.E)
			if err == nil {
				newKeys[k.Kid] = pubKey
			}
		}
	}

	v.mu.Lock()
	v.keys = newKeys
	v.fetchedAt = time.Now()
	v.mu.Unlock()

	return nil
}

func parseRSAPublicKey(nStr, eStr string) (*rsa.PublicKey, error) {
	nBytes, err := base64.RawURLEncoding.DecodeString(nStr)
	if err != nil {
		return nil, err
	}

	eBytes, err := base64.RawURLEncoding.DecodeString(eStr)
	if err != nil {
		return nil, err
	}

	n := new(big.Int).SetBytes(nBytes)
	var e int
	for _, b := range eBytes {
		e = (e << 8) | int(b)
	}

	return &rsa.PublicKey{
		N: n,
		E: e,
	}, nil
}
