package repository

import (
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"elephas/internal/domain"
)

func TestCreateTrainingSession(t *testing.T) {
	t.Run("with sound desensitization nullable fields", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := NewTrainingRepository(db)
		now := time.Now()
		sound := "Thunder"
		startVol := 0.2
		endVol := 0.5
		clicks := 10
		treats := 15

		ts := &domain.TrainingSession{
			PetID:                 "pet-123",
			SessionTimestamp:      now,
			ToolType:              domain.ToolSoundDesensitization,
			Title:                 "Thunder storm desensitization",
			TargetDurationSeconds: 120,
			ActualDurationSeconds: 120,
			OutcomeRating:         domain.OutcomeCalm,
			SoundTriggerName:      &sound,
			StartingVolume:        &startVol,
			EndingVolume:          &endVol,
			ClickCount:            &clicks,
			TreatsCount:           &treats,
			RawTags:               "audio,calm",
			Notes:                 "Handled well",
		}

		mock.ExpectQuery(regexp.QuoteMeta(`
			INSERT INTO training_sessions (
				pet_id, session_timestamp, tool_type, title, target_duration_seconds, actual_duration_seconds,
				outcome_rating, sound_trigger_name, starting_volume, ending_volume, click_count, treats_count, raw_tags, notes, created_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, NOW())
			RETURNING id, created_at
		`)).
			WithArgs(
				ts.PetID, ts.SessionTimestamp, ts.ToolType, ts.Title,
				ts.TargetDurationSeconds, ts.ActualDurationSeconds, ts.OutcomeRating,
				ts.SoundTriggerName, ts.StartingVolume, ts.EndingVolume,
				ts.ClickCount, ts.TreatsCount, ts.RawTags, ts.Notes,
			).
			WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).
				AddRow("session-123", now))

		err = repo.CreateTrainingSession(ts)
		if err != nil {
			t.Fatalf("CreateTrainingSession failed: %v", err)
		}
		if ts.ID != "session-123" {
			t.Errorf("Expected ts.ID 'session-123', got '%s'", ts.ID)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})

	t.Run("with zero timestamp and null optional fields", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := NewTrainingRepository(db)
		now := time.Now()

		ts := &domain.TrainingSession{
			PetID:                 "pet-123",
			ToolType:              domain.ToolDeparture,
			Title:                 "Departure training",
			TargetDurationSeconds: 60,
			ActualDurationSeconds: 45,
			OutcomeRating:         domain.OutcomeAlert,
		}

		mock.ExpectQuery(regexp.QuoteMeta(`
			INSERT INTO training_sessions (
				pet_id, session_timestamp, tool_type, title, target_duration_seconds, actual_duration_seconds,
				outcome_rating, sound_trigger_name, starting_volume, ending_volume, click_count, treats_count, raw_tags, notes, created_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, NOW())
			RETURNING id, created_at
		`)).
			WithArgs(
				ts.PetID, sqlmock.AnyArg(), ts.ToolType, ts.Title,
				ts.TargetDurationSeconds, ts.ActualDurationSeconds, ts.OutcomeRating,
				ts.SoundTriggerName, ts.StartingVolume, ts.EndingVolume,
				ts.ClickCount, ts.TreatsCount, ts.RawTags, ts.Notes,
			).
			WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).
				AddRow("session-456", now))

		err = repo.CreateTrainingSession(ts)
		if err != nil {
			t.Fatalf("CreateTrainingSession failed: %v", err)
		}
		if ts.SessionTimestamp.IsZero() {
			t.Errorf("Expected SessionTimestamp to be set")
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})
}

func TestGetSessionsByPetID(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewTrainingRepository(db)
	now := time.Now()

	cols := []string{
		"id", "pet_id", "session_timestamp", "tool_type", "title",
		"target_duration_seconds", "actual_duration_seconds", "outcome_rating",
		"sound_trigger_name", "starting_volume", "ending_volume",
		"click_count", "treats_count", "raw_tags", "notes", "created_at",
	}

	mock.ExpectQuery(regexp.QuoteMeta(`
		SELECT id, pet_id, session_timestamp, tool_type, title, target_duration_seconds, actual_duration_seconds,
		       outcome_rating, sound_trigger_name, starting_volume, ending_volume, click_count, treats_count, raw_tags, notes, created_at
		FROM training_sessions
		WHERE pet_id = $1
		ORDER BY session_timestamp DESC
	`)).
		WithArgs("pet-123").
		WillReturnRows(sqlmock.NewRows(cols).
			AddRow("ts-1", "pet-123", now, "soundDesensitization", "Fireworks", 60, 60, "calm", "Fireworks", 0.3, 0.4, 5, 8, "", "", now).
			AddRow("ts-2", "pet-123", now.Add(-time.Hour), "departure", "Leave door", 30, 20, "alert", nil, nil, nil, nil, nil, "", "", now))

	sessions, err := repo.GetSessionsByPetID("pet-123")
	if err != nil {
		t.Fatalf("GetSessionsByPetID failed: %v", err)
	}
	if len(sessions) != 2 {
		t.Fatalf("Expected 2 sessions, got %d", len(sessions))
	}

	// First session has non-nil pointers
	if sessions[0].SoundTriggerName == nil || *sessions[0].SoundTriggerName != "Fireworks" {
		t.Errorf("Unexpected sound trigger name in session 0")
	}
	if sessions[0].ClickCount == nil || *sessions[0].ClickCount != 5 {
		t.Errorf("Unexpected click count in session 0")
	}

	// Second session has nil pointers
	if sessions[1].SoundTriggerName != nil {
		t.Errorf("Expected nil SoundTriggerName for session 1")
	}
	if sessions[1].ClickCount != nil {
		t.Errorf("Expected nil ClickCount for session 1")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unmet sqlmock expectations: %v", err)
	}
}
