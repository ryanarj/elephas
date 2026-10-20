package subscription

import (
	"context"
	"errors"
	"testing"
	"time"

	"elephas/internal/domain"
	"elephas/internal/repository"

	"github.com/DATA-DOG/go-sqlmock"
)

func newTestResolver(t *testing.T) (*EntitlementResolver, sqlmock.Sqlmock, func()) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	subRepo := repository.NewSubscriptionRepository(db)
	catalogRepo := repository.NewTierCatalogRepository(db)
	usageRepo := repository.NewUsageCounterRepository(db)
	userRepo := repository.NewUserRepository(db)
	resolver := NewEntitlementResolver(subRepo, catalogRepo, usageRepo, userRepo)
	return resolver, mock, func() { _ = db.Close() }
}

func assertSnapshotMatchesTierMatrix(t *testing.T, snap *domain.EntitlementSnapshot, wantTier string, wantUsage map[string]int) {
	t.Helper()
	if snap.Tier != wantTier {
		t.Fatalf("snap.Tier = %q, want %q", snap.Tier, wantTier)
	}
	if snap.TierName != expectedTierNames[wantTier] {
		t.Errorf("snap.TierName = %q, want %q", snap.TierName, expectedTierNames[wantTier])
	}

	tierLimits := expectedMatrix[wantTier]
	for _, key := range CanonicalFeatureKeys {
		meta := canonicalFeatureMeta[key]
		wantVal := tierLimits[key]

		switch meta.kind {
		case domain.LimitKindFeatureAccess, domain.LimitKindProductCapability:
			got, ok := snap.Features[key]
			if !ok {
				t.Errorf("tier %s: missing feature key %q in snap.Features", wantTier, key)
				continue
			}
			wantBool := wantVal > 0
			if got != wantBool {
				t.Errorf("tier %s: snap.Features[%q] = %v, want %v", wantTier, key, got, wantBool)
			}
		case domain.LimitKindUsageQuota:
			q, ok := snap.Quotas[key]
			if !ok {
				t.Errorf("tier %s: missing quota key %q in snap.Quotas", wantTier, key)
				continue
			}
			if q.Allowed != wantVal {
				t.Errorf("tier %s: snap.Quotas[%q].Allowed = %d, want %d", wantTier, key, q.Allowed, wantVal)
			}
			wantUsed := 0
			if wantUsage != nil {
				wantUsed = wantUsage[key]
			}
			if q.Used != wantUsed {
				t.Errorf("tier %s: snap.Quotas[%q].Used = %d, want %d", wantTier, key, q.Used, wantUsed)
			}
			if q.ResetsAt.IsZero() {
				t.Errorf("tier %s: snap.Quotas[%q].ResetsAt should not be zero", wantTier, key)
			}
		case domain.LimitKindCapacity, domain.LimitKindRetention:
			got, ok := snap.Capacities[key]
			if !ok {
				t.Errorf("tier %s: missing capacity/retention key %q in snap.Capacities", wantTier, key)
				continue
			}
			if got != wantVal {
				t.Errorf("tier %s: snap.Capacities[%q] = %d, want %d", wantTier, key, got, wantVal)
			}
		}
	}
}

// TestEntitlementResolver_TierMatrix verifies all 16 canonical features across Essentials (free), Calm (tier1), and Thrive (tier2).
func TestEntitlementResolver_TierMatrix(t *testing.T) {
	cases := []struct {
		name  string
		tier  string
		subs  []domain.Subscription
		usage map[string]int
	}{
		{
			name:  "Essentials (free) full 16-feature catalog",
			tier:  domain.TierFree,
			subs:  nil,
			usage: map[string]int{"daily_check_ins": 1, "ai_messages": 2},
		},
		{
			name:  "Calm (tier1) full 16-feature catalog",
			tier:  domain.TierCalm,
			subs:  []domain.Subscription{makeSub(domain.TierCalm, domain.SubStatusActive, withUser("usr_tier1"))},
			usage: map[string]int{"daily_check_ins": 1, "ai_messages": 7},
		},
		{
			name:  "Thrive (tier2) full 16-feature catalog",
			tier:  domain.TierThrive,
			subs:  []domain.Subscription{makeSub(domain.TierThrive, domain.SubStatusActive, withUser("usr_tier2"))},
			usage: map[string]int{"daily_check_ins": 5, "ai_messages": 42},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resolver, mock, cleanup := newTestResolver(t)
			defer cleanup()

			userID := "usr_" + tc.tier
			expectResolve(mock, userID, tc.subs, tc.tier, "UTC", tc.usage)

			snap, err := resolver.ResolveEntitlements(context.Background(), userID)
			if err != nil {
				t.Fatalf("ResolveEntitlements failed: %v", err)
			}

			assertSnapshotMatchesTierMatrix(t, snap, tc.tier, tc.usage)

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unfulfilled sqlmock expectations: %v", err)
			}
		})
	}
}

