package repository

import (
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"elephas/internal/domain"
)

func TestCreateIncident(t *testing.T) {
	t.Run("with explicit timestamp", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := NewIncidentRepository(db)
		ts := time.Date(2026, 9, 28, 14, 0, 0, 0, time.UTC)
		now := time.Now()
		dist := 5.5

		inc := &domain.TriggerIncident{
			PetID:                "pet-123",
			IncidentTimestamp:    ts,
			TriggerName:          "Doorbell",
			ReactionSeverity:     4,
			DistanceMeters:       &dist,
			RecoveryMinutes:      10,
			DeescalationStrategy: "Scatter feed",
			Notes:                "Barking at door",
		}

		mock.ExpectQuery(regexp.QuoteMeta(`
			INSERT INTO trigger_incidents (
				pet_id, incident_timestamp, trigger_name, reaction_severity, distance_meters, recovery_minutes, deescalation_strategy, notes, created_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
			RETURNING id, created_at
		`)).
			WithArgs(
				inc.PetID, inc.IncidentTimestamp, inc.TriggerName,
				inc.ReactionSeverity, inc.DistanceMeters, inc.RecoveryMinutes,
				inc.DeescalationStrategy, inc.Notes,
			).
			WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).
				AddRow("inc-uuid-1", now))

		err = repo.CreateIncident(inc)
		if err != nil {
			t.Fatalf("CreateIncident failed: %v", err)
		}
		if inc.ID != "inc-uuid-1" {
			t.Errorf("Expected inc.ID 'inc-uuid-1', got '%s'", inc.ID)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})

	t.Run("with zero timestamp (auto-defaults to time.Now())", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := NewIncidentRepository(db)
		now := time.Now()

		inc := &domain.TriggerIncident{
			PetID:            "pet-123",
			TriggerName:      "Vacuum",
			ReactionSeverity: 2,
			RecoveryMinutes:  3,
		}

		mock.ExpectQuery(regexp.QuoteMeta(`
			INSERT INTO trigger_incidents (
				pet_id, incident_timestamp, trigger_name, reaction_severity, distance_meters, recovery_minutes, deescalation_strategy, notes, created_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
			RETURNING id, created_at
		`)).
			WithArgs(
				inc.PetID, sqlmock.AnyArg(), inc.TriggerName,
				inc.ReactionSeverity, inc.DistanceMeters, inc.RecoveryMinutes,
				inc.DeescalationStrategy, inc.Notes,
			).
			WillReturnRows(sqlmock.NewRows([]string{"id", "created_at"}).
				AddRow("inc-uuid-2", now))

		err = repo.CreateIncident(inc)
		if err != nil {
			t.Fatalf("CreateIncident failed: %v", err)
		}
		if inc.IncidentTimestamp.IsZero() {
			t.Errorf("Expected IncidentTimestamp to be set")
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})
}

func TestGetIncidentCount(t *testing.T) {
	t.Run("with days > 0", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := NewIncidentRepository(db)

		mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM trigger_incidents WHERE pet_id = $1 AND incident_timestamp >= $2`)).
			WithArgs("pet-123", sqlmock.AnyArg()).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(5))

		count, err := repo.GetIncidentCount("pet-123", 7)
		if err != nil {
			t.Fatalf("GetIncidentCount failed: %v", err)
		}
		if count != 5 {
			t.Errorf("Expected count 5, got %d", count)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})

	t.Run("with days = 0", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := NewIncidentRepository(db)

		mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM trigger_incidents WHERE pet_id = $1`)).
			WithArgs("pet-123").
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(12))

		count, err := repo.GetIncidentCount("pet-123", 0)
		if err != nil {
			t.Fatalf("GetIncidentCount failed: %v", err)
		}
		if count != 12 {
			t.Errorf("Expected count 12, got %d", count)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})
}

func TestGetTopTriggers(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewIncidentRepository(db)

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COUNT(*) FROM trigger_incidents WHERE pet_id = $1`)).
		WithArgs("pet-123").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(8))

	cols := []string{"trigger_name", "category", "incident_count", "avg_reaction_severity", "avg_recovery_minutes"}
	mock.ExpectQuery(regexp.QuoteMeta(`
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
	`)).
		WithArgs("pet-123").
		WillReturnRows(sqlmock.NewRows(cols).
			AddRow("Doorbell", "Auditory", 5, 3.8, 12.0).
			AddRow("Strangers", "Visual", 3, 2.5, 6.0))

	items, total, err := repo.GetTopTriggers("pet-123")
	if err != nil {
		t.Fatalf("GetTopTriggers failed: %v", err)
	}
	if total != 8 {
		t.Errorf("Expected total 8, got %d", total)
	}
	if len(items) != 2 {
		t.Fatalf("Expected 2 items, got %d", len(items))
	}
	if items[0].TriggerName != "Doorbell" || items[0].IncidentCount != 5 || items[0].AvgReactionSeverity != 3.8 {
		t.Errorf("Unexpected top item: %+v", items[0])
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unmet sqlmock expectations: %v", err)
	}
}
