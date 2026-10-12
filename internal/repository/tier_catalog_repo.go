package repository

import (
	"context"
	"database/sql"
	"fmt"

	"elephas/internal/domain"
)

type TierCatalogRepository struct {
	db *sql.DB
}

func NewTierCatalogRepository(db *sql.DB) *TierCatalogRepository {
	return &TierCatalogRepository{db: db}
}

// GetAllTiers returns all defined tiers ordered by rank ascending.
func (r *TierCatalogRepository) GetAllTiers(ctx context.Context) ([]domain.Tier, error) {
	if r.db == nil {
		return nil, fmt.Errorf("database handle is nil")
	}

	query := `
		SELECT tier_id, name, rank, description, created_at
		FROM tiers
		ORDER BY rank ASC
	`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tiers []domain.Tier
	for rows.Next() {
		var t domain.Tier
		if err := rows.Scan(&t.TierID, &t.Name, &t.Rank, &t.Description, &t.CreatedAt); err != nil {
			return nil, err
		}
		tiers = append(tiers, t)
	}

	return tiers, rows.Err()
}

// GetAllTierLimits returns a map of tier_id -> slice of TierLimits.
func (r *TierCatalogRepository) GetAllTierLimits(ctx context.Context) (map[string][]domain.TierLimit, error) {
	if r.db == nil {
		return nil, fmt.Errorf("database handle is nil")
	}

	query := `
		SELECT tier_id, feature_key, limit_kind, limit_value, window_type, description, created_at, updated_at
		FROM tier_limits
		ORDER BY tier_id, feature_key
	`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	limitsByTier := make(map[string][]domain.TierLimit)
	for rows.Next() {
		var l domain.TierLimit
		if err := rows.Scan(
			&l.TierID,
			&l.FeatureKey,
			&l.LimitKind,
			&l.LimitValue,
			&l.WindowType,
			&l.Description,
			&l.CreatedAt,
			&l.UpdatedAt,
		); err != nil {
			return nil, err
		}
		limitsByTier[l.TierID] = append(limitsByTier[l.TierID], l)
	}

	return limitsByTier, rows.Err()
}

// GetTierLimitsByTier returns the limit definitions for a specific tier.
func (r *TierCatalogRepository) GetTierLimitsByTier(ctx context.Context, tierID string) ([]domain.TierLimit, error) {
	if r.db == nil {
		return nil, fmt.Errorf("database handle is nil")
	}

	query := `
		SELECT tier_id, feature_key, limit_kind, limit_value, window_type, description, created_at, updated_at
		FROM tier_limits
		WHERE tier_id = $1
		ORDER BY feature_key
	`

	rows, err := r.db.QueryContext(ctx, query, tierID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var limits []domain.TierLimit
	for rows.Next() {
		var l domain.TierLimit
		if err := rows.Scan(
			&l.TierID,
			&l.FeatureKey,
			&l.LimitKind,
			&l.LimitValue,
			&l.WindowType,
			&l.Description,
			&l.CreatedAt,
			&l.UpdatedAt,
		); err != nil {
			return nil, err
		}
		limits = append(limits, l)
	}

	return limits, rows.Err()
}

// ValidateCompleteness performs a startup fail-closed audit: verifies all required feature keys exist for all tiers.
func (r *TierCatalogRepository) ValidateCompleteness(ctx context.Context, requiredFeatures []string) error {
	limitsByTier, err := r.GetAllTierLimits(ctx)
	if err != nil {
		return fmt.Errorf("failed to query tier limits for completeness validation: %w", err)
	}

	tiers := []string{domain.TierFree, domain.TierCalm, domain.TierThrive}
	for _, tier := range tiers {
		limits, exists := limitsByTier[tier]
		if !exists {
			return fmt.Errorf("tier %q has no limits configured in database", tier)
		}

		keyMap := make(map[string]bool)
		for _, l := range limits {
			keyMap[l.FeatureKey] = true
		}

		for _, req := range requiredFeatures {
			if !keyMap[req] {
				return fmt.Errorf("tier %q is missing required feature limit %q", tier, req)
			}
		}
	}

	return nil
}