// TestEntitlementResolver_EssentialsUseCases tests Free/Essentials specific scenarios.
func TestEntitlementResolver_EssentialsUseCases(t *testing.T) {
	t.Run("no subscriptions defaults to Essentials with all premium features locked", func(t *testing.T) {
		resolver, mock, cleanup := newTestResolver(t)
		defer cleanup()

		expectResolve(mock, "usr_free_1", nil, domain.TierFree, "UTC", nil)

		snap, err := resolver.ResolveEntitlements(context.Background(), "usr_free_1")
		if err != nil {
			t.Fatalf("ResolveEntitlements failed: %v", err)
		}

		assertSnapshotMatchesTierMatrix(t, snap, domain.TierFree, nil)
		if snap.Status != domain.SubStatusActive {
			t.Errorf("expected status active for free tier, got %q", snap.Status)
		}
		if snap.ExpiresAt != nil {
			t.Errorf("expected nil ExpiresAt for free tier, got %v", snap.ExpiresAt)
		}
		if snap.IsFounding {
			t.Errorf("expected IsFounding=false for free tier")
		}
		// Explicitly verify all 9 feature/capability flags are false on Free
		for feat, enabled := range snap.Features {
			if enabled {
				t.Errorf("expected feature %q to be locked (false) on Free tier", feat)
			}
		}
	})

	t.Run("expired active or expired grace subscriptions fall back to Essentials", func(t *testing.T) {
		resolver, mock, cleanup := newTestResolver(t)
		defer cleanup()

		expiredActive := makeSub(domain.TierThrive, domain.SubStatusActive, withExpiresIn(-2*time.Hour))
		expiredCancelled := makeSub(domain.TierCalm, domain.SubStatusCancelled, withExpiresIn(-1*time.Hour))
		expiredGrace := makeSub(domain.TierCalm, domain.SubStatusInGracePeriod, withExpiresIn(-48*time.Hour), withGraceIn(-1*time.Hour))

		expectResolve(mock, "usr_lapsed", []domain.Subscription{expiredActive, expiredCancelled, expiredGrace}, domain.TierFree, "UTC", nil)

		snap, err := resolver.ResolveEntitlements(context.Background(), "usr_lapsed")
		if err != nil {
			t.Fatalf("ResolveEntitlements failed: %v", err)
		}
		if snap.Tier != domain.TierFree {
			t.Fatalf("expected lapsed user to resolve to %q, got %q", domain.TierFree, snap.Tier)
		}
	})
}

