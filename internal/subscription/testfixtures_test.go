package subscription

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"testing"
	"time"

	"elephas/internal/domain"

	"github.com/DATA-DOG/go-sqlmock"
)

// featureMeta describes the canonical limit_kind and window_type for each feature key.
type featureMeta struct {
	kind   string
	window string
}

var canonicalFeatureMeta = map[string]featureMeta{
	"clinical_report_view":       {kind: domain.LimitKindFeatureAccess, window: "none"},
	"clinical_pdf_export":        {kind: domain.LimitKindFeatureAccess, window: "none"},
	"specialist_dossier":         {kind: domain.LimitKindFeatureAccess, window: "none"},
	"medication_efficacy_report": {kind: domain.LimitKindFeatureAccess, window: "none"},
	"cross_pet_report":           {kind: domain.LimitKindFeatureAccess, window: "none"},
	"csv_export":                 {kind: domain.LimitKindFeatureAccess, window: "none"},
	"departure_trainer":          {kind: domain.LimitKindFeatureAccess, window: "none"},
	"audio_soundscape":           {kind: domain.LimitKindFeatureAccess, window: "none"},
	"live_activities":            {kind: domain.LimitKindProductCapability, window: "none"},
	"daily_check_ins":            {kind: domain.LimitKindUsageQuota, window: "daily"},
	"ai_messages":                {kind: domain.LimitKindUsageQuota, window: "daily"},
	"max_pets":                   {kind: domain.LimitKindCapacity, window: "none"},
	"max_triggers":               {kind: domain.LimitKindCapacity, window: "none"},
	"max_medications":            {kind: domain.LimitKindCapacity, window: "none"},
	"max_caregivers":             {kind: domain.LimitKindCapacity, window: "none"},
	"history_days":               {kind: domain.LimitKindRetention, window: "none"},
}

// expectedMatrix mirrors migrations/000006_seed_tier_catalog.up.sql across all 3 tiers and 16 features.
var expectedMatrix = map[string]map[string]int{
	domain.TierFree: {
		"clinical_report_view":       0,
		"clinical_pdf_export":        0,
		"specialist_dossier":         0,
		"medication_efficacy_report": 0,
		"cross_pet_report":           0,
		"csv_export":                 0,
		"departure_trainer":          0,
		"audio_soundscape":           0,
		"live_activities":            0,
		"daily_check_ins":            1,
		"ai_messages":                3,
		"max_pets":                   1,
		"max_triggers":               5,
		"max_medications":            2,
		"max_caregivers":             1,
		"history_days":               30,
	},
	domain.TierCalm: {
		"clinical_report_view":       1,
		"clinical_pdf_export":        1,
		"specialist_dossier":         0,
		"medication_efficacy_report": 0,
		"cross_pet_report":           0,
		"csv_export":                 0,
		"departure_trainer":          1,
		"audio_soundscape":           1,
		"live_activities":            1,
		"daily_check_ins":            2,
		"ai_messages":                20,
		"max_pets":                   1,
		"max_triggers":               25,
		"max_medications":            10,
		"max_caregivers":             3,
		"history_days":               365,
	},
	domain.TierThrive: {
		"clinical_report_view":       1,
		"clinical_pdf_export":        1,
		"specialist_dossier":         1,
		"medication_efficacy_report": 1,
		"cross_pet_report":           1,
		"csv_export":                 1,
		"departure_trainer":          1,
		"audio_soundscape":           1,
		"live_activities":            1,
		"daily_check_ins":            -1,
		"ai_messages":                100,
		"max_pets":                   10,
		"max_triggers":               -1,
		"max_medications":            -1,
		"max_caregivers":             10,
		"history_days":               0,
	},
}

var expectedTierNames = map[string]string{
	domain.TierFree:   "Essentials",
	domain.TierCalm:   "Calm",
	domain.TierThrive: "Thrive",
}

// catalogRows builds all 16 canonical tier_limits rows for the given tier.
func catalogRows(tier string) *sqlmock.Rows {
	now := time.Now()
	rows := sqlmock.NewRows([]string{
		"tier_id", "feature_key", "limit_kind", "limit_value", "window_type", "description", "created_at", "updated_at",
	})
	tierMap, ok := expectedMatrix[tier]
	if !ok {
		return rows
	}
	for _, key := range CanonicalFeatureKeys {
		meta := canonicalFeatureMeta[key]
		val := tierMap[key]
		rows.AddRow(tier, key, meta.kind, val, meta.window, "desc_"+key, now, now)
	}
	return rows
}

var subColumns = []string{
	"id", "user_id", "source", "tier", "product_id", "original_transaction_id",
	"status", "starts_at", "expires_at", "grace_period_expires_at", "cancelled_at",
	"comp_reason", "campaign_id", "environment", "created_at", "updated_at",
}

