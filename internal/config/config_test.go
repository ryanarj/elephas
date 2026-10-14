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
		os.Unsetenv("LOG_LEVEL")
		os.Unsetenv("LOG_FORMAT")
		os.Unsetenv("METRICS_USER")
		os.Unsetenv("METRICS_PASSWORD")
		os.Unsetenv("METRICS_PATH")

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
		if cfg.LogLevel != "info" {
			t.Errorf("Expected default LogLevel 'info', got '%s'", cfg.LogLevel)
		}
		if cfg.LogFormat != "text" {
			t.Errorf("Expected default LogFormat 'text', got '%s'", cfg.LogFormat)
		}
		if cfg.MetricsUser != "" {
			t.Errorf("Expected empty default MetricsUser, got '%s'", cfg.MetricsUser)
		}
		if cfg.MetricsPassword != "" {
			t.Errorf("Expected empty default MetricsPassword, got '%s'", cfg.MetricsPassword)
		}
		if cfg.MetricsPath != "/metrics" {
			t.Errorf("Expected default MetricsPath '/metrics', got '%s'", cfg.MetricsPath)
		}
		if cfg.DBMaxOpenConns != 10 {
			t.Errorf("Expected default DBMaxOpenConns 10, got %d", cfg.DBMaxOpenConns)
		}
		if cfg.DBMaxIdleConns != 5 {
			t.Errorf("Expected default DBMaxIdleConns 5, got %d", cfg.DBMaxIdleConns)
		}
	})

	t.Run("environment variable overrides", func(t *testing.T) {
		os.Setenv("PORT", "9090")
		os.Setenv("DATABASE_URL", "postgres://test:test@localhost:5432/test_db")
		os.Setenv("JWT_SECRET", "custom-secret")
		os.Setenv("LOG_LEVEL", "debug")
		os.Setenv("LOG_FORMAT", "json")
		os.Setenv("METRICS_USER", "grafana_user")
		os.Setenv("METRICS_PASSWORD", "grafana_pass")
		os.Setenv("METRICS_PATH", "/custom-metrics")
		os.Setenv("DB_MAX_OPEN_CONNS", "15")
		os.Setenv("DB_MAX_IDLE_CONNS", "8")
		defer func() {
			os.Unsetenv("PORT")
			os.Unsetenv("DATABASE_URL")
			os.Unsetenv("JWT_SECRET")
			os.Unsetenv("LOG_LEVEL")
			os.Unsetenv("LOG_FORMAT")
			os.Unsetenv("METRICS_USER")
			os.Unsetenv("METRICS_PASSWORD")
			os.Unsetenv("METRICS_PATH")
			os.Unsetenv("DB_MAX_OPEN_CONNS")
			os.Unsetenv("DB_MAX_IDLE_CONNS")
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
		if cfg.LogLevel != "debug" {
			t.Errorf("Expected LogLevel 'debug', got '%s'", cfg.LogLevel)
		}
		if cfg.LogFormat != "json" {
			t.Errorf("Expected LogFormat 'json', got '%s'", cfg.LogFormat)
		}
		if cfg.MetricsUser != "grafana_user" {
			t.Errorf("Expected MetricsUser 'grafana_user', got '%s'", cfg.MetricsUser)
		}
		if cfg.MetricsPassword != "grafana_pass" {
			t.Errorf("Expected MetricsPassword 'grafana_pass', got '%s'", cfg.MetricsPassword)
		}
		if cfg.MetricsPath != "/custom-metrics" {
			t.Errorf("Expected MetricsPath '/custom-metrics', got '%s'", cfg.MetricsPath)
		}
		if cfg.DBMaxOpenConns != 15 {
			t.Errorf("Expected DBMaxOpenConns 15, got %d", cfg.DBMaxOpenConns)
		}
		if cfg.DBMaxIdleConns != 8 {
			t.Errorf("Expected DBMaxIdleConns 8, got %d", cfg.DBMaxIdleConns)
		}
	})
}