// TestEntitlementResolver_CalmUseCases tests Calm (tier1) lifecycle & product variants.
func TestEntitlementResolver_CalmUseCases(t *testing.T) {
	cases := []struct {
		name       string
		sub        domain.Subscription
		wantStatus string
	}{
		{
			name:       "Calm monthly active subscription",
			sub:        makeSub(domain.TierCalm, domain.SubStatusActive, withProduct(domain.ProductTier1Monthly)),
			wantStatus: domain.SubStatusActive,
		},
		{
			name:       "Calm yearly active subscription",
			sub:        makeSub(domain.TierCalm, domain.SubStatusActive, withProduct(domain.ProductTier1Yearly), withExpiresIn(365*24*time.Hour)),
			wantStatus: domain.SubStatusActive,
		},
		{
			name:       "Calm in_trial subscription grants full Calm entitlements",
			sub:        makeSub(domain.TierCalm, domain.SubStatusInTrial, withExpiresIn(7*24*time.Hour)),
			wantStatus: domain.SubStatusInTrial,
		},
		{
			name:       "Calm cancelled auto-renew but unexpired retains Calm entitlements",
			sub:        makeSub(domain.TierCalm, domain.SubStatusCancelled, withExpiresIn(10*24*time.Hour), withCancelledIn(-1*time.Hour)),
			wantStatus: domain.SubStatusCancelled,
		},
		{
			name:       "Calm in Apple 16-day grace period retains Calm entitlements",
			sub:        makeSub(domain.TierCalm, domain.SubStatusInGracePeriod, withExpiresIn(-24*time.Hour), withGraceIn(15*24*time.Hour)),
			wantStatus: domain.SubStatusInGracePeriod,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resolver, mock, cleanup := newTestResolver(t)
			defer cleanup()

			expectResolve(mock, "usr_calm", []domain.Subscription{tc.sub}, domain.TierCalm, "UTC", nil)

			snap, err := resolver.ResolveEntitlements(context.Background(), "usr_calm")
			if err != nil {
				t.Fatalf("ResolveEntitlements failed: %v", err)
			}

			assertSnapshotMatchesTierMatrix(t, snap, domain.TierCalm, nil)
			if snap.Status != tc.wantStatus {
				t.Errorf("snap.Status = %q, want %q", snap.Status, tc.wantStatus)
			}

			// Verify Calm-specific unlocks vs Thrive-only locks
			for _, unlocked := range []string{"clinical_report_view", "clinical_pdf_export", "departure_trainer", "audio_soundscape", "live_activities"} {
				if !snap.Features[unlocked] {
					t.Errorf("Calm tier should unlock %q", unlocked)
				}
			}
			for _, locked := range []string{"specialist_dossier", "medication_efficacy_report", "cross_pet_report", "csv_export"} {
				if snap.Features[locked] {
					t.Errorf("Calm tier should keep Thrive-only feature %q locked", locked)
				}
			}
			if snap.Capacities["max_pets"] != 1 {
				t.Errorf("Calm max_pets = %d, want 1", snap.Capacities["max_pets"])
			}
			if snap.Capacities["history_days"] != 365 {
				t.Errorf("Calm history_days = %d, want 365", snap.Capacities["history_days"])
			}
		})
	}
}

// TestEntitlementResolver_ThriveUseCases tests Thrive (tier2) lifecycle & product variants.
func TestEntitlementResolver_ThriveUseCases(t *testing.T) {
	cases := []struct {
		name       string
		sub        domain.Subscription
		wantStatus string
	}{
		{
			name:       "Thrive monthly active unlocks all features and unlimited check-ins/triggers/meds",
			sub:        makeSub(domain.TierThrive, domain.SubStatusActive, withProduct(domain.ProductTier2Monthly)),
			wantStatus: domain.SubStatusActive,
		},
		{
			name:       "Thrive yearly active subscription",
			sub:        makeSub(domain.TierThrive, domain.SubStatusActive, withProduct(domain.ProductTier2Yearly), withExpiresIn(365*24*time.Hour)),
			wantStatus: domain.SubStatusActive,
		},
		{
			name:       "Thrive in_trial subscription",
			sub:        makeSub(domain.TierThrive, domain.SubStatusInTrial, withExpiresIn(7*24*time.Hour)),
			wantStatus: domain.SubStatusInTrial,
		},
		{
			name:       "Thrive cancelled but unexpired retains Thrive",
			sub:        makeSub(domain.TierThrive, domain.SubStatusCancelled, withExpiresIn(12*24*time.Hour)),
			wantStatus: domain.SubStatusCancelled,
		},
		{
			name:       "Thrive in_grace_period retains Thrive",
			sub:        makeSub(domain.TierThrive, domain.SubStatusInGracePeriod, withExpiresIn(-1*time.Hour), withGraceIn(10*24*time.Hour)),
			wantStatus: domain.SubStatusInGracePeriod,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resolver, mock, cleanup := newTestResolver(t)
			defer cleanup()

			expectResolve(mock, "usr_thrive", []domain.Subscription{tc.sub}, domain.TierThrive, "UTC", nil)

			snap, err := resolver.ResolveEntitlements(context.Background(), "usr_thrive")
			if err != nil {
				t.Fatalf("ResolveEntitlements failed: %v", err)
			}

			assertSnapshotMatchesTierMatrix(t, snap, domain.TierThrive, nil)
			if snap.Status != tc.wantStatus {
				t.Errorf("snap.Status = %q, want %q", snap.Status, tc.wantStatus)
			}

			for feat, enabled := range snap.Features {
				if !enabled {
					t.Errorf("Thrive tier should unlock every feature, but %q is false", feat)
				}
			}
			if snap.Quotas["daily_check_ins"].Allowed != -1 {
				t.Errorf("Thrive daily_check_ins should be -1 (unlimited), got %d", snap.Quotas["daily_check_ins"].Allowed)
			}
			if snap.Quotas["ai_messages"].Allowed != 100 {
				t.Errorf("Thrive ai_messages should be 100, got %d", snap.Quotas["ai_messages"].Allowed)
			}
			if snap.Capacities["max_pets"] != 10 {
				t.Errorf("Thrive max_pets should be 10, got %d", snap.Capacities["max_pets"])
			}
			if snap.Capacities["max_triggers"] != -1 || snap.Capacities["max_medications"] != -1 {
				t.Errorf("Thrive max_triggers/max_medications should be -1 (unlimited)")
			}
			if snap.Capacities["history_days"] != 0 {
				t.Errorf("Thrive history_days should be 0 (unlimited retention), got %d", snap.Capacities["history_days"])
			}
		})
	}
}

