package database

import (
	"testing"
)

func TestConnect_InvalidDSN(t *testing.T) {
	// Attempt connection to a port that cannot connect
	invalidDSN := "postgres://invalid_user:invalid_pass@localhost:59999/non_existent_db?sslmode=disable&connect_timeout=1"
	db, err := Connect(invalidDSN)
	if err == nil {
		if db != nil {
			db.Close()
		}
		t.Fatalf("Expected connection to invalid DSN to fail, but it succeeded")
	}

	if db != nil {
		t.Errorf("Expected returned *sql.DB to be nil on error, got %v", db)
	}
}

func TestRunMigrations_Validation(t *testing.T) {
	// Nil db check
	err := RunMigrations(nil, "../../migrations")
	if err == nil {
		t.Fatalf("Expected error when db is nil, got nil")
	}

	// Invalid migrations directory check
	invalidDirErr := RunMigrations(nil, "non_existent_dir_12345")
	if invalidDirErr == nil {
		t.Fatalf("Expected error when db or dir is invalid, got nil")
	}
}
