package repository

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"elephas/internal/domain"
)

func TestUpsertCheckIn(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewCheckInRepository(db)
	now := time.Now()

	ci := &domain.DailyCheckIn{
		PetID:                   "pet-123",
		CheckInDate:             "2026-09-28",
		FASScore:                3,
		ExerciseMinutes:         45,
		MentalEnrichmentMinutes: 20,
		SleepQuality:            domain.SleepQualityNormal,
		RawTags:                 "calm,walk",
		Notes:                   "Good day",
	}

	mock.ExpectQuery(regexp.QuoteMeta(`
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
	`)).
		WithArgs(
			ci.PetID, ci.CheckInDate, ci.FASScore, ci.ExerciseMinutes,
			ci.MentalEnrichmentMinutes, ci.SleepQuality, ci.RawTags, ci.Notes,
		).
		WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).
			AddRow("ci-id-456", now))

	err = repo.UpsertCheckIn(ci)
	if err != nil {
		t.Fatalf("UpsertCheckIn failed: %v", err)
	}

	if ci.ID != "ci-id-456" {
		t.Errorf("Expected ci.ID 'ci-id-456', got '%s'", ci.ID)
	}
	if ci.CreatedAt.IsZero() {
		t.Errorf("Expected ci.CreatedAt to be set")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unmet sqlmock expectations: %v", err)
	}
}

func TestGetCheckInsByPetID(t *testing.T) {
	cols := []string{
		"id", "pet_id", "check_in_date", "fas_score", "exercise_minutes",
		"mental_enrichment_minutes", "sleep_quality", "raw_tags", "notes", "created_at",
	}

	t.Run("with days > 0", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := NewCheckInRepository(db)
		date1, _ := time.Parse("2006-01-02", "2026-09-25")
		date2, _ := time.Parse("2006-01-02", "2026-09-26")
		now := time.Now()

		mock.ExpectQuery(regexp.QuoteMeta(`
			SELECT id, pet_id, check_in_date, fas_score, exercise_minutes, mental_enrichment_minutes, sleep_quality, raw_tags, notes, created_at
			FROM daily_check_ins
			WHERE pet_id = $1 AND check_in_date >= $2
			ORDER BY check_in_date ASC
		`)).
			WithArgs("pet-123", sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows(cols).
				AddRow("ci-1", "pet-123", date1, 2, 30, 15, "Normal", "", "", now).
				AddRow("ci-2", "pet-123", date2, 1, 45, 20, "Great", "", "", now))

		list, err := repo.GetCheckInsByPetID("pet-123", 7)
		if err != nil {
			t.Fatalf("GetCheckInsByPetID failed: %v", err)
		}
		if len(list) != 2 {
			t.Fatalf("Expected 2 check-ins, got %d", len(list))
		}
		if list[0].CheckInDate != "2026-09-25" || list[1].CheckInDate != "2026-09-26" {
			t.Errorf("Unexpected dates: %s, %s", list[0].CheckInDate, list[1].CheckInDate)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})

	t.Run("with days = 0 (all time)", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := NewCheckInRepository(db)
		date1, _ := time.Parse("2006-01-02", "2026-09-20")
		now := time.Now()

		mock.ExpectQuery(regexp.QuoteMeta(`
			SELECT id, pet_id, check_in_date, fas_score, exercise_minutes, mental_enrichment_minutes, sleep_quality, raw_tags, notes, created_at
			FROM daily_check_ins
			WHERE pet_id = $1
			ORDER BY check_in_date ASC
		`)).
			WithArgs("pet-123").
			WillReturnRows(sqlmock.NewRows(cols).
				AddRow("ci-0", "pet-123", date1, 3, 20, 10, "Poor", "", "", now))

		list, err := repo.GetCheckInsByPetID("pet-123", 0)
		if err != nil {
			t.Fatalf("GetCheckInsByPetID failed: %v", err)
		}
		if len(list) != 1 {
			t.Fatalf("Expected 1 check-in, got %d", len(list))
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})
}

func TestGetCheckInDatesDescending(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewCheckInRepository(db)
	date1, _ := time.Parse("2006-01-02", "2026-09-27")
	date2, _ := time.Parse("2006-01-02", "2026-09-26")

	mock.ExpectQuery(regexp.QuoteMeta(`
		SELECT check_in_date
		FROM daily_check_ins
		WHERE pet_id = $1
		ORDER BY check_in_date DESC
	`)).
		WithArgs("pet-123").
		WillReturnRows(sqlmock.NewRows([]string{"check_in_date"}).
			AddRow(date1).
			AddRow(date2))

	dates, err := repo.GetCheckInDatesDescending("pet-123")
	if err != nil {
		t.Fatalf("GetCheckInDatesDescending failed: %v", err)
	}
	if len(dates) != 2 {
		t.Fatalf("Expected 2 dates, got %d", len(dates))
	}
	if dates[0] != "2026-09-27" || dates[1] != "2026-09-26" {
		t.Errorf("Unexpected dates: %v", dates)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unmet sqlmock expectations: %v", err)
	}
}

func TestCheckInRepository_ContextCancellation(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewCheckInRepository(db)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Canceled immediately

	ci := &domain.DailyCheckIn{
		PetID:       "pet-123",
		CheckInDate: "2026-09-28",
		FASScore:    3,
	}

	// Because context is already canceled, QueryRowContext fails with context.Canceled without DB execution
	err = repo.UpsertCheckInContext(ctx, ci)
	if err == nil {
		t.Fatalf("Expected error on canceled context, got nil")
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Expected context.Canceled error, got: %v", err)
	}

	_, err = repo.GetCheckInsByPetIDContext(ctx, "pet-123", 7)
	if err == nil {
		t.Fatalf("Expected error on canceled context, got nil")
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Expected context.Canceled error, got: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unmet sqlmock expectations: %v", err)
	}
}
