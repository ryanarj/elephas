package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"elephas/internal/domain"
)

type NotificationRepository struct {
	db *sql.DB
}

func NewNotificationRepository(db *sql.DB) *NotificationRepository {
	return &NotificationRepository{db: db}
}

// SaveNotification stores an incoming notification in the durable inbox.
// Returns isNew=true if newly inserted, or isNew=false if already received (idempotent duplicate).
func (r *NotificationRepository) SaveNotification(ctx context.Context, notif *domain.AppStoreNotification) (bool, error) {
	if r.db == nil {
		return false, fmt.Errorf("database handle is nil")
	}
	if notif == nil || notif.NotificationUUID == "" {
		return false, errors.New("cannot save notification with empty notification_uuid")
	}

	query := `
		INSERT INTO appstore_notifications (
			id, notification_uuid, notification_type, subtype, status, retry_count, payload, received_at
		)
		VALUES (gen_random_uuid(), $1, $2, $3, $4, 0, $5, NOW())
		ON CONFLICT (notification_uuid) DO NOTHING
		RETURNING id::text
	`

	var id string
	err := r.db.QueryRowContext(ctx, query,
		notif.NotificationUUID,
		notif.NotificationType,
		notif.Subtype,
		domain.NotificationStatusReceived,
		notif.Payload,
	).Scan(&id)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// Already exists
			return false, nil
		}
		return false, err
	}

	notif.ID = id
	return true, nil
}

// UpdateNotificationStatus updates the processing status, error message, and retry count.
func (r *NotificationRepository) UpdateNotificationStatus(ctx context.Context, notifUUID, status string, errMsg *string) error {
	if r.db == nil {
		return fmt.Errorf("database handle is nil")
	}

	var query string
	if status == domain.NotificationStatusProcessed {
		query = `
			UPDATE appstore_notifications
			SET status = $1,
			    error_message = $2,
			    processed_at = NOW()
			WHERE notification_uuid = $3
		`
	} else if status == domain.NotificationStatusFailed {
		query = `
			UPDATE appstore_notifications
			SET status = $1,
			    error_message = $2,
			    retry_count = retry_count + 1
			WHERE notification_uuid = $3
		`
	} else {
		query = `
			UPDATE appstore_notifications
			SET status = $1,
			    error_message = $2
			WHERE notification_uuid = $3
		`
	}

	res, err := r.db.ExecContext(ctx, query, status, errMsg, notifUUID)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return errors.New("notification not found")
	}
	return nil
}

// GetPendingNotifications returns unprocessed or retryable notifications.
func (r *NotificationRepository) GetPendingNotifications(ctx context.Context, limit int) ([]domain.AppStoreNotification, error) {
	if r.db == nil {
		return nil, fmt.Errorf("database handle is nil")
	}

	query := `
		SELECT 
			id::text, notification_uuid, notification_type, subtype,
			status, retry_count, error_message, payload, received_at, processed_at
		FROM appstore_notifications
		WHERE status IN ('received', 'failed')
		  AND retry_count < 5
		ORDER BY received_at ASC
		LIMIT $1
	`

	rows, err := r.db.QueryContext(ctx, query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var notifs []domain.AppStoreNotification
	for rows.Next() {
		var n domain.AppStoreNotification
		var subtype, errMsg sql.NullString
		var processedAt sql.NullTime

		err := rows.Scan(
			&n.ID,
			&n.NotificationUUID,
			&n.NotificationType,
			&subtype,
			&n.Status,
			&n.RetryCount,
			&errMsg,
			&n.Payload,
			&n.ReceivedAt,
			&processedAt,
		)
		if err != nil {
			return nil, err
		}

		if subtype.Valid {
			n.Subtype = &subtype.String
		}
		if errMsg.Valid {
			n.ErrorMessage = &errMsg.String
		}
		if processedAt.Valid {
			n.ProcessedAt = &processedAt.Time
		}

		notifs = append(notifs, n)
	}

	return notifs, rows.Err()
}
