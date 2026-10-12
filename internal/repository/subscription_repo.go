package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"elephas/internal/domain"
)

type SubscriptionRepository struct {
	db *sql.DB
}

func NewSubscriptionRepository(db *sql.DB) *SubscriptionRepository {
	return &SubscriptionRepository{db: db}
}

// UpsertSubscription creates or updates a subscription record.
func (r *SubscriptionRepository) UpsertSubscription(ctx context.Context, sub *domain.Subscription) error {
	if r.db == nil {
		return fmt.Errorf("database handle is nil")
	}
	if sub == nil || sub.UserID == "" {
		return errors.New("cannot upsert subscription with empty user_id")
	}

	query := `
		INSERT INTO subscriptions (
			id, user_id, source, tier, product_id, original_transaction_id, status,
			starts_at, expires_at, grace_period_expires_at, cancelled_at,
			comp_reason, campaign_id, environment, created_at, updated_at
		)
		VALUES (
			COALESCE(NULLIF($1, '')::uuid, gen_random_uuid()),
			$2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, NOW(), NOW()
		)
		ON CONFLICT (id) DO UPDATE SET
			source = EXCLUDED.source,
			tier = EXCLUDED.tier,
			product_id = EXCLUDED.product_id,
			original_transaction_id = EXCLUDED.original_transaction_id,
			status = EXCLUDED.status,
			starts_at = EXCLUDED.starts_at,
			expires_at = EXCLUDED.expires_at,
			grace_period_expires_at = EXCLUDED.grace_period_expires_at,
			cancelled_at = EXCLUDED.cancelled_at,
			comp_reason = EXCLUDED.comp_reason,
			campaign_id = EXCLUDED.campaign_id,
			environment = EXCLUDED.environment,
			updated_at = NOW()
		RETURNING id::text, created_at, updated_at
	`

	return r.db.QueryRowContext(ctx, query,
		sub.ID,
		sub.UserID,
		sub.Source,
		sub.Tier,
		sub.ProductID,
		sub.OriginalTransactionID,
		sub.Status,
		sub.StartsAt,
		sub.ExpiresAt,
		sub.GracePeriodExpiresAt,
		sub.CancelledAt,
		sub.CompReason,
		sub.CampaignID,
		sub.Environment,
	).Scan(&sub.ID, &sub.CreatedAt, &sub.UpdatedAt)
}

// GetActiveSubscriptionsByUserID returns all valid active, trial, grace period, or unexpired cancelled subscriptions for a user.
func (r *SubscriptionRepository) GetActiveSubscriptionsByUserID(ctx context.Context, userID string) ([]domain.Subscription, error) {
	if r.db == nil {
		return nil, fmt.Errorf("database handle is nil")
	}

	query := `
		SELECT 
			id::text, user_id, source, tier, product_id, original_transaction_id,
			status, starts_at, expires_at, grace_period_expires_at, cancelled_at,
			comp_reason, campaign_id, environment, created_at, updated_at
		FROM subscriptions
		WHERE user_id = $1
		  AND status IN ('active', 'in_trial', 'cancelled', 'in_grace_period')
		ORDER BY created_at DESC
	`

	rows, err := r.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var subs []domain.Subscription
	now := time.Now()

	for rows.Next() {
		var s domain.Subscription
		var prodID, origTx, compReason, campaignID sql.NullString
		var expiresAt, graceExpiresAt, cancelledAt sql.NullTime

		err := rows.Scan(
			&s.ID,
			&s.UserID,
			&s.Source,
			&s.Tier,
			&prodID,
			&origTx,
			&s.Status,
			&s.StartsAt,
			&expiresAt,
			&graceExpiresAt,
			&cancelledAt,
			&compReason,
			&campaignID,
			&s.Environment,
			&s.CreatedAt,
			&s.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}

		if prodID.Valid {
			s.ProductID = &prodID.String
		}
		if origTx.Valid {
			s.OriginalTransactionID = &origTx.String
		}
		if compReason.Valid {
			s.CompReason = &compReason.String
		}
		if campaignID.Valid {
			s.CampaignID = &campaignID.String
		}
		if expiresAt.Valid {
			s.ExpiresAt = &expiresAt.Time
		}
		if graceExpiresAt.Valid {
			s.GracePeriodExpiresAt = &graceExpiresAt.Time
		}
		if cancelledAt.Valid {
			s.CancelledAt = &cancelledAt.Time
		}

		if s.IsEntitled(now) {
			subs = append(subs, s)
		}
	}

	return subs, rows.Err()
}

