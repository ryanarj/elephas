package subscription

import (
	"context"
	"fmt"
	"sync"
	"time"

	"elephas/internal/domain"
	"elephas/internal/repository"
)

// Canonical required feature keys for startup completeness verification
var CanonicalFeatureKeys = []string{
	"clinical_report_view",
	"clinical_pdf_export",
	"specialist_dossier",
	"medication_efficacy_report",
	"cross_pet_report",
	"csv_export",
	"departure_trainer",
	"audio_soundscape",
	"live_activities",
	"daily_check_ins",
	"ai_messages",
	"max_pets",
	"max_triggers",
	"max_medications",
	"max_caregivers",
	"history_days",
}

type cachedSnapshot struct {
	snapshot  *domain.EntitlementSnapshot
	expiresAt time.Time
}

type EntitlementResolver struct {
	subRepo     *repository.SubscriptionRepository
	catalogRepo *repository.TierCatalogRepository
	usageRepo   *repository.UsageCounterRepository
	userRepo    *repository.UserRepository

	mu    sync.RWMutex
	cache map[string]cachedSnapshot
	ttl   time.Duration
}

func NewEntitlementResolver(
	subRepo *repository.SubscriptionRepository,
	catalogRepo *repository.TierCatalogRepository,
	usageRepo *repository.UsageCounterRepository,
	userRepo *repository.UserRepository,
) *EntitlementResolver {
	return &EntitlementResolver{
		subRepo:     subRepo,
		catalogRepo: catalogRepo,
		usageRepo:   usageRepo,
		userRepo:    userRepo,
		cache:       make(map[string]cachedSnapshot),
		ttl:         5 * time.Minute,
	}
}

// InvalidateUserCache clears any cached entitlements for a user.
func (r *EntitlementResolver) InvalidateUserCache(userID string) {
	r.mu.Lock()
	delete(r.cache, userID)
	r.mu.Unlock()
}

// ValidateCompleteness verifies that all tiers have all canonical features defined.
func (r *EntitlementResolver) ValidateCompleteness(ctx context.Context) error {
	if r.catalogRepo == nil {
		return fmt.Errorf("catalog repository is nil")
	}
	return r.catalogRepo.ValidateCompleteness(ctx, CanonicalFeatureKeys)
}

// ResolveEntitlements evaluates active subscriptions, calculates MaxTier, and returns the user's entitlement snapshot.
func (r *EntitlementResolver) ResolveEntitlements(ctx context.Context, userID string) (*domain.EntitlementSnapshot, error) {
	now := time.Now()

	// 1. Check in-memory cache
	r.mu.RLock()
	cached, ok := r.cache[userID]
	r.mu.RUnlock()

	if ok && cached.expiresAt.After(now) {
		return cached.snapshot, nil
	}

	// 2. Fetch active subscriptions from repository
	var activeSubs []domain.Subscription
	if r.subRepo != nil {
		subs, err := r.subRepo.GetActiveSubscriptionsByUserID(ctx, userID)
		if err != nil {
			return nil, fmt.Errorf("failed to fetch active subscriptions: %w", err)
		}
		activeSubs = subs
	}

	// 3. Determine effective highest tier
	effectiveTier := domain.TierFree
	effectiveRank := 0
	effectiveStatus := domain.SubStatusActive
	var effectiveExpiresAt *time.Time
	isFounding := false

	for _, sub := range activeSubs {
		if !sub.IsEntitled(now) {
			continue
		}
		rank := domain.TierRank(sub.Tier)
		if rank > effectiveRank {
			effectiveRank = rank
			effectiveTier = sub.Tier
			effectiveStatus = sub.Status
			effectiveExpiresAt = sub.ExpiresAt
		} else if rank == effectiveRank && rank > 0 {
			// Prefer further out expiration
			if sub.ExpiresAt != nil && (effectiveExpiresAt == nil || sub.ExpiresAt.After(*effectiveExpiresAt)) {
				effectiveExpiresAt = sub.ExpiresAt
				effectiveStatus = sub.Status
			}
		}

		if sub.Source == domain.SubSourceComp && sub.CompReason != nil && *sub.CompReason == "grandfather" {
			isFounding = true
		}
	}

	// 4. Query tier limits from catalog
	tierLimits, err := r.catalogRepo.GetTierLimitsByTier(ctx, effectiveTier)
	if err != nil {
		return nil, fmt.Errorf("failed to get limits for tier %q: %w", effectiveTier, err)
	}

	features := make(map[string]bool)
	quotas := make(map[string]domain.QuotaStatus)
	capacities := make(map[string]int)

	// User timezone for quota reset calculation
	userTZ := "UTC"
	if r.userRepo != nil {
		if tz, err := r.userRepo.GetUserTimezone(ctx, userID); err == nil && tz != "" {
			userTZ = tz
		}
	}
	loc, err := time.LoadLocation(userTZ)
	if err != nil {
		loc = time.UTC
	}

	localNow := now.In(loc)
	windowStart := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc).UTC()
	resetsAt := time.Date(localNow.Year(), localNow.Month(), localNow.Day()+1, 0, 0, 0, 0, loc).UTC()

	// Get active usage counters for user today
	var currentUsages map[string]int
	if r.usageRepo != nil {
		if u, err := r.usageRepo.GetUserActiveUsageSummary(ctx, userID, windowStart); err == nil {
			currentUsages = u
		}
	}

	for _, l := range tierLimits {
		switch l.LimitKind {
		case domain.LimitKindFeatureAccess, domain.LimitKindProductCapability:
			features[l.FeatureKey] = (l.LimitValue > 0)
		case domain.LimitKindUsageQuota:
			used := 0
			if currentUsages != nil {
				used = currentUsages[l.FeatureKey]
			}
			quotas[l.FeatureKey] = domain.QuotaStatus{
				Allowed:  l.LimitValue,
				Used:     used,
				ResetsAt: resetsAt,
			}
		case domain.LimitKindCapacity, domain.LimitKindRetention:
			capacities[l.FeatureKey] = l.LimitValue
		}
	}

	tierName := "Essentials"
	switch effectiveTier {
	case domain.TierCalm:
		tierName = "Calm"
	case domain.TierThrive:
		tierName = "Thrive"
	}

	snapshot := &domain.EntitlementSnapshot{
		Tier:        effectiveTier,
		TierName:    tierName,
		Status:      effectiveStatus,
		Features:    features,
		Quotas:      quotas,
		Capacities:  capacities,
		ExpiresAt:   effectiveExpiresAt,
		IsFounding:  isFounding,
	}

	// 5. Store in cache
	r.mu.Lock()
	cacheExpiry := now.Add(r.ttl)
	if effectiveExpiresAt != nil && effectiveExpiresAt.Before(cacheExpiry) {
		cacheExpiry = *effectiveExpiresAt
	}
	r.cache[userID] = cachedSnapshot{
		snapshot:  snapshot,
		expiresAt: cacheExpiry,
	}
	r.mu.Unlock()

	return snapshot, nil
}
