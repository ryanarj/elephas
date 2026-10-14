package repository

import (
	"context"
	"database/sql"
	"time"

	"elephas/internal/domain"
)

type TrainingRepository struct {
	db *sql.DB
}

func NewTrainingRepository(db *sql.DB) *TrainingRepository {
	return &TrainingRepository{db: db}
}

func (r *TrainingRepository) CreateTrainingSession(ts *domain.TrainingSession) error {
	return r.CreateTrainingSessionContext(context.Background(), ts)
}

func (r *TrainingRepository) CreateTrainingSessionContext(ctx context.Context, ts *domain.TrainingSession) error {
	query := `
		INSERT INTO training_sessions (
			pet_id, session_timestamp, tool_type, title, target_duration_seconds, actual_duration_seconds,
			outcome_rating, sound_trigger_name, starting_volume, ending_volume, click_count, treats_count, raw_tags, notes, created_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, NOW())
		RETURNING id, created_at
	`

	if ts.SessionTimestamp.IsZero() {
		ts.SessionTimestamp = time.Now()
	}

	return r.db.QueryRowContext(
		ctx,
		query,
		ts.PetID,
		ts.SessionTimestamp,
		ts.ToolType,
		ts.Title,
		ts.TargetDurationSeconds,
		ts.ActualDurationSeconds,
		ts.OutcomeRating,
		ts.SoundTriggerName,
		ts.StartingVolume,
		ts.EndingVolume,
		ts.ClickCount,
		ts.TreatsCount,
		ts.RawTags,
		ts.Notes,
	).Scan(&ts.ID, &ts.CreatedAt)
}

func (r *TrainingRepository) GetSessionsByPetID(petID string) ([]domain.TrainingSession, error) {
	return r.GetSessionsByPetIDContext(context.Background(), petID)
}

func (r *TrainingRepository) GetSessionsByPetIDContext(ctx context.Context, petID string) ([]domain.TrainingSession, error) {
	query := `
		SELECT id, pet_id, session_timestamp, tool_type, title, target_duration_seconds, actual_duration_seconds,
		       outcome_rating, sound_trigger_name, starting_volume, ending_volume, click_count, treats_count, raw_tags, notes, created_at
		FROM training_sessions
		WHERE pet_id = $1
		ORDER BY session_timestamp DESC
	`

	rows, err := r.db.QueryContext(ctx, query, petID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var sessions []domain.TrainingSession
	for rows.Next() {
		var ts domain.TrainingSession
		var soundTrigger sql.NullString
		var startVol, endVol sql.NullFloat64
		var clicks, treats sql.NullInt32

		if err := rows.Scan(
			&ts.ID,
			&ts.PetID,
			&ts.SessionTimestamp,
			&ts.ToolType,
			&ts.Title,
			&ts.TargetDurationSeconds,
			&ts.ActualDurationSeconds,
			&ts.OutcomeRating,
			&soundTrigger,
			&startVol,
			&endVol,
			&clicks,
			&treats,
			&ts.RawTags,
			&ts.Notes,
			&ts.CreatedAt,
		); err != nil {
			return nil, err
		}

		if soundTrigger.Valid {
			ts.SoundTriggerName = &soundTrigger.String
		}
		if startVol.Valid {
			ts.StartingVolume = &startVol.Float64
		}
		if endVol.Valid {
			ts.EndingVolume = &endVol.Float64
		}
		if clicks.Valid {
			c := int(clicks.Int32)
			ts.ClickCount = &c
		}
		if treats.Valid {
			tr := int(treats.Int32)
			ts.TreatsCount = &tr
		}

		sessions = append(sessions, ts)
	}

	return sessions, nil
}
