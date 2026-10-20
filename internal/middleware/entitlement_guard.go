package middleware

import (
	"encoding/json"
	"net/http"

	"elephas/internal/domain"
	"elephas/internal/subscription"
)

// Respond402 writes an authoritative HTTP 402 Payment Required response.
func Respond402(w http.ResponseWriter, detail domain.PaymentRequiredDetail) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusPaymentRequired)
	_ = json.NewEncoder(w).Encode(domain.PaymentRequiredError{
		Error: detail,
	})
}

// RequireFeature creates a middleware that verifies the user has access to a specific feature key.
func RequireFeature(resolver *subscription.EntitlementResolver, featureKey string, requiredTier string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID := GetUserID(r)
			if userID == "" {
				http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
				return
			}

			snap, err := resolver.ResolveEntitlements(r.Context(), userID)
			if err != nil {
				http.Error(w, `{"error":"entitlement_unavailable"}`, http.StatusServiceUnavailable)
				return
			}

			if !snap.Features[featureKey] {
				Respond402(w, domain.PaymentRequiredDetail{
					Code:         domain.ErrCodeFeatureLocked,
					Message:      "Feature is locked for the current subscription tier.",
					Feature:      featureKey,
					RequiredTier: requiredTier,
					CurrentTier:  snap.Tier,
				})
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// RequireQuota creates a middleware that verifies and consumes a usage quota for an incoming request.
func RequireQuota(
	quotaSvc *subscription.QuotaService,
	featureKey string,
	requiredTier string,
	resourceIDExtractor func(r *http.Request) string,
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID := GetUserID(r)
			if userID == "" {
				http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
				return
			}

			resourceID := ""
			if resourceIDExtractor != nil {
				resourceID = resourceIDExtractor(r)
			}

			allowed, status, err := quotaSvc.ConsumeQuota(r.Context(), userID, featureKey, resourceID, 1)
			if err != nil {
				http.Error(w, `{"error":"entitlement_unavailable"}`, http.StatusServiceUnavailable)
				return
			}

			if !allowed {
				Respond402(w, domain.PaymentRequiredDetail{
					Code:         domain.ErrCodeQuotaExceeded,
					Message:      "Usage quota exceeded for current time window.",
					Feature:      featureKey,
					RequiredTier: requiredTier,
					CurrentTier:  quotaSvc.ResolveTier(r.Context(), userID),
					Quota: &domain.QuotaStatusError{
						Allowed:  status.Allowed,
						Used:     status.Used,
						ResetsAt: status.ResetsAt,
					},
				})
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
