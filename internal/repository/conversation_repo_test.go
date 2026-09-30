package repository

import (
	"database/sql"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"elephas/internal/domain"
)

func TestCreateConversation(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewConversationRepository(db)
	now := time.Now()

	conv := &domain.Conversation{
		ConversationID: "conv-1",
		UserID:         "usr-1",
		PetID:          "pet-1",
		Title:          "Barking issues",
		Summary:        "Discussed barking",
	}

	mock.ExpectQuery(regexp.QuoteMeta(`
		INSERT INTO conversations (conversation_id, user_id, pet_id, title, summary, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, NOW(), NOW())
		RETURNING created_at, updated_at
	`)).
		WithArgs(conv.ConversationID, conv.UserID, conv.PetID, conv.Title, conv.Summary, domain.ConversationStatusActive).
		WillReturnRows(sqlmock.NewRows([]string{"created_at", "updated_at"}).AddRow(now, now))

	err = repo.CreateConversation(conv)
	if err != nil {
		t.Fatalf("CreateConversation failed: %v", err)
	}
	if conv.Status != domain.ConversationStatusActive {
		t.Errorf("Expected status ACTIVE, got %s", conv.Status)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unmet sqlmock expectations: %v", err)
	}
}

func TestGetConversationsByUser(t *testing.T) {
	cols := []string{"conversation_id", "user_id", "pet_id", "title", "summary", "status", "created_at", "updated_at"}
	now := time.Now()

	t.Run("with pet_id filter", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := NewConversationRepository(db)

		mock.ExpectQuery(regexp.QuoteMeta(`
			SELECT conversation_id, user_id, pet_id, title, summary, status, created_at, updated_at
			FROM conversations
			WHERE user_id = $1 AND pet_id = $2 AND status != 'DELETED'
			ORDER BY updated_at DESC
			LIMIT $3
		`)).
			WithArgs("usr-1", "pet-1", 10).
			WillReturnRows(sqlmock.NewRows(cols).
				AddRow("conv-1", "usr-1", "pet-1", "Plan 1", "Summary 1", "ACTIVE", now, now))

		list, err := repo.GetConversationsByUser("usr-1", "pet-1", 10)
		if err != nil {
			t.Fatalf("GetConversationsByUser failed: %v", err)
		}
		if len(list) != 1 {
			t.Fatalf("Expected 1 conversation, got %d", len(list))
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})

	t.Run("without pet_id filter", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := NewConversationRepository(db)

		mock.ExpectQuery(regexp.QuoteMeta(`
			SELECT conversation_id, user_id, pet_id, title, summary, status, created_at, updated_at
			FROM conversations
			WHERE user_id = $1 AND status != 'DELETED'
			ORDER BY updated_at DESC
			LIMIT $2
		`)).
			WithArgs("usr-1", 20).
			WillReturnRows(sqlmock.NewRows(cols).
				AddRow("conv-1", "usr-1", "pet-1", "Plan 1", "", "ACTIVE", now, now).
				AddRow("conv-2", "usr-1", "pet-2", "Plan 2", "", "ACTIVE", now, now))

		list, err := repo.GetConversationsByUser("usr-1", "", 20)
		if err != nil {
			t.Fatalf("GetConversationsByUser failed: %v", err)
		}
		if len(list) != 2 {
			t.Fatalf("Expected 2 conversations, got %d", len(list))
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})
}

func TestGetConversationByID(t *testing.T) {
	cols := []string{"conversation_id", "user_id", "pet_id", "title", "summary", "status", "created_at", "updated_at"}
	now := time.Now()

	t.Run("found", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := NewConversationRepository(db)

		mock.ExpectQuery(regexp.QuoteMeta(`
			SELECT conversation_id, user_id, pet_id, title, summary, status, created_at, updated_at
			FROM conversations
			WHERE conversation_id = $1
		`)).
			WithArgs("conv-1").
			WillReturnRows(sqlmock.NewRows(cols).
				AddRow("conv-1", "usr-1", "pet-1", "Title", "Summary", "ACTIVE", now, now))

		c, err := repo.GetConversationByID("conv-1")
		if err != nil {
			t.Fatalf("GetConversationByID failed: %v", err)
		}
		if c.ConversationID != "conv-1" {
			t.Errorf("Expected conv-1, got %s", c.ConversationID)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})

	t.Run("not found", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := NewConversationRepository(db)

		mock.ExpectQuery(regexp.QuoteMeta(`
			SELECT conversation_id, user_id, pet_id, title, summary, status, created_at, updated_at
			FROM conversations
			WHERE conversation_id = $1
		`)).
			WithArgs("conv-unknown").
			WillReturnError(sql.ErrNoRows)

		c, err := repo.GetConversationByID("conv-unknown")
		if err == nil {
			t.Fatalf("Expected error, got nil")
		}
		if err.Error() != "conversation not found" {
			t.Errorf("Expected 'conversation not found', got '%v'", err)
		}
		if c != nil {
			t.Errorf("Expected nil conversation, got %+v", c)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})
}

