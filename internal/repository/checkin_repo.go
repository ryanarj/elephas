package repository

import (
	"context"
	"database/sql"
	"time"

	"elephas/internal/domain"
)

type CheckInRepository struct {
	db *sql.DB
}

func NewCheckInRepository(db *sql.DB) *CheckInRepository {
	return &CheckInRepository{db: db}
}

func (r *CheckInRepository) UpsertCheckIn(ci *domain.DailyCheckIn) error {
	return r.UpsertCheckInContext(context.Background(), ci)
}

func (r *CheckInRepository) UpsertCheckInContext(ctx context.Context, ci *domain.DailyCheckIn) error {
	query := `
		INSERT INTO daily_check_ins (
			pet_id, check_in_date, fas_score, exercise_minutes, mental_enrichment_minutes, sleep_quality, raw_tags, notes, created_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
		ON CONFLICT (pet_id, check_in_date) DO UPDATE SET
			fas_score = EXCLUDED.fas_score,
			exercise_minutes = EXCLUDED.exercise_minutes,
			mental_enrichment_minutes = EXCLUDED.mental_enrichment_minutes,
			sleep_quality = EXCLUDED.sleep_quality,
			raw_tags = EXCLUDED.raw_tags,
			notes = EXCLUDED.notes
		RETURNING id, created_at
	`

	return r.db.QueryRowContext(
		ctx,
		query,
		ci.PetID,
		ci.CheckInDate,
		ci.FASScore,
		ci.ExerciseMinutes,
		ci.MentalEnrichmentMinutes,
		ci.SleepQuality,
		ci.RawTags,
		ci.Notes,
	).Scan(&ci.ID, &ci.CreatedAt)
}

func (r *CheckInRepository) GetCheckInsByPetID(petID string, days int) ([]domain.DailyCheckIn, error) {
	return r.GetCheckInsByPetIDContext(context.Background(), petID, days)
}

func (r *CheckInRepository) GetCheckInsByPetIDContext(ctx context.Context, petID string, days int) ([]domain.DailyCheckIn, error) {
	var query string
	var rows *sql.Rows
	var err error

	if days > 0 {
		startDate := time.Now().AddDate(0, 0, -days).Format("2006-01-02")
		query = `
			SELECT id, pet_id, check_in_date, fas_score, exercise_minutes, mental_enrichment_minutes, sleep_quality, raw_tags, notes, created_at
			FROM daily_check_ins
			WHERE pet_id = $1 AND check_in_date >= $2
			ORDER BY check_in_date ASC
		`
		rows, err = r.db.QueryContext(ctx, query, petID, startDate)
	} else {
		query = `
			SELECT id, pet_id, check_in_date, fas_score, exercise_minutes, mental_enrichment_minutes, sleep_quality, raw_tags, notes, created_at
			FROM daily_check_ins
			WHERE pet_id = $1
			ORDER BY check_in_date ASC
		`
		rows, err = r.db.QueryContext(ctx, query, petID)
	}

	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []domain.DailyCheckIn
	for rows.Next() {
		var ci domain.DailyCheckIn
		var t time.Time
		if err := rows.Scan(
			&ci.ID,
			&ci.PetID,
			&t,
			&ci.FASScore,
			&ci.ExerciseMinutes,
			&ci.MentalEnrichmentMinutes,
			&ci.SleepQuality,
			&ci.RawTags,
			&ci.Notes,
			&ci.CreatedAt,
		); err != nil {
			return nil, err
		}
		ci.CheckInDate = t.Format("2006-01-02")
		list = append(list, ci)
	}

	return list, nil
}

func (r *CheckInRepository) GetCheckInDatesDescending(petID string) ([]string, error) {
	return r.GetCheckInDatesDescendingContext(context.Background(), petID)
}

func (r *CheckInRepository) GetCheckInDatesDescendingContext(ctx context.Context, petID string) ([]string, error) {
	query := `
		SELECT check_in_date
		FROM daily_check_ins
		WHERE pet_id = $1
		ORDER BY check_in_date DESC
	`
	rows, err := r.db.QueryContext(ctx, query, petID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var dates []string
	for rows.Next() {
		var t time.Time
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		dates = append(dates, t.Format("2006-01-02"))
	}
	return dates, nil
}
