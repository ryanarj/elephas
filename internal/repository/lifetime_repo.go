package repository

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"time"

	"elephas/internal/domain"
)

type LifetimeRepository struct {
	db *sql.DB
}

func NewLifetimeRepository(db *sql.DB) *LifetimeRepository {
	return &LifetimeRepository{db: db}
}

// GetEarliestActivityDate returns the earliest logged activity timestamp or pet creation date.
func (r *LifetimeRepository) GetEarliestActivityDate(petID string) (time.Time, error) {
	query := `
		SELECT COALESCE(
			LEAST(
				(SELECT MIN(check_in_date::timestamptz) FROM daily_check_ins WHERE pet_id = $1),
				(SELECT MIN(incident_timestamp) FROM trigger_incidents WHERE pet_id = $1),
				(SELECT MIN(session_timestamp) FROM training_sessions WHERE pet_id = $1),
				(SELECT created_at FROM pet_profiles WHERE id = $1)
			),
			(SELECT created_at FROM pet_profiles WHERE id = $1),
			NOW()
		)
	`
	var earliest time.Time
	err := r.db.QueryRow(query, petID).Scan(&earliest)
	if err != nil {
		return time.Now(), err
	}
	return earliest, nil
}

// GetUnlockedBadges retrieves all unlocked badges for a pet.
func (r *LifetimeRepository) GetUnlockedBadges(petID string) (map[string]time.Time, error) {
	query := `
		SELECT badge_id, unlocked_at
		FROM pet_lifetime_badges
		WHERE pet_id = $1
	`
	rows, err := r.db.Query(query, petID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	unlocked := make(map[string]time.Time)
	for rows.Next() {
		var badgeID string
		var unlockedAt time.Time
		if err := rows.Scan(&badgeID, &unlockedAt); err != nil {
			return nil, err
		}
		unlocked[badgeID] = unlockedAt
	}
	return unlocked, nil
}

// UnlockBadge idempotently records an unlocked badge.
func (r *LifetimeRepository) UnlockBadge(petID, badgeID, category string, unlockedAt time.Time, metadata map[string]interface{}) error {
	metaJSON, err := json.Marshal(metadata)
	if err != nil {
		metaJSON = []byte("{}")
	}

	if unlockedAt.IsZero() {
		unlockedAt = time.Now()
	}

	query := `
		INSERT INTO pet_lifetime_badges (pet_id, badge_id, category, unlocked_at, metadata)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (pet_id, badge_id) DO NOTHING
	`
	_, err = r.db.Exec(query, petID, badgeID, category, unlockedAt, metaJSON)
	return err
}

// GetTotalHarmonyXP calculates total bond XP for a pet.
func (r *LifetimeRepository) GetTotalHarmonyXP(petID string) (int, error) {
	query := `
		SELECT COALESCE(SUM(xp_awarded), 0)
		FROM pet_harmony_events
		WHERE pet_id = $1
	`
	var totalXP int
	err := r.db.QueryRow(query, petID).Scan(&totalXP)
	return totalXP, err
}

// RecordHarmonyEvent records an audit log entry for earned Harmony XP.
func (r *LifetimeRepository) RecordHarmonyEvent(petID, eventType string, xpAwarded int) error {
	if xpAwarded <= 0 {
		return nil
	}
	query := `
		INSERT INTO pet_harmony_events (pet_id, event_type, xp_awarded, created_at)
		VALUES ($1, $2, $3, NOW())
	`
	_, err := r.db.Exec(query, petID, eventType, xpAwarded)
	return err
}

// GetLifetimeStats aggregates trajectory metrics and raw inputs for badge evaluation.
func (r *LifetimeRepository) GetLifetimeStats(petID string) (domain.LifetimeTrajectory, domain.BadgeEvaluationInput, error) {
	var traj domain.LifetimeTrajectory
	var badgeInput domain.BadgeEvaluationInput

	// 1. Check-ins aggregates
	checkinQuery := `
		SELECT 
			COUNT(*),
			COALESCE(AVG(fas_score), 0.0),
			COUNT(CASE WHEN fas_score <= 2 THEN 1 END)
		FROM daily_check_ins
		WHERE pet_id = $1
	`
	var totalCheckins, lowFasCheckins int
	var avgFAS float64
	if err := r.db.QueryRow(checkinQuery, petID).Scan(&totalCheckins, &avgFAS, &lowFasCheckins); err != nil && err != sql.ErrNoRows {
		return traj, badgeInput, err
	}

	traj.TotalCheckins = totalCheckins
	traj.LifetimeAverageFAS = math.Round(avgFAS*10.0) / 10.0
	badgeInput.TotalCheckIns = totalCheckins
	badgeInput.AdultCheckInsLowFAS = lowFasCheckins

	// 2. Baseline FAS (first 14 days) vs Recent FAS (last 14 days) for lifetime FAS delta
	deltaQuery := `
		WITH baseline AS (
			SELECT AVG(fas_score) AS val
			FROM (
				SELECT fas_score FROM daily_check_ins
				WHERE pet_id = $1
				ORDER BY check_in_date ASC
				LIMIT 14
			) b
		),
		recent AS (
			SELECT AVG(fas_score) AS val
			FROM (
				SELECT fas_score FROM daily_check_ins
				WHERE pet_id = $1
				ORDER BY check_in_date DESC
				LIMIT 14
			) r
		)
		SELECT 
			COALESCE((SELECT val FROM baseline), 0.0),
			COALESCE((SELECT val FROM recent), 0.0)
	`
	var baselineAvg, recentAvg float64
	if err := r.db.QueryRow(deltaQuery, petID).Scan(&baselineAvg, &recentAvg); err == nil {
		if baselineAvg > 0 && recentAvg > 0 {
			traj.LifetimeFASDelta = math.Round((recentAvg-baselineAvg)*10.0) / 10.0
		}
	}

	// 3. Incidents aggregates
	incidentQuery := `
		SELECT 
			COUNT(*),
			COALESCE(MIN(recovery_minutes), 0)
		FROM trigger_incidents
		WHERE pet_id = $1
	`
	var totalIncidents, minRecovery int
	if err := r.db.QueryRow(incidentQuery, petID).Scan(&totalIncidents, &minRecovery); err != nil && err != sql.ErrNoRows {
		return traj, badgeInput, err
	}
	traj.TotalIncidents = totalIncidents
	badgeInput.FastestRecoveryMins = minRecovery

	// 4. Training sessions aggregates
	trainingQuery := `
		SELECT 
			COUNT(*),
			COUNT(CASE WHEN outcome_rating = 'calm' THEN 1 END),
			COUNT(CASE WHEN tool_type = 'departure' AND outcome_rating = 'calm' THEN 1 END),
			COUNT(CASE WHEN tool_type = 'soundDesensitization' THEN 1 END),
			COALESCE(SUM(CASE WHEN tool_type = 'clicker' THEN click_count ELSE 0 END), 0)
		FROM training_sessions
		WHERE pet_id = $1
	`
	var totalSessions, calmSessions, calmDepartures, soundSessions, clickCount int
	if err := r.db.QueryRow(trainingQuery, petID).Scan(
		&totalSessions,
		&calmSessions,
		&calmDepartures,
		&soundSessions,
		&clickCount,
	); err != nil && err != sql.ErrNoRows {
		return traj, badgeInput, err
	}

	traj.TotalTrainingSessions = totalSessions
	if totalSessions > 0 {
		traj.CalmSuccessRate = math.Round((float64(calmSessions)/float64(totalSessions))*1000.0) / 10.0
	}

	badgeInput.CalmDepartureCount = calmDepartures
	badgeInput.SoundSessionsCount = soundSessions
	badgeInput.TotalClickerMarks = clickCount

	// 5. Earliest activity date for days tracked
	earliest, err := r.GetEarliestActivityDate(petID)
	if err == nil && !earliest.IsZero() {
		days := int(math.Floor(time.Since(earliest).Hours() / 24.0))
		if days < 1 {
			days = 1
		}
		traj.DaysTracked = days
	}

	return traj, badgeInput, nil
}

// GetLifetimeTimeline fetches chronological history across check-ins, incidents, sessions, and medications.
func (r *LifetimeRepository) GetLifetimeTimeline(petID string) ([]domain.LifetimeTimelineEvent, error) {
	query := `
		SELECT id, timestamp, event_type, title, subtitle, fas_score
		FROM (
			SELECT 
				id::text, 
				check_in_date::timestamptz AS timestamp, 
				'checkin' AS event_type, 
				'Daily Check-In' AS title, 
				CONCAT('FAS Score: ', fas_score, ' • ', exercise_minutes, 'm exercise, ', mental_enrichment_minutes, 'm enrichment') AS subtitle,
				fas_score
			FROM daily_check_ins
			WHERE pet_id = $1

			UNION ALL

			SELECT 
				id::text, 
				incident_timestamp AS timestamp, 
				'incident' AS event_type, 
				CONCAT('Trigger: ', trigger_name) AS title, 
				CONCAT('Severity: ', reaction_severity, '/5 • Recovery: ', recovery_minutes, 'm') AS subtitle,
				reaction_severity AS fas_score
			FROM trigger_incidents
			WHERE pet_id = $1

			UNION ALL

			SELECT 
				id::text, 
				session_timestamp AS timestamp, 
				'training' AS event_type, 
				CONCAT('Training: ', tool_type) AS title, 
				CONCAT('Outcome: ', outcome_rating, ' • Duration: ', actual_duration_seconds, 's') AS subtitle,
				NULL::int AS fas_score
			FROM training_sessions
			WHERE pet_id = $1

			UNION ALL

			SELECT 
				id::text, 
				created_at AS timestamp, 
				'medication' AS event_type, 
				CONCAT('Medication Started: ', name) AS title, 
				CONCAT('Dosage: ', dosage, ' • Frequency: ', frequency) AS subtitle,
				NULL::int AS fas_score
			FROM pet_medications
			WHERE pet_id = $1
		) combined
		ORDER BY timestamp DESC
		LIMIT 100
	`

	rows, err := r.db.Query(query, petID)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch lifetime timeline: %w", err)
	}
	defer rows.Close()

	var events []domain.LifetimeTimelineEvent
	for rows.Next() {
		var event domain.LifetimeTimelineEvent
		var fasScore sql.NullInt32
		if err := rows.Scan(
			&event.ID,
			&event.Timestamp,
			&event.EventType,
			&event.Title,
			&event.Subtitle,
			&fasScore,
		); err != nil {
			return nil, err
		}
		if fasScore.Valid {
			score := int(fasScore.Int32)
			event.FASScore = &score
		}
		events = append(events, event)
	}

	return events, nil
}
