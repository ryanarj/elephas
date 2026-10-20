package subscription

import (
	"context"
	"fmt"
	"time"

	"elephas/internal/domain"
	"elephas/internal/repository"
)

type QuotaService struct {
	usageRepo *repository.UsageCounterRepository
	userRepo  *repository.UserRepository
	resolver  *EntitlementResolver
}

func NewQuotaService(
	usageRepo *repository.UsageCounterRepository,
	userRepo *repository.UserRepository,
	resolver *EntitlementResolver,
) *QuotaService {
	return &QuotaService{
		usageRepo: usageRepo,
		userRepo:  userRepo,
		resolver:  resolver,
	}
}

// ResolveTier returns the user's current effective tier, defaulting to TierFree.
func (s *QuotaService) ResolveTier(ctx context.Context, userID string) string {
	if s.resolver == nil {
		return domain.TierFree
	}
	snap, err := s.resolver.ResolveEntitlements(ctx, userID)
	if err != nil || snap == nil || snap.Tier == "" {
		return domain.TierFree
	}
	return snap.Tier
}

// GetWindow calculates local day start and next day reset boundary in UTC based on user timezone.
func (s *QuotaService) GetWindow(ctx context.Context, userID string, now time.Time) (windowStart, windowEnd time.Time, resetsAt time.Time, err error) {
	tzName := "UTC"
	if s.userRepo != nil {
		if t, err := s.userRepo.GetUserTimezone(ctx, userID); err == nil && t != "" {
			tzName = t
		}
	}

	loc, err := time.LoadLocation(tzName)
	if err != nil {
		loc = time.UTC
	}

	localNow := now.In(loc)
	start := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc).UTC()
	end := time.Date(localNow.Year(), localNow.Month(), localNow.Day()+1, 0, 0, 0, 0, loc).UTC()

	return start, end, end, nil
}

// CheckQuota non-mutating check of user allowance.
func (s *QuotaService) CheckQuota(ctx context.Context, userID, featureKey, resourceID string) (bool, domain.QuotaStatus, error) {
	snap, err := s.resolver.ResolveEntitlements(ctx, userID)
	if err != nil {
		return false, domain.QuotaStatus{}, fmt.Errorf("failed to resolve entitlements: %w", err)
	}

	limit, exists := snap.Quotas[featureKey]
	if !exists {
		// Fail closed if quota key is unconfigured
		return false, domain.QuotaStatus{}, fmt.Errorf("unconfigured quota feature: %s", featureKey)
	}

	now := time.Now()
	winStart, _, resetsAt, err := s.GetWindow(ctx, userID, now)
	if err != nil {
		return false, domain.QuotaStatus{}, err
	}

	if limit.Allowed == -1 {
		// Unlimited
		return true, domain.QuotaStatus{Allowed: -1, Used: 0, ResetsAt: resetsAt}, nil
	}

	used, err := s.usageRepo.GetUsage(ctx, userID, featureKey, resourceID, winStart)
	if err != nil {
		return false, domain.QuotaStatus{}, err
	}

	status := domain.QuotaStatus{
		Allowed:  limit.Allowed,
		Used:     used,
		ResetsAt: resetsAt,
	}

	return used < limit.Allowed, status, nil
}

// ConsumeQuota atomically consumes quota allowance.
func (s *QuotaService) ConsumeQuota(ctx context.Context, userID, featureKey, resourceID string, amount int) (bool, domain.QuotaStatus, error) {
	snap, err := s.resolver.ResolveEntitlements(ctx, userID)
	if err != nil {
		return false, domain.QuotaStatus{}, fmt.Errorf("failed to resolve entitlements: %w", err)
	}

	limit, exists := snap.Quotas[featureKey]
	if !exists {
		return false, domain.QuotaStatus{}, fmt.Errorf("unconfigured quota feature: %s", featureKey)
	}

	now := time.Now()
	winStart, winEnd, resetsAt, err := s.GetWindow(ctx, userID, now)
	if err != nil {
		return false, domain.QuotaStatus{}, err
	}

	newCount, allowed, err := s.usageRepo.ConsumeUsage(
		ctx, userID, featureKey, resourceID, winStart, winEnd, amount, limit.Allowed,
	)
	if err != nil {
		return false, domain.QuotaStatus{}, err
	}

	status := domain.QuotaStatus{
		Allowed:  limit.Allowed,
		Used:     newCount,
		ResetsAt: resetsAt,
	}

	return allowed, status, nil
}

// ReserveQuota reserves 1 slot for an asynchronous or LLM streaming call.
func (s *QuotaService) ReserveQuota(ctx context.Context, userID, featureKey, resourceID string) (bool, time.Time, error) {
	snap, err := s.resolver.ResolveEntitlements(ctx, userID)
	if err != nil {
		return false, time.Time{}, err
	}

	limit, exists := snap.Quotas[featureKey]
	if !exists {
		return false, time.Time{}, fmt.Errorf("unconfigured quota feature: %s", featureKey)
	}

	now := time.Now()
	winStart, winEnd, resetsAt, err := s.GetWindow(ctx, userID, now)
	if err != nil {
		return false, time.Time{}, err
	}

	if limit.Allowed == -1 {
		return true, resetsAt, nil
	}

	allowed, err := s.usageRepo.ReserveUsage(ctx, userID, featureKey, resourceID, winStart, winEnd, limit.Allowed)
	if err != nil {
		return false, resetsAt, err
	}

	return allowed, resetsAt, nil
}

// FinalizeQuota finalizes an asynchronous reservation.
func (s *QuotaService) FinalizeQuota(ctx context.Context, userID, featureKey, resourceID string, success bool) error {
	now := time.Now()
	winStart, _, _, err := s.GetWindow(ctx, userID, now)
	if err != nil {
		return err
	}
	return s.usageRepo.FinalizeUsage(ctx, userID, featureKey, resourceID, winStart, success)
}
