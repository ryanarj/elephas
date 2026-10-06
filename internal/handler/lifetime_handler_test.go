package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"elephas/internal/domain"
	"elephas/internal/repository"
)

func TestLifetimeHandler_GetLifetimeSummary(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	petRepo := repository.NewPetRepository(db)
	lifetimeRepo := repository.NewLifetimeRepository(db)
	checkInRepo := repository.NewCheckInRepository(db)
	handler := NewLifetimeHandler(petRepo, lifetimeRepo, checkInRepo)

	petID := "pet-123"
	now := time.Now()
	birthDate := now.AddDate(-2, 0, 0).Format("2006-01-02")
	adoptionDate := now.AddDate(0, 0, -45).Format("2006-01-02")

	// 1. Pet query
	cols := []string{
		"id", "user_id", "name", "species", "breed", "birth_date", "adoption_date", "age",
		"weight_lbs", "is_rescue", "baseline_fas", "dunbar_bite_level",
		"known_behaviors", "notes", "created_at", "updated_at",
	}
	mock.ExpectQuery(regexp.QuoteMeta(`
		SELECT id, user_id, name, species, breed, birth_date, adoption_date, age, weight_lbs, is_rescue, baseline_fas, dunbar_bite_level, known_behaviors, notes, created_at, updated_at
		FROM pet_profiles
		WHERE id = $1
	`)).
		WithArgs(petID).
		WillReturnRows(sqlmock.NewRows(cols).AddRow(
			petID, "usr_123", "Luna", "Dog", "Golden", &birthDate, &adoptionDate, 2,
			55.0, true, 2, 0, []byte("[]"), "Sweet", now, now,
		))

	// 2. Earliest activity query for rescue
	mock.ExpectQuery(regexp.QuoteMeta(`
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
	`)).
		WithArgs(petID).
		WillReturnRows(sqlmock.NewRows([]string{"earliest"}).AddRow(now.AddDate(0, 0, -45)))

	// 3. Harmony total XP query
	mock.ExpectQuery(regexp.QuoteMeta(`
		SELECT COALESCE(SUM(xp_awarded), 0)
		FROM pet_harmony_events
		WHERE pet_id = $1
	`)).
		WithArgs(petID).
		WillReturnRows(sqlmock.NewRows([]string{"total_xp"}).AddRow(1840))

	// 4. Trajectory stats check-ins
	mock.ExpectQuery(regexp.QuoteMeta(`
		SELECT 
			COUNT(*),
			COALESCE(AVG(fas_score), 0.0),
			COUNT(CASE WHEN fas_score <= 2 THEN 1 END)
		FROM daily_check_ins
		WHERE pet_id = $1
	`)).
		WithArgs(petID).
		WillReturnRows(sqlmock.NewRows([]string{"count", "avg", "low"}).AddRow(50, 1.8, 30))

	// 5. Baseline vs recent delta
	mock.ExpectQuery(regexp.QuoteMeta(`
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
	`)).
		WithArgs(petID).
		WillReturnRows(sqlmock.NewRows([]string{"base", "recent"}).AddRow(3.2, 1.8))

	// 6. Incidents
	mock.ExpectQuery(regexp.QuoteMeta(`
		SELECT 
			COUNT(*),
			COALESCE(MIN(recovery_minutes), 0)
		FROM trigger_incidents
		WHERE pet_id = $1
	`)).
		WithArgs(petID).
		WillReturnRows(sqlmock.NewRows([]string{"count", "min"}).AddRow(5, 2))

	// 7. Training sessions
	mock.ExpectQuery(regexp.QuoteMeta(`
		SELECT 
			COUNT(*),
			COUNT(CASE WHEN outcome_rating = 'calm' THEN 1 END),
			COUNT(CASE WHEN tool_type = 'departure' AND outcome_rating = 'calm' THEN 1 END),
			COUNT(CASE WHEN tool_type = 'soundDesensitization' THEN 1 END),
			COALESCE(SUM(CASE WHEN tool_type = 'clicker' THEN click_count ELSE 0 END), 0)
		FROM training_sessions
		WHERE pet_id = $1
	`)).
		WithArgs(petID).
		WillReturnRows(sqlmock.NewRows([]string{"count", "calm", "depart", "sound", "click"}).AddRow(20, 18, 10, 3, 100))

	// 8. Earliest activity query for days tracked
	mock.ExpectQuery(regexp.QuoteMeta(`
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
	`)).
		WithArgs(petID).
		WillReturnRows(sqlmock.NewRows([]string{"earliest"}).AddRow(now.AddDate(0, 0, -45)))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/pets/"+petID+"/lifetime/summary", nil)
	req.SetPathValue("pet_id", petID)
	rec := httptest.NewRecorder()

	handler.GetLifetimeSummary(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp domain.LifetimeSummaryResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	if resp.HumanAgeEquivalent <= 0 {
		t.Errorf("Expected positive human age, got %d", resp.HumanAgeEquivalent)
	}
	if resp.RescueJourney == nil || resp.RescueJourney.PhaseNumber != 3 {
		t.Errorf("Expected rescue journey phase 3 (45 days in), got %+v", resp.RescueJourney)
	}
	if resp.Harmony.Level <= 0 {
		t.Errorf("Expected valid harmony level, got %d", resp.Harmony.Level)
	}
}

func TestLifetimeHandler_UnlockBadge(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	petRepo := repository.NewPetRepository(db)
	lifetimeRepo := repository.NewLifetimeRepository(db)
	checkInRepo := repository.NewCheckInRepository(db)
	handler := NewLifetimeHandler(petRepo, lifetimeRepo, checkInRepo)

	petID := "pet-123"
	badgeID := "puppyhood_explorer"

	mock.ExpectExec(regexp.QuoteMeta(`
		INSERT INTO pet_lifetime_badges (pet_id, badge_id, category, unlocked_at, metadata)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (pet_id, badge_id) DO NOTHING
	`)).
		WithArgs(petID, badgeID, "Life Stage", sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))

	body := []byte(`{"category":"Life Stage","metadata":{"notes":"Unlocked"}}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/pets/"+petID+"/lifetime/badges/"+badgeID+"/unlock", bytes.NewReader(body))
	req.SetPathValue("pet_id", petID)
	req.SetPathValue("badge_id", badgeID)
	rec := httptest.NewRecorder()

	handler.UnlockBadge(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestLifetimeHandler_GetLifetimeTimeline(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	petRepo := repository.NewPetRepository(db)
	lifetimeRepo := repository.NewLifetimeRepository(db)
	checkInRepo := repository.NewCheckInRepository(db)
	handler := NewLifetimeHandler(petRepo, lifetimeRepo, checkInRepo)

	petID := "pet-123"
	now := time.Now()
	birthDate := now.AddDate(-2, 0, 0).Format("2006-01-02")
	weight := 25.0

	// 1. Get pet profile
	cols := []string{
		"id", "user_id", "name", "species", "breed", "birth_date", "adoption_date", "age",
		"weight_lbs", "is_rescue", "baseline_fas", "dunbar_bite_level",
		"known_behaviors", "notes", "created_at", "updated_at",
	}
	mock.ExpectQuery(regexp.QuoteMeta(`
		SELECT id, user_id, name, species, breed, birth_date, adoption_date, age, weight_lbs, is_rescue, baseline_fas, dunbar_bite_level, known_behaviors, notes, created_at, updated_at
		FROM pet_profiles
		WHERE id = $1
	`)).
		WithArgs(petID).
		WillReturnRows(sqlmock.NewRows(cols).AddRow(
			petID, "usr_123", "Buddy", "dog", "Labrador", &birthDate, nil, 2,
			&weight, false, 2, 0, []byte("[]"), "Good dog", now.AddDate(-2, 0, 0), now,
		))

	// 2. Timeline query
	mock.ExpectQuery(regexp.QuoteMeta(`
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
	`)).
		WithArgs(petID).
		WillReturnRows(sqlmock.NewRows([]string{"id", "timestamp", "event_type", "title", "subtitle", "fas_score"}).
			AddRow("event-1", now, "checkin", "Daily Check-In", "FAS Score: 2", 2))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/pets/"+petID+"/lifetime/timeline", nil)
	req.SetPathValue("pet_id", petID)
	rec := httptest.NewRecorder()

	handler.GetLifetimeTimeline(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp domain.LifetimeTimelineResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Failed to decode timeline response: %v", err)
	}

	if len(resp.Timeline) != 1 {
		t.Fatalf("Expected 1 timeline event, got %d", len(resp.Timeline))
	}
	if resp.Timeline[0].LifeStage == "" {
		t.Errorf("Expected life stage to be calculated and populated")
	}
}

