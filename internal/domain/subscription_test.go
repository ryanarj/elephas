package domain

import (
	"testing"
	"time"
)

func TestTierRank(t *testing.T) {
	if TierRank(TierThrive) <= TierRank(TierCalm) {
		t.Errorf("expected Thrive rank > Calm rank, got %d <= %d", TierRank(TierThrive), TierRank(TierCalm))
	}
	if TierRank(TierCalm) <= TierRank(TierFree) {
		t.Errorf("expected Calm rank > Free rank, got %d <= %d", TierRank(TierCalm), TierRank(TierFree))
	}
	if TierRank("unknown") != -1 {
		t.Errorf("expected unknown tier rank -1, got %d", TierRank("unknown"))
	}
}

func TestSubscription_IsEntitled(t *testing.T) {
	now := time.Now()
	future := now.Add(24 * time.Hour)
	past := now.Add(-24 * time.Hour)

	tests := []struct {
		name                 string
		status               string
		expiresAt            *time.Time
		gracePeriodExpiresAt *time.Time
		want                 bool
	}{
		{
			name:      "active unexpired",
			status:    SubStatusActive,
			expiresAt: &future,
			want:      true,
		},
		{
			name:      "active expired",
			status:    SubStatusActive,
			expiresAt: &past,
			want:      false,
		},
		{
			name:      "trial unexpired",
			status:    SubStatusInTrial,
			expiresAt: &future,
			want:      true,
		},
		{
			name:      "cancelled but unexpired",
			status:    SubStatusCancelled,
			expiresAt: &future,
			want:      true,
		},
		{
			name:      "cancelled and expired",
			status:    SubStatusCancelled,
			expiresAt: &past,
			want:      false,
		},
		{
			name:                 "in grace period unexpired",
			status:               SubStatusInGracePeriod,
			expiresAt:            &past,
			gracePeriodExpiresAt: &future,
			want:                 true,
		},
		{
			name:                 "in grace period expired",
			status:               SubStatusInGracePeriod,
			expiresAt:            &past,
			gracePeriodExpiresAt: &past,
			want:                 false,
		},
		{
			name:      "billing retry without grace",
			status:    SubStatusInBillingRetry,
			expiresAt: &future,
			want:      false,
		},
		{
			name:      "refunded",
			status:    SubStatusRefunded,
			expiresAt: &future,
			want:      false,
		},
		{
			name:      "revoked",
			status:    SubStatusRevoked,
			expiresAt: &future,
			want:      false,
		},
		{
			name:      "expired",
			status:    SubStatusExpired,
			expiresAt: &past,
			want:      false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sub := Subscription{
				Status:               tc.status,
				ExpiresAt:            tc.expiresAt,
				GracePeriodExpiresAt: tc.gracePeriodExpiresAt,
			}
			if got := sub.IsEntitled(now); got != tc.want {
				t.Errorf("IsEntitled() = %v, want %v", got, tc.want)
			}
		})
	}
}
