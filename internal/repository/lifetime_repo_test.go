package repository

import (
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestGetEarliestActivityDate(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewLifetimeRepository(db)
	petID := "pet-123"
	expectedDate := time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)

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
		WillReturnRows(sqlmock.NewRows([]string{"earliest"}).AddRow(expectedDate))

	got, err := repo.GetEarliestActivityDate(petID)
	if err != nil {
		t.Fatalf("GetEarliestActivityDate failed: %v", err)
	}
	if !got.Equal(expectedDate) {
		t.Errorf("Expected %v, got %v", expectedDate, got)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unmet sqlmock expectations: %v", err)
	}
}

func TestGetUnlockedBadges(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewLifetimeRepository(db)
	petID := "pet-123"
	now := time.Now()

	mock.ExpectQuery(regexp.QuoteMeta(`
		SELECT badge_id, unlocked_at
		FROM pet_lifetime_badges
		WHERE pet_id = $1
	`)).
		WithArgs(petID).
		WillReturnRows(sqlmock.NewRows([]string{"badge_id", "unlocked_at"}).
			AddRow("puppyhood_explorer", now))

	badges, err := repo.GetUnlockedBadges(petID)
	if err != nil {
		t.Fatalf("GetUnlockedBadges failed: %v", err)
	}
	if len(badges) != 1 || badges["puppyhood_explorer"].IsZero() {
		t.Errorf("Expected 1 unlocked badge, got %v", badges)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unmet sqlmock expectations: %v", err)
	}
}

func TestUnlockBadge(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewLifetimeRepository(db)
	petID := "pet-123"
	now := time.Now()

	mock.ExpectExec(regexp.QuoteMeta(`
		INSERT INTO pet_lifetime_badges (pet_id, badge_id, category, unlocked_at, metadata)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (pet_id, badge_id) DO NOTHING
	`)).
		WithArgs(petID, "puppyhood_explorer", "Life Stage", now, []byte("{}")).
		WillReturnResult(sqlmock.NewResult(1, 1))

	err = repo.UnlockBadge(petID, "puppyhood_explorer", "Life Stage", now, map[string]interface{}{})
	if err != nil {
		t.Fatalf("UnlockBadge failed: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unmet sqlmock expectations: %v", err)
	}
}

func TestHarmonyEvents(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewLifetimeRepository(db)
	petID := "pet-123"

	// 1. Record Harmony Event
	mock.ExpectExec(regexp.QuoteMeta(`
		INSERT INTO pet_harmony_events (pet_id, event_type, xp_awarded, created_at)
		VALUES ($1, $2, $3, NOW())
	`)).
		WithArgs(petID, "checkin", 15).
		WillReturnResult(sqlmock.NewResult(1, 1))

	err = repo.RecordHarmonyEvent(petID, "checkin", 15)
	if err != nil {
		t.Fatalf("RecordHarmonyEvent failed: %v", err)
	}

	// 2. Get Total Harmony XP
	mock.ExpectQuery(regexp.QuoteMeta(`
		SELECT COALESCE(SUM(xp_awarded), 0)
		FROM pet_harmony_events
		WHERE pet_id = $1
	`)).
		WithArgs(petID).
		WillReturnRows(sqlmock.NewRows([]string{"total_xp"}).AddRow(150))

	totalXP, err := repo.GetTotalHarmonyXP(petID)
	if err != nil {
		t.Fatalf("GetTotalHarmonyXP failed: %v", err)
	}
	if totalXP != 150 {
		t.Errorf("Expected 150 XP, got %d", totalXP)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unmet sqlmock expectations: %v", err)
	}
}

func TestGetLifetimeTimeline(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewLifetimeRepository(db)
	petID := "pet-123"
	now := time.Now()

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
			AddRow("evt-1", now, "checkin", "Daily Check-In", "FAS Score: 2", 2).
			AddRow("evt-2", now.Add(-1*time.Hour), "training", "Training: clicker", "Outcome: calm", nil))

	events, err := repo.GetLifetimeTimeline(petID)
	if err != nil {
		t.Fatalf("GetLifetimeTimeline failed: %v", err)
	}

	if len(events) != 2 {
		t.Fatalf("Expected 2 events, got %d", len(events))
	}
	if events[0].ID != "evt-1" || events[0].FASScore == nil || *events[0].FASScore != 2 {
		t.Errorf("Unexpected event 0: %+v", events[0])
	}
	if events[1].ID != "evt-2" || events[1].FASScore != nil {
		t.Errorf("Unexpected event 1: %+v", events[1])
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unmet sqlmock expectations: %v", err)
	}
}

