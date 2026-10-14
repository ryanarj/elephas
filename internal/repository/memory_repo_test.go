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

func TestGetMemoriesByPet(t *testing.T) {
	cols := []string{
		"memory_id", "user_id", "pet_id", "type", "value", "status",
		"importance", "confidence", "source_conversation_id", "source_message_id",
		"expires_at", "created_at", "updated_at",
	}
	now := time.Now()

	t.Run("without optional filters", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := NewMemoryRepository(db)

		mock.ExpectQuery(regexp.QuoteMeta(`
			SELECT memory_id, user_id, pet_id, type, value, status, importance, confidence, source_conversation_id, source_message_id, expires_at, created_at, updated_at
			FROM memories
			WHERE pet_id = $1
			ORDER BY importance DESC, created_at DESC
		`)).
			WithArgs("pet-1").
			WillReturnRows(sqlmock.NewRows(cols).
				AddRow("mem-1", "usr-1", "pet-1", "BEHAVIOR", "Afraid of thunder", "ACTIVE", 0.9, 0.95, nil, nil, nil, now, now))

		list, err := repo.GetMemoriesByPet("pet-1", "", "")
		if err != nil {
			t.Fatalf("GetMemoriesByPet failed: %v", err)
		}
		if len(list) != 1 {
			t.Fatalf("Expected 1 memory, got %d", len(list))
		}
		if list[0].Value != "Afraid of thunder" {
			t.Errorf("Unexpected memory value: %s", list[0].Value)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})

	t.Run("with status and type filters", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := NewMemoryRepository(db)

		mock.ExpectQuery(regexp.QuoteMeta(`
			SELECT memory_id, user_id, pet_id, type, value, status, importance, confidence, source_conversation_id, source_message_id, expires_at, created_at, updated_at
			FROM memories
			WHERE pet_id = $1 AND status = $2 AND type = $3
			ORDER BY importance DESC, created_at DESC
		`)).
			WithArgs("pet-1", "ACTIVE", "GOAL").
			WillReturnRows(sqlmock.NewRows(cols).
				AddRow("mem-2", "usr-1", "pet-1", "GOAL", "Walk calmly on leash", "ACTIVE", 0.8, 0.9, "conv-1", "msg-1", now.Add(48*time.Hour), now, now))

		list, err := repo.GetMemoriesByPet("pet-1", "ACTIVE", "GOAL")
		if err != nil {
			t.Fatalf("GetMemoriesByPet failed: %v", err)
		}
		if len(list) != 1 {
			t.Fatalf("Expected 1 memory, got %d", len(list))
		}
		if list[0].SourceConversationID == nil || *list[0].SourceConversationID != "conv-1" {
			t.Errorf("Unexpected source conversation id: %v", list[0].SourceConversationID)
		}
		if list[0].ExpiresAt == nil {
			t.Errorf("Expected ExpiresAt to be set")
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})
}

func TestSaveMemory(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewMemoryRepository(db)
	now := time.Now()

	mem := &domain.Memory{
		MemoryID:   "mem-1",
		UserID:     "usr-1",
		PetID:      "pet-1",
		Type:       domain.MemoryBehavior,
		Value:      "Separation anxiety triggers around 10 minutes",
		Status:     domain.MemoryStatusActive,
		Importance: 0.85,
		Confidence: 0.90,
	}

	mock.ExpectQuery(regexp.QuoteMeta(`
		INSERT INTO memories (
			memory_id, user_id, pet_id, type, value, status, importance, confidence, source_conversation_id, source_message_id, expires_at, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, NOW(), NOW())
		ON CONFLICT (memory_id) DO UPDATE SET
			value = EXCLUDED.value,
			status = EXCLUDED.status,
			importance = EXCLUDED.importance,
			confidence = EXCLUDED.confidence,
			updated_at = NOW()
		RETURNING created_at, updated_at
	`)).
		WithArgs(
			mem.MemoryID, mem.UserID, mem.PetID, mem.Type, mem.Value,
			mem.Status, mem.Importance, mem.Confidence, mem.SourceConversationID,
			mem.SourceMessageID, mem.ExpiresAt,
		).
		WillReturnRows(sqlmock.NewRows([]string{"created_at", "updated_at"}).AddRow(now, now))

	err = repo.SaveMemory(mem)
	if err != nil {
		t.Fatalf("SaveMemory failed: %v", err)
	}
	if mem.CreatedAt.IsZero() || mem.UpdatedAt.IsZero() {
		t.Errorf("Expected CreatedAt and UpdatedAt to be populated")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unmet sqlmock expectations: %v", err)
	}
}

func TestDeleteMemory(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewMemoryRepository(db)

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE memories SET status = 'ARCHIVED', updated_at = NOW() WHERE memory_id = $1`)).
		WithArgs("mem-1").
		WillReturnResult(sqlmock.NewResult(1, 1))

	err = repo.DeleteMemory("mem-1")
	if err != nil {
		t.Fatalf("DeleteMemory failed: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unmet sqlmock expectations: %v", err)
	}
}

func TestVectorSearch(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewMemoryRepository(db)
	cols := []string{"memory_id", "type", "value", "importance", "confidence", "similarity_score"}

	mock.ExpectQuery(regexp.QuoteMeta(`
		SELECT 
			memory_id,
			type,
			value,
			importance,
			confidence,
			(1 - (embedding <=> $1::vector)) AS similarity_score
		FROM memories
		WHERE user_id = $2
		  AND pet_id = $3
		  AND status = 'ACTIVE'
		  AND (expires_at IS NULL OR expires_at > NOW())
		ORDER BY embedding <=> $1::vector
		LIMIT $4
	`)).
		WithArgs("[0.1, 0.2, 0.3]", "usr-1", "pet-1", 5).
		WillReturnRows(sqlmock.NewRows(cols).
			AddRow("mem-1", "BEHAVIOR", "Sensitive to loud noises", 0.9, 0.95, 0.88).
			AddRow("mem-2", "PREFERENCE", "Loves freeze-dried liver", 0.7, 0.85, 0.75))

	results, err := repo.VectorSearch("usr-1", "pet-1", "[0.1, 0.2, 0.3]", 5)
	if err != nil {
		t.Fatalf("VectorSearch failed: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("Expected 2 results, got %d", len(results))
	}
	if results[0].MemoryID != "mem-1" || results[0].SimilarityScore != 0.88 {
		t.Errorf("Unexpected result 0: %+v", results[0])
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unmet sqlmock expectations: %v", err)
	}
}

func TestMemoryRepository_ContextCancellation(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewMemoryRepository(db)

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Canceled immediately

	_, err = repo.VectorSearchContext(ctx, "usr-1", "pet-1", "[0.1, 0.2, 0.3]", 5)
	if err == nil {
		t.Fatalf("Expected error on canceled context, got nil")
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Expected context.Canceled error, got: %v", err)
	}

	m := &domain.Memory{
		MemoryID: "mem-1",
		UserID:   "usr-1",
		PetID:    "pet-1",
		Type:     "BEHAVIOR",
		Value:    "Fear of vacuum",
	}
	err = repo.SaveMemoryContext(ctx, m)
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