// subRows converts a slice of domain.Subscription into sqlmock.Rows.
func subRows(subs ...domain.Subscription) *sqlmock.Rows {
	rows := sqlmock.NewRows(subColumns)
	for _, s := range subs {
		rows.AddRow(
			s.ID, s.UserID, s.Source, s.Tier, s.ProductID, s.OriginalTransactionID,
			s.Status, s.StartsAt, s.ExpiresAt, s.GracePeriodExpiresAt, s.CancelledAt,
			s.CompReason, s.CampaignID, s.Environment, s.CreatedAt, s.UpdatedAt,
		)
	}
	return rows
}

// expectResolve configures sqlmock for the 4 standard queries performed by ResolveEntitlements.
func expectResolve(
	mock sqlmock.Sqlmock,
	userID string,
	subs []domain.Subscription,
	expectedTier string,
	tz string,
	usage map[string]int,
) {
	mock.ExpectQuery("SELECT id::text, user_id, source, tier").
		WithArgs(userID).
		WillReturnRows(subRows(subs...))

	mock.ExpectQuery("SELECT tier_id, feature_key").
		WithArgs(expectedTier).
		WillReturnRows(catalogRows(expectedTier))

	if tz == "" {
		tz = "UTC"
	}
	mock.ExpectQuery("SELECT timezone FROM users").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"timezone"}).AddRow(tz))

	usageRows := sqlmock.NewRows([]string{"feature_key", "total"})
	for k, v := range usage {
		usageRows.AddRow(k, v)
	}
	mock.ExpectQuery("SELECT feature_key, SUM").
		WillReturnRows(usageRows)
}

type subOpt func(*domain.Subscription)

