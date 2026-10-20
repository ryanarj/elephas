package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"elephas/internal/domain"
)

// UserRepository handles persistence for users and synchronization with external identity providers.
type UserRepository struct {
	db *sql.DB
}

// NewUserRepository creates a new UserRepository instance.
func NewUserRepository(db *sql.DB) *UserRepository {
	return &UserRepository{db: db}
}

// UpsertUser idempotently creates or updates a user profile.
// Used by JIT synchronization from auth tokens and external IdP webhooks.
func (r *UserRepository) UpsertUser(ctx context.Context, user *domain.User) error {
	if r.db == nil {
		return fmt.Errorf("database handle is nil")
	}
	if user == nil || user.UserID == "" {
		return errors.New("cannot upsert user with empty user_id")
	}

	if user.AuthProvider == "" {
		user.AuthProvider = "local"
	}

	query := `
		INSERT INTO users (
			user_id, email, display_name, auth_provider, email_verified, is_active, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, NOW(), NOW())
		ON CONFLICT (user_id) DO UPDATE SET
			email = EXCLUDED.email,
			display_name = CASE 
				WHEN EXCLUDED.display_name != '' THEN EXCLUDED.display_name 
				ELSE users.display_name 
			END,
			auth_provider = EXCLUDED.auth_provider,
			email_verified = EXCLUDED.email_verified,
			is_active = EXCLUDED.is_active,
			updated_at = NOW()
	`

	_, err := r.db.ExecContext(ctx, query,
		user.UserID,
		user.Email,
		user.DisplayName,
		user.AuthProvider,
		user.EmailVerified,
		user.IsActive,
	)
	return err
}

// GetUserByID fetches a user by their unique UserID.
func (r *UserRepository) GetUserByID(ctx context.Context, userID string) (*domain.User, error) {
	if r.db == nil {
		return nil, fmt.Errorf("database handle is nil")
	}

	query := `
		SELECT user_id, email, display_name, auth_provider, email_verified, is_active, handler_experience, created_at, updated_at
		FROM users
		WHERE user_id = $1
	`

	var u domain.User
	var displayName, handlerExp sql.NullString
	err := r.db.QueryRowContext(ctx, query, userID).Scan(
		&u.UserID,
		&u.Email,
		&displayName,
		&u.AuthProvider,
		&u.EmailVerified,
		&u.IsActive,
		&handlerExp,
		&u.CreatedAt,
		&u.UpdatedAt,
	)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.New("user not found")
		}
		return nil, err
	}

	if displayName.Valid {
		u.DisplayName = displayName.String
	}
	if handlerExp.Valid {
		u.HandlerExperience = domain.HandlerExperience(handlerExp.String)
	}

	return &u, nil
}

// UpdateUserProfile updates display_name and/or handler_experience for a user.
func (r *UserRepository) UpdateUserProfile(ctx context.Context, userID string, displayName *string, handlerExp *domain.HandlerExperience) (*domain.User, error) {
	if r.db == nil {
		return nil, fmt.Errorf("database handle is nil")
	}

	query := `
		UPDATE users
		SET display_name = COALESCE($1, display_name),
		    handler_experience = COALESCE($2, handler_experience),
		    updated_at = NOW()
		WHERE user_id = $3
	`

	var expVal interface{}
	if handlerExp != nil {
		expVal = string(*handlerExp)
	}

	res, err := r.db.ExecContext(ctx, query, displayName, expVal, userID)
	if err != nil {
		return nil, err
	}

	rows, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if rows == 0 {
		return nil, errors.New("user not found")
	}

	return r.GetUserByID(ctx, userID)
}

// GetUserTimezone returns the user's configured IANA timezone, defaulting to "UTC".
func (r *UserRepository) GetUserTimezone(ctx context.Context, userID string) (string, error) {
	if r.db == nil {
		return "UTC", fmt.Errorf("database handle is nil")
	}
	var tz sql.NullString
	err := r.db.QueryRowContext(ctx, "SELECT timezone FROM users WHERE user_id = $1", userID).Scan(&tz)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "UTC", nil
		}
		return "UTC", err
	}
	if tz.Valid && tz.String != "" {
		return tz.String, nil
	}
	return "UTC", nil
}

// UpdateUserTimezone updates the IANA timezone for a user.
func (r *UserRepository) UpdateUserTimezone(ctx context.Context, userID, timezone string) error {
	if r.db == nil {
		return fmt.Errorf("database handle is nil")
	}
	_, err := r.db.ExecContext(ctx, "UPDATE users SET timezone = $1, updated_at = NOW() WHERE user_id = $2", timezone, userID)
	return err
}

// GetUserByAppAccountToken retrieves a user by their App Store app_account_token UUID.
func (r *UserRepository) GetUserByAppAccountToken(ctx context.Context, token string) (*domain.User, error) {
	if r.db == nil {
		return nil, fmt.Errorf("database handle is nil")
	}
	query := `
		SELECT user_id, email, display_name, auth_provider, email_verified, is_active, handler_experience, app_account_token::text, timezone, created_at, updated_at
		FROM users
		WHERE app_account_token = $1
	`
	var u domain.User
	var displayName, handlerExp, appToken, tz sql.NullString
	err := r.db.QueryRowContext(ctx, query, token).Scan(
		&u.UserID,
		&u.Email,
		&displayName,
		&u.AuthProvider,
		&u.EmailVerified,
		&u.IsActive,
		&handlerExp,
		&appToken,
		&tz,
		&u.CreatedAt,
		&u.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errors.New("user not found")
		}
		return nil, err
	}
	if displayName.Valid {
		u.DisplayName = displayName.String
	}
	if handlerExp.Valid {
		u.HandlerExperience = domain.HandlerExperience(handlerExp.String)
	}
	if appToken.Valid {
		u.AppAccountToken = appToken.String
	}
	if tz.Valid {
		u.Timezone = tz.String
	}
	return &u, nil
}

// GetUserAppAccountToken returns the app_account_token UUID string for a user.
func (r *UserRepository) GetUserAppAccountToken(ctx context.Context, userID string) (string, error) {
	if r.db == nil {
		return "", fmt.Errorf("database handle is nil")
	}
	var token sql.NullString
	err := r.db.QueryRowContext(ctx, "SELECT app_account_token::text FROM users WHERE user_id = $1", userID).Scan(&token)
	if err != nil {
		return "", err
	}
	if token.Valid {
		return token.String, nil
	}
	return "", nil
}

// SetUserActive updates the active status of a user (e.g. on deactivation or reactivation).
func (r *UserRepository) SetUserActive(ctx context.Context, userID string, active bool) error {
	if r.db == nil {
		return fmt.Errorf("database handle is nil")
	}

	query := `
		UPDATE users
		SET is_active = $1, updated_at = NOW()
		WHERE user_id = $2
	`
	res, err := r.db.ExecContext(ctx, query, active, userID)
	if err != nil {
		return err
	}

	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return errors.New("user not found")
	}

	return nil
}

// DeleteUser deletes a user and cascades deletion to pets, conversations, and records.
func (r *UserRepository) DeleteUser(ctx context.Context, userID string) error {
	if r.db == nil {
		return fmt.Errorf("database handle is nil")
	}

	query := `DELETE FROM users WHERE user_id = $1`
	_, err := r.db.ExecContext(ctx, query, userID)
	return err
}
