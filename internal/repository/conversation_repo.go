package repository

import (
	"database/sql"
	"errors"
	"fmt"

	"elephas/internal/domain"
)

type ConversationRepository struct {
	db *sql.DB
}

func NewConversationRepository(db *sql.DB) *ConversationRepository {
	return &ConversationRepository{db: db}
}

func (r *ConversationRepository) CreateConversation(c *domain.Conversation) error {
	query := `
		INSERT INTO conversations (conversation_id, user_id, pet_id, title, summary, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, NOW(), NOW())
		RETURNING created_at, updated_at
	`
	if c.Status == "" {
		c.Status = domain.ConversationStatusActive
	}
	return r.db.QueryRow(
		query,
		c.ConversationID,
		c.UserID,
		c.PetID,
		c.Title,
		c.Summary,
		c.Status,
	).Scan(&c.CreatedAt, &c.UpdatedAt)
}

func (r *ConversationRepository) GetConversationsByUser(userID string, petID string, limit int) ([]domain.Conversation, error) {
	var query string
	var rows *sql.Rows
	var err error

	if petID != "" {
		query = `
			SELECT conversation_id, user_id, pet_id, title, summary, status, created_at, updated_at
			FROM conversations
			WHERE user_id = $1 AND pet_id = $2 AND status != 'DELETED'
			ORDER BY updated_at DESC
			LIMIT $3
		`
		rows, err = r.db.Query(query, userID, petID, limit)
	} else {
		query = `
			SELECT conversation_id, user_id, pet_id, title, summary, status, created_at, updated_at
			FROM conversations
			WHERE user_id = $1 AND status != 'DELETED'
			ORDER BY updated_at DESC
			LIMIT $2
		`
		rows, err = r.db.Query(query, userID, limit)
	}

	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []domain.Conversation
	for rows.Next() {
		var c domain.Conversation
		if err := rows.Scan(
			&c.ConversationID,
			&c.UserID,
			&c.PetID,
			&c.Title,
			&c.Summary,
			&c.Status,
			&c.CreatedAt,
			&c.UpdatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, c)
	}

	return list, nil
}

func (r *ConversationRepository) GetConversationByID(conversationID string) (*domain.Conversation, error) {
	query := `
		SELECT conversation_id, user_id, pet_id, title, summary, status, created_at, updated_at
		FROM conversations
		WHERE conversation_id = $1
	`
	var c domain.Conversation
	err := r.db.QueryRow(query, conversationID).Scan(
		&c.ConversationID,
		&c.UserID,
		&c.PetID,
		&c.Title,
		&c.Summary,
		&c.Status,
		&c.CreatedAt,
		&c.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("conversation not found")
		}
		return nil, err
	}
	return &c, nil
}

func (r *ConversationRepository) DeleteConversation(conversationID string) error {
	query := `UPDATE conversations SET status = 'DELETED', updated_at = NOW() WHERE conversation_id = $1`
	_, err := r.db.Exec(query, conversationID)
	return err
}

func (r *ConversationRepository) InsertMessageTx(msg *domain.Message) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	seqQuery := `
		SELECT COALESCE(MAX(sequence_number) + 1, 1)
		FROM messages
		WHERE conversation_id = $1
	`
	var seq int
	if err := tx.QueryRow(seqQuery, msg.ConversationID).Scan(&seq); err != nil {
		return err
	}
	msg.SequenceNumber = seq

	insertQuery := `
		INSERT INTO messages (
			message_id, conversation_id, user_id, pet_id, role, content, token_count, sequence_number, created_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NOW())
		RETURNING created_at
	`
	if err := tx.QueryRow(
		insertQuery,
		msg.MessageID,
		msg.ConversationID,
		msg.UserID,
		msg.PetID,
		msg.Role,
		msg.Content,
		msg.TokenCount,
		msg.SequenceNumber,
	).Scan(&msg.CreatedAt); err != nil {
		return err
	}

	updateConvQuery := `UPDATE conversations SET updated_at = NOW() WHERE conversation_id = $1`
	if _, err := tx.Exec(updateConvQuery, msg.ConversationID); err != nil {
		return err
	}

	return tx.Commit()
}

func (r *ConversationRepository) GetMessagesByConversation(conversationID string, limit int, beforeID string) ([]domain.Message, error) {
	var query string
	var rows *sql.Rows
	var err error

	if beforeID != "" {
		query = `
			SELECT message_id, conversation_id, user_id, pet_id, role, content, token_count, sequence_number, created_at
			FROM messages
			WHERE conversation_id = $1 AND sequence_number < (SELECT sequence_number FROM messages WHERE message_id = $2)
			ORDER BY sequence_number DESC
			LIMIT $3
		`
		rows, err = r.db.Query(query, conversationID, beforeID, limit)
	} else {
		query = `
			SELECT message_id, conversation_id, user_id, pet_id, role, content, token_count, sequence_number, created_at
			FROM messages
			WHERE conversation_id = $1
			ORDER BY sequence_number DESC
			LIMIT $2
		`
		rows, err = r.db.Query(query, conversationID, limit)
	}

	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []domain.Message
	for rows.Next() {
		var m domain.Message
		if err := rows.Scan(
			&m.MessageID,
			&m.ConversationID,
			&m.UserID,
			&m.PetID,
			&m.Role,
			&m.Content,
			&m.TokenCount,
			&m.SequenceNumber,
			&m.CreatedAt,
		); err != nil {
			return nil, err
		}
		list = append(list, m)
	}

	return list, nil
}