// GetSubscriptionHistoryByUserID returns all historical and current subscriptions for a user.
func (r *SubscriptionRepository) GetSubscriptionHistoryByUserID(ctx context.Context, userID string) ([]domain.Subscription, error) {
	if r.db == nil {
		return nil, fmt.Errorf("database handle is nil")
	}

	query := `
		SELECT 
			id::text, user_id, source, tier, product_id, original_transaction_id,
			status, starts_at, expires_at, grace_period_expires_at, cancelled_at,
			comp_reason, campaign_id, environment, created_at, updated_at
		FROM subscriptions
		WHERE user_id = $1
		ORDER BY starts_at DESC
	`

	rows, err := r.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var subs []domain.Subscription
	for rows.Next() {
		var s domain.Subscription
		var prodID, origTx, compReason, campaignID sql.NullString
		var expiresAt, graceExpiresAt, cancelledAt sql.NullTime

		err := rows.Scan(
			&s.ID,
			&s.UserID,
			&s.Source,
			&s.Tier,
			&prodID,
			&origTx,
			&s.Status,
			&s.StartsAt,
			&expiresAt,
			&graceExpiresAt,
			&cancelledAt,
			&compReason,
			&campaignID,
			&s.Environment,
			&s.CreatedAt,
			&s.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}

		if prodID.Valid {
			s.ProductID = &prodID.String
		}
		if origTx.Valid {
			s.OriginalTransactionID = &origTx.String
		}
		if compReason.Valid {
			s.CompReason = &compReason.String
		}
		if campaignID.Valid {
			s.CampaignID = &campaignID.String
		}
		if expiresAt.Valid {
			s.ExpiresAt = &expiresAt.Time
		}
		if graceExpiresAt.Valid {
			s.GracePeriodExpiresAt = &graceExpiresAt.Time
		}
		if cancelledAt.Valid {
			s.CancelledAt = &cancelledAt.Time
		}

		subs = append(subs, s)
	}

	return subs, rows.Err()
}

// GetSubscriptionByOriginalTransactionID fetches a subscription by its App Store original transaction lineage ID.
func (r *SubscriptionRepository) GetSubscriptionByOriginalTransactionID(ctx context.Context, origTxID string) (*domain.Subscription, error) {
	if r.db == nil {
		return nil, fmt.Errorf("database handle is nil")
	}

	query := `
		SELECT 
			id::text, user_id, source, tier, product_id, original_transaction_id,
			status, starts_at, expires_at, grace_period_expires_at, cancelled_at,
			comp_reason, campaign_id, environment, created_at, updated_at
		FROM subscriptions
		WHERE original_transaction_id = $1
		ORDER BY updated_at DESC
		LIMIT 1
	`

	var s domain.Subscription
	var prodID, origTx, compReason, campaignID sql.NullString
	var expiresAt, graceExpiresAt, cancelledAt sql.NullTime

	err := r.db.QueryRowContext(ctx, query, origTxID).Scan(
		&s.ID,
		&s.UserID,
		&s.Source,
		&s.Tier,
		&prodID,
		&origTx,
		&s.Status,
		&s.StartsAt,
		&expiresAt,
		&graceExpiresAt,
		&cancelledAt,
		&compReason,
		&campaignID,
		&s.Environment,
		&s.CreatedAt,
		&s.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}

	if prodID.Valid {
		s.ProductID = &prodID.String
	}
	if origTx.Valid {
		s.OriginalTransactionID = &origTx.String
	}
	if compReason.Valid {
		s.CompReason = &compReason.String
	}
	if campaignID.Valid {
		s.CampaignID = &campaignID.String
	}
	if expiresAt.Valid {
		s.ExpiresAt = &expiresAt.Time
	}
	if graceExpiresAt.Valid {
		s.GracePeriodExpiresAt = &graceExpiresAt.Time
	}
	if cancelledAt.Valid {
		s.CancelledAt = &cancelledAt.Time
	}

	return &s, nil
}

// RecordTransaction writes a verified StoreKit 2 transaction to the immutable ledger.
func (r *SubscriptionRepository) RecordTransaction(ctx context.Context, tx *domain.AppStoreTransaction) error {
	if r.db == nil {
		return fmt.Errorf("database handle is nil")
	}
	if tx == nil || tx.TransactionID == "" {
		return errors.New("cannot record transaction with empty transaction_id")
	}

	query := `
		INSERT INTO appstore_transactions (
			transaction_id, original_transaction_id, user_id, product_id,
			purchase_date, expires_date, app_account_token, environment, raw_jws, verified_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, '')::uuid, $8, $9, NOW())
		ON CONFLICT (transaction_id) DO UPDATE SET
			expires_date = EXCLUDED.expires_date,
			verified_at = NOW()
	`

	var appTokenStr string
	if tx.AppAccountToken != nil {
		appTokenStr = *tx.AppAccountToken
	}

	_, err := r.db.ExecContext(ctx, query,
		tx.TransactionID,
		tx.OriginalTransactionID,
		tx.UserID,
		tx.ProductID,
		tx.PurchaseDate,
		tx.ExpiresDate,
		appTokenStr,
		tx.Environment,
		tx.RawJWS,
	)
	return err
}

// CreateCompGrant inserts a promotional or support compensation grant for a user.
func (r *SubscriptionRepository) CreateCompGrant(ctx context.Context, userID, tier, reason, campaignID string, duration time.Duration) (*domain.Subscription, error) {
	now := time.Now()
	expiresAt := now.Add(duration)

	sub := &domain.Subscription{
		UserID:      userID,
		Source:      domain.SubSourceComp,
		Tier:        tier,
		Status:      domain.SubStatusActive,
		StartsAt:    now,
		ExpiresAt:   &expiresAt,
		CompReason:  &reason,
		CampaignID:  &campaignID,
		Environment: "production",
	}

	err := r.UpsertSubscription(ctx, sub)
	if err != nil {
		return nil, err
	}
	return sub, nil
}
