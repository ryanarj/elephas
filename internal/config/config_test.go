package config

import (
	"os"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	t.Run("default configuration", func(t *testing.T) {
		os.Unsetenv("PORT")
		os.Unsetenv("DATABASE_URL")
		os.Unsetenv("JWT_SECRET")

		cfg := LoadConfig()
		if cfg.Port != "8080" {
			t.Errorf("Expected default Port '8080', got '%s'", cfg.Port)
		}
		if cfg.JWTSecret != "super-secret-dev-key" {
			t.Errorf("Expected default JWTSecret, got '%s'", cfg.JWTSecret)
		}
		if cfg.DatabaseURL == "" {
			t.Errorf("Expected default DatabaseURL, got empty")
		}
	})

	t.Run("environment variable overrides", func(t *testing.T) {
		os.Setenv("PORT", "9090")
		os.Setenv("DATABASE_URL", "postgres://test:test@localhost:5432/test_db")
		os.Setenv("JWT_SECRET", "custom-secret")
		defer func() {
			os.Unsetenv("PORT")
			os.Unsetenv("DATABASE_URL")
			os.Unsetenv("JWT_SECRET")
		}()

		cfg := LoadConfig()
		if cfg.Port != "9090" {
			t.Errorf("Expected Port '9090', got '%s'", cfg.Port)
		}
		if cfg.DatabaseURL != "postgres://test:test@localhost:5432/test_db" {
			t.Errorf("Expected overridden DatabaseURL, got '%s'", cfg.DatabaseURL)
		}
		if cfg.JWTSecret != "custom-secret" {
			t.Errorf("Expected JWTSecret 'custom-secret', got '%s'", cfg.JWTSecret)
		}
	})
}
