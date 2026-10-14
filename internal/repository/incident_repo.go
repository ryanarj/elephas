package repository

import (
	"context"
	"database/sql"
	"time"

	"elephas/internal/domain"
)

type IncidentRepository struct {
	db *sql.DB
}

func NewIncidentRepository(db *sql.DB) *IncidentRepository {
	return &IncidentRepository{db: db}
}

func (r *IncidentRepository) CreateIncident(inc *domain.TriggerIncident) error {
	return r.CreateIncidentContext(context.Background(), inc)
}

func (r *IncidentRepository) CreateIncidentContext(ctx context.Context, inc *domain.TriggerIncident) error {
	query := `
		INSERT INTO trigger_incidents (
			pet_id, incident_timestamp, trigger_name, reaction_severity, distance_meters, recovery_minutes, deescalation_strategy, notes, created_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
		RETURNING id, created_at
	`

	if inc.IncidentTimestamp.IsZero() {
		inc.IncidentTimestamp = time.Now()
	}

	return r.db.QueryRowContext(
		ctx,
		query,
		inc.PetID,
		inc.IncidentTimestamp,
		inc.TriggerName,
		inc.ReactionSeverity,
		inc.DistanceMeters,
		inc.RecoveryMinutes,
		inc.DeescalationStrategy,
		inc.Notes,
	).Scan(&inc.ID, &inc.CreatedAt)
}

func (r *IncidentRepository) GetIncidentCount(petID string, days int) (int, error) {
	return r.GetIncidentCountContext(context.Background(), petID, days)
}

func (r *IncidentRepository) GetIncidentCountContext(ctx context.Context, petID string, days int) (int, error) {
	var query string
	var count int
	var err error

	if days > 0 {
		since := time.Now().AddDate(0, 0, -days)
		query = `SELECT COUNT(*) FROM trigger_incidents WHERE pet_id = $1 AND incident_timestamp >= $2`
		err = r.db.QueryRowContext(ctx, query, petID, since).Scan(&count)
	} else {
		query = `SELECT COUNT(*) FROM trigger_incidents WHERE pet_id = $1`
		err = r.db.QueryRowContext(ctx, query, petID).Scan(&count)
	}

	return count, err
}

func (r *IncidentRepository) GetTopTriggers(petID string) ([]domain.TriggerFrequencyItem, int, error) {
	return r.GetTopTriggersContext(context.Background(), petID)
}

func (r *IncidentRepository) GetTopTriggersContext(ctx context.Context, petID string) ([]domain.TriggerFrequencyItem, int, error) {
	totalQuery := `SELECT COUNT(*) FROM trigger_incidents WHERE pet_id = $1`
	var total int
	if err := r.db.QueryRowContext(ctx, totalQuery, petID).Scan(&total); err != nil {
		return nil, 0, err
	}

	query := `
		SELECT 
			ti.trigger_name,
			COALESCE(bt.category::text, 'Auditory') as category,
			COUNT(ti.id) as incident_count,
			AVG(ti.reaction_severity) as avg_reaction_severity,
			AVG(ti.recovery_minutes) as avg_recovery_minutes
		FROM trigger_incidents ti
		LEFT JOIN behavior_triggers bt ON bt.pet_id = ti.pet_id AND bt.name = ti.trigger_name
		WHERE ti.pet_id = $1
		GROUP BY ti.trigger_name, category
		ORDER BY incident_count DESC
		LIMIT 10
	`

	rows, err := r.db.QueryContext(ctx, query, petID)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var items []domain.TriggerFrequencyItem
	for rows.Next() {
		var item domain.TriggerFrequencyItem
		if err := rows.Scan(
			&item.TriggerName,
			&item.Category,
			&item.IncidentCount,
			&item.AvgReactionSeverity,
			&item.AvgRecoveryMinutes,
		); err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}

	return items, total, nil
}
