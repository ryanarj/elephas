package handler

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"elephas/internal/domain"
	"elephas/internal/repository"
)

func setupConversationHandler(db *sql.DB) (*ConversationHandler, *http.ServeMux) {
	convRepo := repository.NewConversationRepository(db)
	memoryRepo := repository.NewMemoryRepository(db)
	h := NewConversationHandler(convRepo, memoryRepo)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/conversations", h.CreateConversation)
	mux.HandleFunc("GET /v1/conversations", h.ListConversations)
	mux.HandleFunc("DELETE /v1/conversations/{conversation_id}", h.DeleteConversation)
	mux.HandleFunc("GET /v1/conversations/{conversation_id}/messages", h.GetMessages)
	mux.HandleFunc("POST /v1/conversations/{conversation_id}/messages", h.PostMessageStream)
	mux.HandleFunc("POST /v1/conversations/{conversation_id}/attachments", h.GenerateAttachmentURL)

	return h, mux
}

func TestCreateConversation(t *testing.T) {
	t.Run("success 201", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		_, mux := setupConversationHandler(db)
		now := time.Now()

		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO conversations`)).
			WithArgs(sqlmock.AnyArg(), "usr_99XBYZ000000000000000000", "pet-1", "Barking Advice", "", domain.ConversationStatusActive).
			WillReturnRows(sqlmock.NewRows([]string{"created_at", "updated_at"}).AddRow(now, now))

		body := `{"pet_id": "pet-1", "title": "Barking Advice"}`
		req := httptest.NewRequest("POST", "/v1/conversations", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("Expected status 201, got %d", rec.Code)
		}

		var conv domain.Conversation
		if err := json.NewDecoder(rec.Body).Decode(&conv); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}
		if conv.PetID != "pet-1" || conv.Title != "Barking Advice" {
			t.Errorf("Unexpected conversation: %+v", conv)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})

	t.Run("missing pet_id validation 400", func(t *testing.T) {
		db, _, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		_, mux := setupConversationHandler(db)

		body := `{"title": "No pet ID"}`
		req := httptest.NewRequest("POST", "/v1/conversations", bytes.NewBufferString(body))
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("Expected status 400, got %d", rec.Code)
		}
	})

	t.Run("invalid JSON body 400", func(t *testing.T) {
		db, _, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		_, mux := setupConversationHandler(db)

		req := httptest.NewRequest("POST", "/v1/conversations", bytes.NewBufferString("{invalid"))
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("Expected status 400, got %d", rec.Code)
		}
	})
}

func TestListConversations(t *testing.T) {
	cols := []string{"conversation_id", "user_id", "pet_id", "title", "summary", "status", "created_at", "updated_at"}
	now := time.Now()

	t.Run("query filters and has_more calculation", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		_, mux := setupConversationHandler(db)

		mock.ExpectQuery(regexp.QuoteMeta(`SELECT conversation_id, user_id, pet_id`)).
			WithArgs("usr_99XBYZ000000000000000000", "pet-1", 2).
			WillReturnRows(sqlmock.NewRows(cols).
				AddRow("conv-1", "usr_99XBYZ000000000000000000", "pet-1", "T1", "", "ACTIVE", now, now).
				AddRow("conv-2", "usr_99XBYZ000000000000000000", "pet-1", "T2", "", "ACTIVE", now, now))

		req := httptest.NewRequest("GET", "/v1/conversations?pet_id=pet-1&limit=2", nil)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", rec.Code)
		}

		var resp map[string]interface{}
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}

		if resp["has_more"] != true {
			t.Errorf("Expected has_more true when items == limit")
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})
}

func TestDeleteConversationHandler(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	_, mux := setupConversationHandler(db)

	mock.ExpectExec(regexp.QuoteMeta(`UPDATE conversations SET status = 'DELETED'`)).
		WithArgs("conv-123").
		WillReturnResult(sqlmock.NewResult(1, 1))

	req := httptest.NewRequest("DELETE", "/v1/conversations/conv-123", nil)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("Expected status 204, got %d", rec.Code)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unmet sqlmock expectations: %v", err)
	}
}

func TestGetMessages(t *testing.T) {
	cols := []string{"message_id", "conversation_id", "user_id", "pet_id", "role", "content", "token_count", "sequence_number", "created_at"}
	now := time.Now()

	t.Run("pagination with limit and before_id", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		_, mux := setupConversationHandler(db)

		mock.ExpectQuery(regexp.QuoteMeta(`SELECT message_id, conversation_id, user_id`)).
			WithArgs("conv-1", "msg-5", 10).
			WillReturnRows(sqlmock.NewRows(cols).
				AddRow("msg-4", "conv-1", "usr-1", "pet-1", "assistant", "Answer", 5, 4, now))

		req := httptest.NewRequest("GET", "/v1/conversations/conv-1/messages?limit=10&before_id=msg-5", nil)
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("Expected status 200, got %d", rec.Code)
		}

		var resp map[string]interface{}
		if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
			t.Fatalf("Failed to decode response: %v", err)
		}

		messages := resp["messages"].([]interface{})
		if len(messages) != 1 {
			t.Errorf("Expected 1 message, got %d", len(messages))
		}
		if resp["has_more"] != false {
			t.Errorf("Expected has_more false when len < limit")
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})
}

func TestPostMessageStream_SSE(t *testing.T) {
	convCols := []string{"conversation_id", "user_id", "pet_id", "title", "summary", "status", "created_at", "updated_at"}
	now := time.Now()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	_, mux := setupConversationHandler(db)

	// 1. GetConversationByID
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT conversation_id, user_id, pet_id`)).
		WithArgs("conv-1").
		WillReturnRows(sqlmock.NewRows(convCols).
			AddRow("conv-1", "usr_99XBYZ000000000000000000", "pet-1", "Title", "", "ACTIVE", now, now))

	// 2. Insert User Message Tx
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COALESCE(MAX(sequence_number) + 1, 1)`)).
		WithArgs("conv-1").
		WillReturnRows(sqlmock.NewRows([]string{"seq"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO messages`)).
		WithArgs(sqlmock.AnyArg(), "conv-1", "usr_99XBYZ000000000000000000", "pet-1", domain.RoleUser, "How do I train him?", sqlmock.AnyArg(), 1).
		WillReturnRows(sqlmock.NewRows([]string{"created_at"}).AddRow(now))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE conversations SET updated_at = NOW()`)).
		WithArgs("conv-1").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	// 3. Insert Assistant Message Tx
	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COALESCE(MAX(sequence_number) + 1, 1)`)).
		WithArgs("conv-1").
		WillReturnRows(sqlmock.NewRows([]string{"seq"}).AddRow(2))
	mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO messages`)).
		WithArgs(sqlmock.AnyArg(), "conv-1", "usr_99XBYZ000000000000000000", "pet-1", domain.RoleAssistant, sqlmock.AnyArg(), sqlmock.AnyArg(), 2).
		WillReturnRows(sqlmock.NewRows([]string{"created_at"}).AddRow(now))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE conversations SET updated_at = NOW()`)).
		WithArgs("conv-1").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	body := `{"content": "How do I train him?"}`
	req := httptest.NewRequest("POST", "/v1/conversations/conv-1/messages", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	// Validate SSE Headers
	contentType := rec.Header().Get("Content-Type")
	if contentType != "text/event-stream" {
		t.Errorf("Expected Content-Type 'text/event-stream', got '%s'", contentType)
	}
	cacheControl := rec.Header().Get("Cache-Control")
	if cacheControl != "no-cache" {
		t.Errorf("Expected Cache-Control 'no-cache', got '%s'", cacheControl)
	}
	accelBuffering := rec.Header().Get("X-Accel-Buffering")
	if accelBuffering != "no" {
		t.Errorf("Expected X-Accel-Buffering 'no', got '%s'", accelBuffering)
	}

	// Validate event frames
	bodyStr := rec.Body.String()
	if !strings.Contains(bodyStr, "event: message_start") {
		t.Errorf("Missing 'event: message_start' in SSE output")
	}
	if !strings.Contains(bodyStr, "event: content_block_delta") {
		t.Errorf("Missing 'event: content_block_delta' in SSE output")
	}
	if !strings.Contains(bodyStr, "event: message_stop") {
		t.Errorf("Missing 'event: message_stop' in SSE output")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unmet sqlmock expectations: %v", err)
	}
}