func makeSub(tier, status string, opts ...subOpt) domain.Subscription {
	now := time.Now()
	future := now.Add(30 * 24 * time.Hour)
	prod := domain.ProductTier1Monthly
	if tier == domain.TierThrive {
		prod = domain.ProductTier2Monthly
	}
	origTx := "orig_tx_" + tier
	s := domain.Subscription{
		ID:                    "sub_" + tier + "_" + status,
		UserID:                "usr_test",
		Source:                domain.SubSourceAppStore,
		Tier:                  tier,
		ProductID:             &prod,
		OriginalTransactionID: &origTx,
		Status:                status,
		StartsAt:              now.Add(-24 * time.Hour),
		ExpiresAt:             &future,
		Environment:           "Production",
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	for _, opt := range opts {
		opt(&s)
	}
	return s
}

func withID(id string) subOpt {
	return func(s *domain.Subscription) { s.ID = id }
}

func withUser(userID string) subOpt {
	return func(s *domain.Subscription) { s.UserID = userID }
}

func withSource(src string) subOpt {
	return func(s *domain.Subscription) { s.Source = src }
}

func withProduct(productID string) subOpt {
	return func(s *domain.Subscription) { s.ProductID = &productID }
}

func withOrigTx(origTx string) subOpt {
	return func(s *domain.Subscription) { s.OriginalTransactionID = &origTx }
}

func withExpiresIn(d time.Duration) subOpt {
	return func(s *domain.Subscription) {
		t := time.Now().Add(d)
		s.ExpiresAt = &t
	}
}

func withNilExpiry() subOpt {
	return func(s *domain.Subscription) { s.ExpiresAt = nil }
}

func withGraceIn(d time.Duration) subOpt {
	return func(s *domain.Subscription) {
		t := time.Now().Add(d)
		s.GracePeriodExpiresAt = &t
	}
}

func withCancelledIn(d time.Duration) subOpt {
	return func(s *domain.Subscription) {
		t := time.Now().Add(d)
		s.CancelledAt = &t
	}
}

func withCompReason(reason string) subOpt {
	return func(s *domain.Subscription) {
		s.Source = domain.SubSourceComp
		s.CompReason = &reason
	}
}

func makeJWS(t *testing.T, payload any) string {
	t.Helper()
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"ES256","typ":"JWT"}`))
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("failed to marshal JWS payload: %v", err)
	}
	payloadEncoded := base64.RawURLEncoding.EncodeToString(payloadBytes)
	signature := base64.RawURLEncoding.EncodeToString([]byte("test_signature"))
	return fmt.Sprintf("%s.%s.%s", header, payloadEncoded, signature)
}

// TestExpectedMatrix_MatchesSeedCatalogSQL ensures the Go test fixture matrix stays 100% in sync with
// migrations/000006_seed_tier_catalog.up.sql and CanonicalFeatureKeys.
func TestExpectedMatrix_MatchesSeedCatalogSQL(t *testing.T) {
	// 1. Verify CanonicalFeatureKeys has 16 keys and every tier in expectedMatrix defines all of them.
	if len(CanonicalFeatureKeys) != 16 {
		t.Fatalf("expected 16 CanonicalFeatureKeys, got %d", len(CanonicalFeatureKeys))
	}
	for _, tier := range []string{domain.TierFree, domain.TierCalm, domain.TierThrive} {
		tierMap, ok := expectedMatrix[tier]
		if !ok {
			t.Fatalf("expectedMatrix missing tier %q", tier)
		}
		if len(tierMap) != len(CanonicalFeatureKeys) {
			t.Errorf("tier %q has %d keys in expectedMatrix, want %d", tier, len(tierMap), len(CanonicalFeatureKeys))
		}
		for _, key := range CanonicalFeatureKeys {
			if _, exists := tierMap[key]; !exists {
				t.Errorf("tier %q missing key %q in expectedMatrix", tier, key)
			}
			if _, exists := canonicalFeatureMeta[key]; !exists {
				t.Errorf("canonicalFeatureMeta missing key %q", key)
			}
		}
	}

	// 2. Parse migrations/000006_seed_tier_catalog.up.sql and verify every seeded tier & limit row matches.
	sqlBytes, err := os.ReadFile("../../migrations/000006_seed_tier_catalog.up.sql")
	if err != nil {
		t.Fatalf("failed to read seed SQL migration: %v", err)
	}
	sqlText := string(sqlBytes)

	// Verify tiers table seed rows: ('free', 'Essentials', 0, ...), ('tier1', 'Calm', 10, ...), ('tier2', 'Thrive', 20, ...)
	tierRowRe := regexp.MustCompile(`\(\s*'(free|tier1|tier2)'\s*,\s*'([^']+)'\s*,\s*(-?\d+)\s*,\s*'[^']*'\s*\)`)
	tierMatches := tierRowRe.FindAllStringSubmatch(sqlText, -1)
	if len(tierMatches) != 3 {
		t.Fatalf("expected 3 tier seed rows in 000006_seed_tier_catalog.up.sql, found %d", len(tierMatches))
	}
	for _, m := range tierMatches {
		tierID, name, rankStr := m[1], m[2], m[3]
		rank, _ := strconv.Atoi(rankStr)
		if gotRank := domain.TierRank(tierID); gotRank != rank {
			t.Errorf("seed SQL rank for %q is %d, but domain.TierRank(%q) = %d", tierID, rank, tierID, gotRank)
		}
		if wantName := expectedTierNames[tierID]; wantName != name {
			t.Errorf("seed SQL tier name for %q is %q, want %q", tierID, name, wantName)
		}
	}

	// Verify tier_limits seed rows: ('tier', 'feature_key', 'limit_kind', limit_value, 'window_type', 'description')
	limitRowRe := regexp.MustCompile(`\(\s*'(free|tier1|tier2)'\s*,\s*'([^']+)'\s*,\s*'([^']+)'\s*,\s*(-?\d+)\s*,\s*'([^']+)'\s*,\s*'[^']*'\s*\)`)
	limitMatches := limitRowRe.FindAllStringSubmatch(sqlText, -1)
	if len(limitMatches) != 48 {
		t.Fatalf("expected 48 tier_limits seed rows (3 tiers x 16 features), found %d", len(limitMatches))
	}

	seen := make(map[string]bool)
	for _, m := range limitMatches {
		tierID, featKey, kind, valStr, window := m[1], m[2], m[3], m[4], m[5]
		val, err := strconv.Atoi(valStr)
		if err != nil {
			t.Fatalf("invalid integer %q for (%s, %s): %v", valStr, tierID, featKey, err)
		}
		seen[tierID+":"+featKey] = true

		wantVal, ok := expectedMatrix[tierID][featKey]
		if !ok {
			t.Errorf("seed SQL has unexpected (tier=%q, feature=%q)", tierID, featKey)
			continue
		}
		if val != wantVal {
			t.Errorf("seed SQL limit_value mismatch for (%s, %s): SQL=%d, expectedMatrix=%d", tierID, featKey, val, wantVal)
		}
		meta := canonicalFeatureMeta[featKey]
		if kind != meta.kind {
			t.Errorf("seed SQL limit_kind mismatch for (%s, %s): SQL=%q, meta=%q", tierID, featKey, kind, meta.kind)
		}
		if window != meta.window {
			t.Errorf("seed SQL window_type mismatch for (%s, %s): SQL=%q, meta=%q", tierID, featKey, window, meta.window)
		}
	}

	for _, tier := range []string{domain.TierFree, domain.TierCalm, domain.TierThrive} {
		for _, key := range CanonicalFeatureKeys {
			if !seen[tier+":"+key] {
				t.Errorf("seed SQL is missing (tier=%q, feature=%q)", tier, key)
			}
		}
	}
}
