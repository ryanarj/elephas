package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type UsageCounterRepository struct {
	db *sql.DB
}

func NewUsageCounterRepository(db *sql.DB) *UsageCounterRepository {
	return &UsageCounterRepository{db: db}
}

// GetUsage returns the current count for a user within a time window.
func (r *UsageCounterRepository) GetUsage(ctx context.Context, userID, featureKey, resourceID string, windowStart time.Time) (int, error) {
	if r.db == nil {
		return 0, fmt.Errorf("database handle is nil")
	}

	query := `
		SELECT count
		FROM usage_counters
		WHERE user_id = $1
		  AND feature_key = $2
		  AND resource_id = $3
		  AND window_start = $4
	`

	var count int
	err := r.db.QueryRowContext(ctx, query, userID, featureKey, resourceID, windowStart).Scan(&count)
	if err != nil {
		if err == sql.ErrNoRows {
			return 0, nil
		}
		return 0, err
	}
	return count, nil
}

// ConsumeUsage atomically increments the usage counter for a feature.
// If limit >= 0 and count would exceed limit, the increment is rejected and allowed=false is returned.
// If limit == -1, usage is unlimited and always allowed.
func (r *UsageCounterRepository) ConsumeUsage(
	ctx context.Context,
	userID, featureKey, resourceID string,
	windowStart, windowEnd time.Time,
	amount int,
	limit int,
) (int, bool, error) {
	if r.db == nil {
		return 0, false, fmt.Errorf("database handle is nil")
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, false, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	// 1. Upsert and lock the usage counter row
	query := `
		INSERT INTO usage_counters (
			user_id, feature_key, resource_id, window_start, window_end, count, reserved
		)
		VALUES ($1, $2, $3, $4, $5, $6, 0)
		ON CONFLICT (user_id, feature_key, resource_id, window_start)
		DO UPDATE SET
			count = usage_counters.count + EXCLUDED.count,
			updated_at = NOW()
		RETURNING count
	`

	var newCount int
	err = tx.QueryRowContext(ctx, query,
		userID, featureKey, resourceID, windowStart, windowEnd, amount,
	).Scan(&newCount)
	if err != nil {
		return 0, false, fmt.Errorf("failed to upsert usage counter: %w", err)
	}

	// 2. Check if quota exceeded
	if limit >= 0 && newCount > limit {
		// Over allowance: rollback transaction so count is not mutated
		_ = tx.Rollback()
		return newCount - amount, false, nil
	}

	if err := tx.Commit(); err != nil {
		return 0, false, fmt.Errorf("failed to commit quota consumption: %w", err)
	}

	return newCount, true, nil
}

// ReserveUsage reserves 1 slot for an asynchronous or streaming operation.
func (r *UsageCounterRepository) ReserveUsage(
	ctx context.Context,
	userID, featureKey, resourceID string,
	windowStart, windowEnd time.Time,
	limit int,
) (bool, error) {
	if r.db == nil {
		return false, fmt.Errorf("database handle is nil")
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()

	query := `
		INSERT INTO usage_counters (
			user_id, feature_key, resource_id, window_start, window_end, count, reserved
		)
		VALUES ($1, $2, $3, $4, $5, 1, 1)
		ON CONFLICT (user_id, feature_key, resource_id, window_start)
		DO UPDATE SET
			count = usage_counters.count + 1,
			reserved = usage_counters.reserved + 1,
			updated_at = NOW()
		RETURNING count
	`

	var newCount int
	err = tx.QueryRowContext(ctx, query,
		userID, featureKey, resourceID, windowStart, windowEnd,
	).Scan(&newCount)
	if err != nil {
		return false, err
	}

	if limit >= 0 && newCount > limit {
		_ = tx.Rollback()
		return false, nil
	}

	return true, tx.Commit()
}

// FinalizeUsage commits or rolls back a reservation based on operation success.
func (r *UsageCounterRepository) FinalizeUsage(
	ctx context.Context,
	userID, featureKey, resourceID string,
	windowStart time.Time,
	success bool,
) error {
	if r.db == nil {
		return fmt.Errorf("database handle is nil")
	}

	var query string
	if success {
		// Decrement reserved counter, keep count incremented
		query = `
			UPDATE usage_counters
			SET reserved = GREATEST(0, reserved - 1),
			    updated_at = NOW()
			WHERE user_id = $1 AND feature_key = $2 AND resource_id = $3 AND window_start = $4
		`
	} else {
		// Operation failed: refund count and decrement reserved
		query = `
			UPDATE usage_counters
			SET count = GREATEST(0, count - 1),
			    reserved = GREATEST(0, reserved - 1),
			    updated_at = NOW()
			WHERE user_id = $1 AND feature_key = $2 AND resource_id = $3 AND window_start = $4
		`
	}

	_, err := r.db.ExecContext(ctx, query, userID, featureKey, resourceID, windowStart)
	return err
}

// GetUserActiveUsageSummary returns current usage across features for a given time window.
func (r *UsageCounterRepository) GetUserActiveUsageSummary(ctx context.Context, userID string, windowStart time.Time) (map[string]int, error) {
	if r.db == nil {
		return nil, fmt.Errorf("database handle is nil")
	}

	query := `
		SELECT feature_key, SUM(count)
		FROM usage_counters
		WHERE user_id = $1 AND window_start >= $2
		GROUP BY feature_key
	`

	rows, err := r.db.QueryContext(ctx, query, userID, windowStart)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	summary := make(map[string]int)
	for rows.Next() {
		var feat string
		var total int
		if err := rows.Scan(&feat, &total); err != nil {
			return nil, err
		}
		summary[feat] = total
	}

	return summary, rows.Err()
}
