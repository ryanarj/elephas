package middleware

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"elephas/internal/logger"
)

type flusherRecorder struct {
	*httptest.ResponseRecorder
	flushed bool
}

func (f *flusherRecorder) Flush() {
	f.flushed = true
}

func TestLoggingMiddleware_StatusCodesAndOutput(t *testing.T) {
	tests := []struct {
		name           string
		handlerStatus  int
		expectedLogged string
	}{
		{"info on 200", http.StatusOK, "HTTP request completed"},
		{"warn on 404", http.StatusNotFound, "HTTP request completed"},
		{"error on 500", http.StatusInternalServerError, "HTTP request completed"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			testLogger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

			mw := LoggingMiddleware(testLogger)
			handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.handlerStatus)
				_, _ = w.Write([]byte("response data"))
			}))

			req := httptest.NewRequest("GET", "/test/route", nil)
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != tt.handlerStatus {
				t.Errorf("Expected status %d, got %d", tt.handlerStatus, rec.Code)
			}

			output := buf.String()
			if !strings.Contains(output, tt.expectedLogged) {
				t.Errorf("Expected log to contain '%s', got '%s'", tt.expectedLogged, output)
			}
			if !strings.Contains(output, "path=/test/route") {
				t.Errorf("Expected log to contain 'path=/test/route', got '%s'", output)
			}
		})
	}
}

func TestLoggingMiddleware_FlusherSupport(t *testing.T) {
	rec := &flusherRecorder{ResponseRecorder: httptest.NewRecorder()}

	var buf bytes.Buffer
	testLogger := slog.New(slog.NewTextHandler(&buf, nil))
	mw := LoggingMiddleware(testLogger)

	var wasFlushed bool
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Fatalf("ResponseWriter wrapper does not implement http.Flusher")
		}
		flusher.Flush()
		wasFlushed = true
	}))

	req := httptest.NewRequest("GET", "/stream", nil)
	handler.ServeHTTP(rec, req)

	if !wasFlushed {
		t.Errorf("Expected handler to flush")
	}
	if !rec.flushed {
		t.Errorf("Expected underlying recorder to receive Flush call")
	}
}

func TestLoggingMiddleware_ContextLoggerWithRequestID(t *testing.T) {
	var buf bytes.Buffer
	testLogger := slog.New(slog.NewTextHandler(&buf, nil))
	mw := LoggingMiddleware(testLogger)

	var ctxLoggerHasReqID bool
	handler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		l := logger.FromContext(r.Context())
		l.Info("internal handler log")
		ctxLoggerHasReqID = true
	}))

	req := httptest.NewRequest("GET", "/test", nil)
	ctx := logger.WithRequestID(context.Background(), "req-abc-999")
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if !ctxLoggerHasReqID {
		t.Fatalf("Expected handler execution")
	}

	logStr := buf.String()
	if !strings.Contains(logStr, "request_id=req-abc-999") {
		t.Errorf("Expected logs to include request_id=req-abc-999, got: %s", logStr)
	}
}

func TestResponseWriter_ImplicitStatusOK(t *testing.T) {
	rec := httptest.NewRecorder()
	rw := newResponseWriter(rec)

	n, err := rw.Write([]byte("hello"))
	if err != nil {
		t.Fatalf("Unexpected write error: %v", err)
	}
	if n != 5 {
		t.Errorf("Expected 5 bytes written, got %d", n)
	}
	if rw.statusCode != http.StatusOK {
		t.Errorf("Expected status 200 for implicit write, got %d", rw.statusCode)
	}
	if rw.bytesWritten != 5 {
		t.Errorf("Expected 5 bytes tracked, got %d", rw.bytesWritten)
	}
	if rw.Unwrap() != rec {
		t.Errorf("Expected Unwrap() to return underlying recorder")
	}
}
