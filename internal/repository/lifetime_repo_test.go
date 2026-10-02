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
				(SELECT MIN(check_in_date::timestamptz) FROM check_ins WHERE pet_id = $1),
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