// TestEntitlementResolver_MultiSubscriptionPrecedence verifies Max(active entitlements) across multiple subscriptions.
func TestEntitlementResolver_MultiSubscriptionPrecedence(t *testing.T) {
	t.Run("Calm + Thrive resolves to Thrive regardless of slice order", func(t *testing.T) {
		resolver, mock, cleanup := newTestResolver(t)
		defer cleanup()

		calmSub := makeSub(domain.TierCalm, domain.SubStatusActive, withID("sub_calm"), withExpiresIn(60*24*time.Hour))
		thriveSub := makeSub(domain.TierThrive, domain.SubStatusInTrial, withID("sub_thrive"), withExpiresIn(7*24*time.Hour))

		expectResolve(mock, "usr_multi_1", []domain.Subscription{calmSub, thriveSub}, domain.TierThrive, "UTC", nil)

		snap, err := resolver.ResolveEntitlements(context.Background(), "usr_multi_1")
		if err != nil {
			t.Fatalf("ResolveEntitlements failed: %v", err)
		}
		if snap.Tier != domain.TierThrive {
			t.Errorf("expected TierThrive, got %q", snap.Tier)
		}
		if snap.Status != domain.SubStatusInTrial {
			t.Errorf("expected status from winning Thrive sub (in_trial), got %q", snap.Status)
		}
		if !snap.ExpiresAt.Equal(*thriveSub.ExpiresAt) {
			t.Errorf("expected ExpiresAt from winning Thrive sub %v, got %v", thriveSub.ExpiresAt, snap.ExpiresAt)
		}
	})

	t.Run("grandfather comp on Calm + AppStore Thrive yields Thrive AND IsFounding=true", func(t *testing.T) {
		resolver, mock, cleanup := newTestResolver(t)
		defer cleanup()

		compCalm := makeSub(domain.TierCalm, domain.SubStatusActive, withID("sub_comp"), withCompReason("grandfather"), withNilExpiry())
		appThrive := makeSub(domain.TierThrive, domain.SubStatusActive, withID("sub_app"), withExpiresIn(30*24*time.Hour))

		expectResolve(mock, "usr_founding_upgrade", []domain.Subscription{compCalm, appThrive}, domain.TierThrive, "UTC", nil)

		snap, err := resolver.ResolveEntitlements(context.Background(), "usr_founding_upgrade")
		if err != nil {
			t.Fatalf("ResolveEntitlements failed: %v", err)
		}
		if snap.Tier != domain.TierThrive {
			t.Errorf("expected TierThrive, got %q", snap.Tier)
		}
		if !snap.IsFounding {
			t.Errorf("expected IsFounding=true when user has active grandfather comp subscription")
		}
	})

	t.Run("non-grandfather comp reason does not set IsFounding", func(t *testing.T) {
		resolver, mock, cleanup := newTestResolver(t)
		defer cleanup()

		supportComp := makeSub(domain.TierCalm, domain.SubStatusActive, withCompReason("support_apology"))
		expectResolve(mock, "usr_support_comp", []domain.Subscription{supportComp}, domain.TierCalm, "UTC", nil)

		snap, err := resolver.ResolveEntitlements(context.Background(), "usr_support_comp")
		if err != nil {
			t.Fatalf("ResolveEntitlements failed: %v", err)
		}
		if snap.IsFounding {
			t.Errorf("expected IsFounding=false for non-grandfather comp reason")
		}
	})

	t.Run("two same-tier subscriptions picks the further-out expiration and its status", func(t *testing.T) {
		resolver, mock, cleanup := newTestResolver(t)
		defer cleanup()

		soonerCancelled := makeSub(domain.TierCalm, domain.SubStatusCancelled, withID("sub_1"), withExpiresIn(5*24*time.Hour))
		laterActive := makeSub(domain.TierCalm, domain.SubStatusActive, withID("sub_2"), withExpiresIn(45*24*time.Hour))

		expectResolve(mock, "usr_same_tier", []domain.Subscription{soonerCancelled, laterActive}, domain.TierCalm, "UTC", nil)

		snap, err := resolver.ResolveEntitlements(context.Background(), "usr_same_tier")
		if err != nil {
			t.Fatalf("ResolveEntitlements failed: %v", err)
		}
		if !snap.ExpiresAt.Equal(*laterActive.ExpiresAt) {
			t.Errorf("expected later ExpiresAt %v, got %v", laterActive.ExpiresAt, snap.ExpiresAt)
		}
		if snap.Status != domain.SubStatusActive {
			t.Errorf("expected status from later subscription (active), got %q", snap.Status)
		}
	})

	t.Run("unknown tier string is ignored and falls back to Free", func(t *testing.T) {
		resolver, mock, cleanup := newTestResolver(t)
		defer cleanup()

		unknownSub := makeSub("tier_unknown", domain.SubStatusActive)
		expectResolve(mock, "usr_unknown_tier", []domain.Subscription{unknownSub}, domain.TierFree, "UTC", nil)

		snap, err := resolver.ResolveEntitlements(context.Background(), "usr_unknown_tier")
		if err != nil {
			t.Fatalf("ResolveEntitlements failed: %v", err)
		}
		if snap.Tier != domain.TierFree {
			t.Errorf("expected Free tier when subscription has unknown tier, got %q", snap.Tier)
		}
	})
}