func TestDeleteConversation(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewConversationRepository(db)

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE conversations SET status = 'DELETED', updated_at = NOW() WHERE conversation_id = $1`)).
		WithArgs("conv-1").
		WillReturnResult(sqlmock.NewResult(1, 1))

	err = repo.DeleteConversation("conv-1")
	if err != nil {
		t.Fatalf("DeleteConversation failed: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unmet sqlmock expectations: %v", err)
	}
}

func TestInsertMessageTx(t *testing.T) {
	now := time.Now()

	t.Run("success", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := NewConversationRepository(db)

		msg := &domain.Message{
			MessageID:      "msg-1",
			ConversationID: "conv-1",
			UserID:         "usr-1",
			PetID:          "pet-1",
			Role:           domain.RoleUser,
			Content:        "Hello",
			TokenCount:     2,
		}

		mock.ExpectBegin()

		mock.ExpectQuery(regexp.QuoteMeta(`
			SELECT COALESCE(MAX(sequence_number) + 1, 1)
			FROM messages
			WHERE conversation_id = $1
		`)).
			WithArgs(msg.ConversationID).
			WillReturnRows(sqlmock.NewRows([]string{"seq"}).AddRow(1))

		mock.ExpectQuery(regexp.QuoteMeta(`
			INSERT INTO messages (
				message_id, conversation_id, user_id, pet_id, role, content, token_count, sequence_number, created_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
			RETURNING created_at
		`)).
			WithArgs(
				msg.MessageID, msg.ConversationID, msg.UserID, msg.PetID,
				msg.Role, msg.Content, msg.TokenCount, 1,
			).
			WillReturnRows(sqlmock.NewRows([]string{"created_at"}).AddRow(now))

		mock.ExpectExec(regexp.QuoteMeta(`UPDATE conversations SET updated_at = NOW() WHERE conversation_id = $1`)).
			WithArgs(msg.ConversationID).
			WillReturnResult(sqlmock.NewResult(1, 1))

		mock.ExpectCommit()

		err = repo.InsertMessageTx(msg)
		if err != nil {
			t.Fatalf("InsertMessageTx failed: %v", err)
		}
		if msg.SequenceNumber != 1 {
			t.Errorf("Expected SequenceNumber 1, got %d", msg.SequenceNumber)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})

	t.Run("rollback on insert failure", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := NewConversationRepository(db)

		msg := &domain.Message{
			MessageID:      "msg-err",
			ConversationID: "conv-1",
			UserID:         "usr-1",
			PetID:          "pet-1",
			Role:           domain.RoleUser,
			Content:        "Fail this",
		}

		mock.ExpectBegin()

		mock.ExpectQuery(regexp.QuoteMeta(`
			SELECT COALESCE(MAX(sequence_number) + 1, 1)
			FROM messages
			WHERE conversation_id = $1
		`)).
			WithArgs(msg.ConversationID).
			WillReturnRows(sqlmock.NewRows([]string{"seq"}).AddRow(2))

		mock.ExpectQuery(regexp.QuoteMeta(`
			INSERT INTO messages (
				message_id, conversation_id, user_id, pet_id, role, content, token_count, sequence_number, created_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
			RETURNING created_at
		`)).
			WithArgs(
				msg.MessageID, msg.ConversationID, msg.UserID, msg.PetID,
				msg.Role, msg.Content, msg.TokenCount, 2,
			).
			WillReturnError(errors.New("db insert failure"))

		mock.ExpectRollback()

		err = repo.InsertMessageTx(msg)
		if err == nil {
			t.Fatalf("Expected error, got nil")
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})
}

func TestGetMessagesByConversation(t *testing.T) {
	cols := []string{"message_id", "conversation_id", "user_id", "pet_id", "role", "content", "token_count", "sequence_number", "created_at"}
	now := time.Now()

	t.Run("without before_id", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := NewConversationRepository(db)

		mock.ExpectQuery(regexp.QuoteMeta(`
			SELECT message_id, conversation_id, user_id, pet_id, role, content, token_count, sequence_number, created_at
			FROM messages
			WHERE conversation_id = $1
			ORDER BY sequence_number DESC
			LIMIT $2
		`)).
			WithArgs("conv-1", 50).
			WillReturnRows(sqlmock.NewRows(cols).
				AddRow("msg-2", "conv-1", "usr-1", "pet-1", "assistant", "Sure", 2, 2, now).
				AddRow("msg-1", "conv-1", "usr-1", "pet-1", "user", "Hi", 1, 1, now))

		list, err := repo.GetMessagesByConversation("conv-1", 50, "")
		if err != nil {
			t.Fatalf("GetMessagesByConversation failed: %v", err)
		}
		if len(list) != 2 {
			t.Fatalf("Expected 2 messages, got %d", len(list))
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})

	t.Run("with before_id pagination", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := NewConversationRepository(db)

		mock.ExpectQuery(regexp.QuoteMeta(`
			SELECT message_id, conversation_id, user_id, pet_id, role, content, token_count, sequence_number, created_at
			FROM messages
			WHERE conversation_id = $1 AND sequence_number < (SELECT sequence_number FROM messages WHERE message_id = $2)
			ORDER BY sequence_number DESC
			LIMIT $3
		`)).
			WithArgs("conv-1", "msg-2", 10).
			WillReturnRows(sqlmock.NewRows(cols).
				AddRow("msg-1", "conv-1", "usr-1", "pet-1", "user", "Hi", 1, 1, now))

		list, err := repo.GetMessagesByConversation("conv-1", 10, "msg-2")
		if err != nil {
			t.Fatalf("GetMessagesByConversation failed: %v", err)
		}
		if len(list) != 1 {
			t.Fatalf("Expected 1 message, got %d", len(list))
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})
}
