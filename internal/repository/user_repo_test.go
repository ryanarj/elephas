package repository

import (
	"context"
	"testing"
	"time"

	"elephas/internal/domain"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestUserRepository_UpsertUser(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewUserRepository(db)
	user := &domain.User{
		UserID:        "usr_upsert_123",
		Email:         "upsert@example.com",
		DisplayName:   "Elena Woods",
		AuthProvider:  "apple",
		EmailVerified: true,
		IsActive:      true,
	}

	mock.ExpectExec("INSERT INTO users").
		WithArgs(
			user.UserID,
			user.Email,
			user.DisplayName,
			user.AuthProvider,
			user.EmailVerified,
			user.IsActive,
		).
		WillReturnResult(sqlmock.NewResult(1, 1))

	err = repo.UpsertUser(context.Background(), user)
	if err != nil {
		t.Fatalf("Expected UpsertUser to succeed, got: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unfulfilled expectations: %v", err)
	}
}

func TestUserRepository_GetUserByID(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewUserRepository(db)
	userID := "usr_fetch_456"

	rows := sqlmock.NewRows([]string{
		"user_id", "email", "display_name", "auth_provider", "email_verified", "is_active", "handler_experience", "created_at", "updated_at",
	}).AddRow(
		userID, "fetch@example.com", "David Kim", "google", true, true, "intermediate", time.Now(), time.Now(),
	)

	mock.ExpectQuery("SELECT user_id, email, display_name").
		WithArgs(userID).
		WillReturnRows(rows)

	user, err := repo.GetUserByID(context.Background(), userID)
	if err != nil {
		t.Fatalf("Expected user to be found, got: %v", err)
	}

	if user.UserID != userID || user.DisplayName != "David Kim" || user.HandlerExperience != domain.HandlerIntermediate {
		t.Errorf("Unexpected user fields: %+v", user)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unfulfilled expectations: %v", err)
	}
}

func TestUserRepository_UpdateUserProfile(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewUserRepository(db)
	userID := "usr_update_profile"
	newName := "Updated Name"
	newExp := domain.HandlerProfessional

	mock.ExpectExec("UPDATE users SET").
		WithArgs(&newName, string(newExp), userID).
		WillReturnResult(sqlmock.NewResult(1, 1))

	rows := sqlmock.NewRows([]string{
		"user_id", "email", "display_name", "auth_provider", "email_verified", "is_active", "handler_experience", "created_at", "updated_at",
	}).AddRow(
		userID, "update@example.com", newName, "apple", true, true, string(newExp), time.Now(), time.Now(),
	)

	mock.ExpectQuery("SELECT user_id, email, display_name").
		WithArgs(userID).
		WillReturnRows(rows)

	updatedUser, err := repo.UpdateUserProfile(context.Background(), userID, &newName, &newExp)
	if err != nil {
		t.Fatalf("UpdateUserProfile failed: %v", err)
	}

	if updatedUser.DisplayName != newName || updatedUser.HandlerExperience != domain.HandlerProfessional {
		t.Errorf("Unexpected user fields after update: %+v", updatedUser)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unfulfilled expectations: %v", err)
	}
}

func TestUserRepository_SetUserActive(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewUserRepository(db)
	userID := "usr_active_789"

	mock.ExpectExec("UPDATE users SET is_active =").
		WithArgs(false, userID).
		WillReturnResult(sqlmock.NewResult(1, 1))

	err = repo.SetUserActive(context.Background(), userID, false)
	if err != nil {
		t.Fatalf("SetUserActive failed: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unfulfilled expectations: %v", err)
	}
}

func TestUserRepository_DeleteUser(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewUserRepository(db)
	userID := "usr_del_000"

	mock.ExpectExec("DELETE FROM users WHERE user_id =").
		WithArgs(userID).
		WillReturnResult(sqlmock.NewResult(1, 1))

	err = repo.DeleteUser(context.Background(), userID)
	if err != nil {
		t.Fatalf("DeleteUser failed: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unfulfilled expectations: %v", err)
	}
}
