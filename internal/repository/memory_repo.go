package repository

import (
	"context"
	"database/sql"
	"fmt"

	"elephas/internal/domain"
)

type MemoryRepository struct {
	db *sql.DB
}

func NewMemoryRepository(db *sql.DB) *MemoryRepository {
	return &MemoryRepository{db: db}
}

func (r *MemoryRepository) GetMemoriesByPet(petID string, status string, memoryType string) ([]domain.Memory, error) {
	return r.GetMemoriesByPetContext(context.Background(), petID, status, memoryType)
}

func (r *MemoryRepository) GetMemoriesByPetContext(ctx context.Context, petID string, status string, memoryType string) ([]domain.Memory, error) {
	query := `
		SELECT memory_id, user_id, pet_id, type, value, status, importance, confidence, source_conversation_id, source_message_id, expires_at, created_at, updated_at
		FROM memories
		WHERE pet_id = $1
	`
	args := []interface{}{petID}
	argID := 2

	if status != "" {
		query += fmt.Sprintf(" AND status = $%d", argID)
		args = append(args, status)
		argID++
	}
	if memoryType != "" {
		query += fmt.Sprintf(" AND type = $%d", argID)
		args = append(args, memoryType)
		argID++
	}

	query += " ORDER BY importance DESC, created_at DESC"

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []domain.Memory
	for rows.Next() {
		var m domain.Memory
		var sourceConv, sourceMsg sql.NullString
		var expiresAt sql.NullTime

		if err := rows.Scan(
			&m.MemoryID,
			&m.UserID,
			&m.PetID,
			&m.Type,
			&m.Value,
			&m.Status,
			&m.Importance,
			&m.Confidence,
			&sourceConv,
			&sourceMsg,
			&expiresAt,
			&m.CreatedAt,
			&m.UpdatedAt,
		); err != nil {
			return nil, err
		}

		if sourceConv.Valid {
			m.SourceConversationID = &sourceConv.String
		}
		if sourceMsg.Valid {
			m.SourceMessageID = &sourceMsg.String
		}
		if expiresAt.Valid {
			m.ExpiresAt = &expiresAt.Time
		}

		list = append(list, m)
	}

	return list, nil
}

func (r *MemoryRepository) SaveMemory(m *domain.Memory) error {
	return r.SaveMemoryContext(context.Background(), m)
}

func (r *MemoryRepository) SaveMemoryContext(ctx context.Context, m *domain.Memory) error {
	query := `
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
	`

	return r.db.QueryRowContext(
		ctx,
		query,
		m.MemoryID,
		m.UserID,
		m.PetID,
		m.Type,
		m.Value,
		m.Status,
		m.Importance,
		m.Confidence,
		m.SourceConversationID,
		m.SourceMessageID,
		m.ExpiresAt,
	).Scan(&m.CreatedAt, &m.UpdatedAt)
}

func (r *MemoryRepository) DeleteMemory(memoryID string) error {
	return r.DeleteMemoryContext(context.Background(), memoryID)
}

func (r *MemoryRepository) DeleteMemoryContext(ctx context.Context, memoryID string) error {
	query := `UPDATE memories SET status = 'ARCHIVED', updated_at = NOW() WHERE memory_id = $1`
	_, err := r.db.ExecContext(ctx, query, memoryID)
	return err
}

type VectorSearchResult struct {
	MemoryID        string  `json:"memory_id"`
	Type            string  `json:"type"`
	Value           string  `json:"value"`
	Importance      float64 `json:"importance"`
	Confidence      float64 `json:"confidence"`
	SimilarityScore float64 `json:"similarity_score"`
}

func (r *MemoryRepository) VectorSearch(userID string, petID string, embeddingStr string, topK int) ([]VectorSearchResult, error) {
	return r.VectorSearchContext(context.Background(), userID, petID, embeddingStr, topK)
}

func (r *MemoryRepository) VectorSearchContext(ctx context.Context, userID string, petID string, embeddingStr string, topK int) ([]VectorSearchResult, error) {
	query := `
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
	`

	rows, err := r.db.QueryContext(ctx, query, embeddingStr, userID, petID, topK)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []VectorSearchResult
	for rows.Next() {
		var res VectorSearchResult
		if err := rows.Scan(
			&res.MemoryID,
			&res.Type,
			&res.Value,
			&res.Importance,
			&res.Confidence,
			&res.SimilarityScore,
		); err != nil {
			return nil, err
		}
		results = append(results, res)
	}

	return results, nil
}