// TestEntitlementResolver_CacheAndTimezones verifies caching, expiry capping, invalidation, and timezone resets.
func TestEntitlementResolver_CacheAndTimezones(t *testing.T) {
	t.Run("cache hit serves snapshot without querying database again, and InvalidateUserCache forces refresh", func(t *testing.T) {
		resolver, mock, cleanup := newTestResolver(t)
		defer cleanup()

		userID := "usr_cached"
		// 1st call: Free
		expectResolve(mock, userID, nil, domain.TierFree, "UTC", nil)

		snap1, err := resolver.ResolveEntitlements(context.Background(), userID)
		if err != nil || snap1.Tier != domain.TierFree {
			t.Fatalf("first resolve failed: %v, tier=%v", err, snap1)
		}

		// 2nd call: served from cache (no new sqlmock expectations)
		snap2, err := resolver.ResolveEntitlements(context.Background(), userID)
		if err != nil || snap2.Tier != domain.TierFree {
			t.Fatalf("cached resolve failed: %v", err)
		}

		// Invalidate cache after user purchases Thrive
		resolver.InvalidateUserCache(userID)
		thriveSub := makeSub(domain.TierThrive, domain.SubStatusActive, withUser(userID))
		expectResolve(mock, userID, []domain.Subscription{thriveSub}, domain.TierThrive, "UTC", nil)

		snap3, err := resolver.ResolveEntitlements(context.Background(), userID)
		if err != nil || snap3.Tier != domain.TierThrive {
			t.Fatalf("post-invalidation resolve expected Thrive, got %v (err=%v)", snap3, err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unfulfilled expectations: %v", err)
		}
	})

	t.Run("cache TTL is capped at subscription ExpiresAt when expiring sooner than TTL", func(t *testing.T) {
		resolver, mock, cleanup := newTestResolver(t)
		defer cleanup()

		userID := "usr_short_expiry"
		shortSub := makeSub(domain.TierCalm, domain.SubStatusActive, withUser(userID), withExpiresIn(20*time.Millisecond))
		expectResolve(mock, userID, []domain.Subscription{shortSub}, domain.TierCalm, "UTC", nil)

		snap1, err := resolver.ResolveEntitlements(context.Background(), userID)
		if err != nil || snap1.Tier != domain.TierCalm {
			t.Fatalf("expected Calm before expiry, got %v (err=%v)", snap1, err)
		}

		// Wait for the short subscription to expire (< 5m TTL)
		time.Sleep(35 * time.Millisecond)

		// Next resolve must bypass expired cache entry and re-query DB -> Free
		expectResolve(mock, userID, nil, domain.TierFree, "UTC", nil)
		snap2, err := resolver.ResolveEntitlements(context.Background(), userID)
		if err != nil || snap2.Tier != domain.TierFree {
			t.Fatalf("expected Free after subscription expiry, got %v (err=%v)", snap2, err)
		}
	})

	t.Run("invalid user timezone falls back to UTC and valid IANA timezone computes local midnight reset", func(t *testing.T) {
		resolver, mock, cleanup := newTestResolver(t)
		defer cleanup()

		expectResolve(mock, "usr_bad_tz", nil, domain.TierFree, "Invalid/Timezone_Name", nil)
		snap, err := resolver.ResolveEntitlements(context.Background(), "usr_bad_tz")
		if err != nil {
			t.Fatalf("expected invalid timezone to fall back to UTC without error, got %v", err)
		}
		if snap.Quotas["daily_check_ins"].ResetsAt.IsZero() {
			t.Errorf("expected valid UTC ResetsAt")
		}

		expectResolve(mock, "usr_tokyo", nil, domain.TierFree, "Asia/Tokyo", nil)
		snapTokyo, err := resolver.ResolveEntitlements(context.Background(), "usr_tokyo")
		if err != nil {
			t.Fatalf("Asia/Tokyo resolve failed: %v", err)
		}
		tokyoLoc, _ := time.LoadLocation("Asia/Tokyo")
		resetInTokyo := snapTokyo.Quotas["daily_check_ins"].ResetsAt.In(tokyoLoc)
		if resetInTokyo.Hour() != 0 || resetInTokyo.Minute() != 0 {
			t.Errorf("expected ResetsAt to be 00:00 in Asia/Tokyo, got %v", resetInTokyo)
		}
	})
}

// TestEntitlementResolver_ErrorsAndCompleteness verifies fail-closed error paths.
func TestEntitlementResolver_ErrorsAndCompleteness(t *testing.T) {
	t.Run("subscription repository query failure returns error", func(t *testing.T) {
		resolver, mock, cleanup := newTestResolver(t)
		defer cleanup()

		mock.ExpectQuery("SELECT id::text, user_id, source, tier").
			WithArgs("usr_err").
			WillReturnError(errors.New("db connection lost"))

		if _, err := resolver.ResolveEntitlements(context.Background(), "usr_err"); err == nil {
			t.Fatalf("expected error when subscription repository fails")
		}
	})

	t.Run("tier catalog query failure returns error", func(t *testing.T) {
		resolver, mock, cleanup := newTestResolver(t)
		defer cleanup()

		mock.ExpectQuery("SELECT id::text, user_id, source, tier").
			WithArgs("usr_cat_err").
			WillReturnRows(subRows())
		mock.ExpectQuery("SELECT tier_id, feature_key").
			WithArgs(domain.TierFree).
			WillReturnError(errors.New("catalog unavailable"))

		if _, err := resolver.ResolveEntitlements(context.Background(), "usr_cat_err"); err == nil {
			t.Fatalf("expected error when catalog repository fails")
		}
	})

	t.Run("ValidateCompleteness fails when catalogRepo is nil or missing keys, and succeeds with full 48-row matrix", func(t *testing.T) {
		nilResolver := NewEntitlementResolver(nil, nil, nil, nil)
		if err := nilResolver.ValidateCompleteness(context.Background()); err == nil {
			t.Fatalf("expected error when catalogRepo is nil")
		}

		resolver, mock, cleanup := newTestResolver(t)
		defer cleanup()

		now := time.Now()
		allRows := sqlmock.NewRows([]string{
			"tier_id", "feature_key", "limit_kind", "limit_value", "window_type", "description", "created_at", "updated_at",
		})
		for _, tier := range []string{domain.TierFree, domain.TierCalm, domain.TierThrive} {
			for _, key := range CanonicalFeatureKeys {
				meta := canonicalFeatureMeta[key]
				allRows.AddRow(tier, key, meta.kind, expectedMatrix[tier][key], meta.window, "", now, now)
			}
		}
		mock.ExpectQuery("SELECT tier_id, feature_key").WillReturnRows(allRows)

		if err := resolver.ValidateCompleteness(context.Background()); err != nil {
			t.Fatalf("expected ValidateCompleteness to succeed with all 48 rows, got %v", err)
		}
	})
}
