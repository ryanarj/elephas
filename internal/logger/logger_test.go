package logger

import (
	"context"
	"log/slog"
	"testing"
)

func TestInit(t *testing.T) {
	tests := []struct {
		name      string
		levelStr  string
		formatStr string
	}{
		{"default info text", "", ""},
		{"debug text", "debug", "text"},
		{"warn json", "warn", "json"},
		{"warning json", "warning", "json"},
		{"error text", "error", "text"},
		{"unknown level fallback", "invalid_level", "json"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := Init(tt.levelStr, tt.formatStr)
			if l == nil {
				t.Fatalf("Expected non-nil logger")
			}
		})
	}
}

func TestContextHelpers(t *testing.T) {
	ctx := context.Background()

	// Default when nothing in context
	defLogger := FromContext(ctx)
	if defLogger != slog.Default() {
		t.Errorf("Expected slog.Default() from empty context")
	}

	// Nil context check
	if FromContext(nil) != slog.Default() {
		t.Errorf("Expected slog.Default() from nil context")
	}

	// Custom logger in context
	customLogger := slog.Default().With("service", "test")
	ctx = WithContext(ctx, customLogger)
	if FromContext(ctx) != customLogger {
		t.Errorf("Expected custom logger from context")
	}

	// Request ID helpers
	if GetRequestID(nil) != "" {
		t.Errorf("Expected empty string from nil context")
	}
	if GetRequestID(context.Background()) != "" {
		t.Errorf("Expected empty string when no request ID set")
	}

	ctxWithReq := WithRequestID(ctx, "req-12345")
	if GetRequestID(ctxWithReq) != "req-12345" {
		t.Errorf("Expected 'req-12345', got '%s'", GetRequestID(ctxWithReq))
	}
}
