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