func TestPostMessageStream_SSE_ClientDisconnect(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	_, mux := setupConversationHandler(db)
	now := time.Now()

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT conversation_id, user_id, pet_id`)).
		WithArgs("conv-1").
		WillReturnRows(sqlmock.NewRows([]string{"conversation_id", "user_id", "pet_id", "title", "summary", "status", "created_at", "updated_at"}).
			AddRow("conv-1", "usr_99XBYZ000000000000000000", "pet-1", "Training", "", domain.ConversationStatusActive, now, now))

	mock.ExpectBegin()
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT COALESCE(MAX(sequence_number) + 1, 1)`)).
		WithArgs("conv-1").
		WillReturnRows(sqlmock.NewRows([]string{"seq"}).AddRow(1))
	mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO messages`)).
		WithArgs(sqlmock.AnyArg(), "conv-1", "usr_99XBYZ000000000000000000", "pet-1", domain.RoleUser, "How do I train him?", sqlmock.AnyArg(), 1).
		WillReturnRows(sqlmock.NewRows([]string{"created_at"}).AddRow(now))
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE conversations SET updated_at = NOW()`)).
		WithArgs("conv-1").
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	ctx, cancel := context.WithCancel(context.Background())
	body := `{"content": "How do I train him?"}`
	req := httptest.NewRequest("POST", "/v1/conversations/conv-1/messages", bytes.NewBufferString(body)).WithContext(ctx)
	rec := httptest.NewRecorder()

	// Cancel context immediately to simulate abrupt mobile client disconnect
	cancel()

	mux.ServeHTTP(rec, req)

	// Since context was canceled before/during deltas, message_stop should NOT have been reached
	bodyStr := rec.Body.String()
	if strings.Contains(bodyStr, "event: message_stop") {
		t.Errorf("Expected stream to abort before message_stop when client canceled")
	}
}

func TestGenerateAttachmentURL(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	_, mux := setupConversationHandler(db)

	body := `{
		"filename": "bark_sample.mp3",
		"mime_type": "audio/mpeg",
		"file_size_bytes": 1048576
	}`
	req := httptest.NewRequest("POST", "/v1/conversations/conv-1/attachments", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d", rec.Code)
	}

	var resp map[string]interface{}
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}

	if resp["attachment_id"] == nil || resp["attachment_id"] == "" {
		t.Errorf("Expected attachment_id in response")
	}
	if uploadURL, ok := resp["upload_url"].(string); !ok || !strings.Contains(uploadURL, "s3.amazonaws.com") {
		t.Errorf("Expected S3 presigned URL in upload_url, got %v", resp["upload_url"])
	}
	if expiresAt, ok := resp["expires_at"].(string); !ok || expiresAt == "" {
		t.Errorf("Expected expires_at in response")
	}
}
