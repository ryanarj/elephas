package domain

import (
	"testing"
	"time"
)

func TestTierRank(t *testing.T) {
	tests := []struct {
		name string
		tier string
		want int
	}{
		{name: "Essentials (free)", tier: TierFree, want: 0},
		{name: "Calm (tier1)", tier: TierCalm, want: 10},
		{name: "Thrive (tier2)", tier: TierThrive, want: 20},
		{name: "unknown tier", tier: "unknown", want: -1},
		{name: "empty tier", tier: "", want: -1},
		{name: "case mismatch", tier: "TIER1", want: -1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := TierRank(tc.tier); got != tc.want {
				t.Errorf("TierRank(%q) = %d, want %d", tc.tier, got, tc.want)
			}
		})
	}

	if !(TierRank(TierFree) < TierRank(TierCalm) && TierRank(TierCalm) < TierRank(TierThrive)) {
		t.Errorf("expected strict ordering free < tier1 < tier2, got %d, %d, %d",
			TierRank(TierFree), TierRank(TierCalm), TierRank(TierThrive))
	}
}

func TestTierForProduct(t *testing.T) {
	tests := []struct {
		name      string
		productID string
		wantTier  string
		wantOK    bool
	}{
		{name: "Calm monthly", productID: ProductTier1Monthly, wantTier: TierCalm, wantOK: true},
		{name: "Calm yearly", productID: ProductTier1Yearly, wantTier: TierCalm, wantOK: true},
		{name: "Thrive monthly", productID: ProductTier2Monthly, wantTier: TierThrive, wantOK: true},
		{name: "Thrive yearly", productID: ProductTier2Yearly, wantTier: TierThrive, wantOK: true},
		{name: "unknown product", productID: "com.therapet.unknown", wantTier: "", wantOK: false},
		{name: "empty product", productID: "", wantTier: "", wantOK: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tier, ok := TierForProduct(tc.productID)
			if ok != tc.wantOK || tier != tc.wantTier {
				t.Errorf("TierForProduct(%q) = (%q, %v), want (%q, %v)",
					tc.productID, tier, ok, tc.wantTier, tc.wantOK)
			}
		})
	}
}

func TestSubscription_IsEntitled(t *testing.T) {
	now := time.Date(2026, 10, 19, 12, 0, 0, 0, time.UTC)
	future := now.Add(24 * time.Hour)
	past := now.Add(-24 * time.Hour)
	exactNow := now

	tests := []struct {
		name                 string
		status               string
		expiresAt            *time.Time
		gracePeriodExpiresAt *time.Time
		want                 bool
	}{
		// Active status across time boundaries
		{name: "active with nil expiry (lifetime/comp)", status: SubStatusActive, expiresAt: nil, want: true},
		{name: "active with future expiry", status: SubStatusActive, expiresAt: &future, want: true},
		{name: "active with exact now expiry (strict After)", status: SubStatusActive, expiresAt: &exactNow, want: false},
		{name: "active with past expiry", status: SubStatusActive, expiresAt: &past, want: false},

		// Trial status across time boundaries
		{name: "in_trial with nil expiry", status: SubStatusInTrial, expiresAt: nil, want: true},
		{name: "in_trial with future expiry", status: SubStatusInTrial, expiresAt: &future, want: true},
		{name: "in_trial with exact now expiry", status: SubStatusInTrial, expiresAt: &exactNow, want: false},
		{name: "in_trial with past expiry", status: SubStatusInTrial, expiresAt: &past, want: false},

		// Cancelled status across time boundaries
		{name: "cancelled with nil expiry", status: SubStatusCancelled, expiresAt: nil, want: true},
		{name: "cancelled but unexpired", status: SubStatusCancelled, expiresAt: &future, want: true},
		{name: "cancelled at exact now boundary", status: SubStatusCancelled, expiresAt: &exactNow, want: false},
		{name: "cancelled and expired", status: SubStatusCancelled, expiresAt: &past, want: false},

		// Grace period status across time boundaries
		{name: "in_grace_period with future grace expiry", status: SubStatusInGracePeriod, expiresAt: &past, gracePeriodExpiresAt: &future, want: true},
		{name: "in_grace_period with exact now grace expiry", status: SubStatusInGracePeriod, expiresAt: &past, gracePeriodExpiresAt: &exactNow, want: false},
		{name: "in_grace_period with past grace expiry", status: SubStatusInGracePeriod, expiresAt: &past, gracePeriodExpiresAt: &past, want: false},
		{name: "in_grace_period with nil grace expiry", status: SubStatusInGracePeriod, expiresAt: &future, gracePeriodExpiresAt: nil, want: false},

		// Non-entitled terminal or hold statuses regardless of expiry
		{name: "in_billing_retry with future expiry", status: SubStatusInBillingRetry, expiresAt: &future, gracePeriodExpiresAt: &future, want: false},
		{name: "in_billing_retry with nil expiry", status: SubStatusInBillingRetry, expiresAt: nil, want: false},
		{name: "expired with past expiry", status: SubStatusExpired, expiresAt: &past, want: false},
		{name: "expired even with future expiry", status: SubStatusExpired, expiresAt: &future, want: false},
		{name: "refunded with future expiry", status: SubStatusRefunded, expiresAt: &future, want: false},
		{name: "refunded with nil expiry", status: SubStatusRefunded, expiresAt: nil, want: false},
		{name: "revoked with future expiry", status: SubStatusRevoked, expiresAt: &future, want: false},
		{name: "revoked with nil expiry", status: SubStatusRevoked, expiresAt: nil, want: false},
		{name: "unknown status", status: "pending_approval", expiresAt: &future, want: false},
		{name: "empty status", status: "", expiresAt: &future, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sub := Subscription{
				Status:               tc.status,
				ExpiresAt:            tc.expiresAt,
				GracePeriodExpiresAt: tc.gracePeriodExpiresAt,
			}
			if got := sub.IsEntitled(now); got != tc.want {
				t.Errorf("IsEntitled() = %v, want %v (status=%q)", got, tc.want, tc.status)
			}
		})
	}
}
