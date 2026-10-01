package middleware

import (
	"log/slog"
	"net/http"
	"time"

	"elephas/internal/logger"
)

// responseWriter wraps http.ResponseWriter to capture the status code and written byte count.
type responseWriter struct {
	http.ResponseWriter
	statusCode   int
	bytesWritten int64
	wroteHeader  bool
}

func newResponseWriter(w http.ResponseWriter) *responseWriter {
	return &responseWriter{
		ResponseWriter: w,
		statusCode:     http.StatusOK,
	}
}

func (rw *responseWriter) WriteHeader(code int) {
	if !rw.wroteHeader {
		rw.statusCode = code
		rw.wroteHeader = true
		rw.ResponseWriter.WriteHeader(code)
	}
}

func (rw *responseWriter) Write(b []byte) (int, error) {
	if !rw.wroteHeader {
		rw.WriteHeader(http.StatusOK)
	}
	n, err := rw.ResponseWriter.Write(b)
	rw.bytesWritten += int64(n)
	return n, err
}

// Flush implements http.Flusher to support streaming responses (e.g. SSE).
func (rw *responseWriter) Flush() {
	if f, ok := rw.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap returns the underlying ResponseWriter.
func (rw *responseWriter) Unwrap() http.ResponseWriter {
	return rw.ResponseWriter
}

// LoggingMiddleware logs incoming HTTP requests and response latency, status, and size.
// It also enriches the request context with a logger pre-populated with request_id.
func LoggingMiddleware(baseLogger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()

			reqID := logger.GetRequestID(r.Context())
			reqLogger := baseLogger
			if reqLogger == nil {
				reqLogger = slog.Default()
			}
			if reqID != "" {
				reqLogger = reqLogger.With("request_id", reqID)
			}

			// Attach request logger to context
			ctx := logger.WithContext(r.Context(), reqLogger)
			r = r.WithContext(ctx)

			rw := newResponseWriter(w)

			// Process request
			next.ServeHTTP(rw, r)

			duration := time.Since(start)
			durationMs := float64(duration.Microseconds()) / 1000.0

			userID := GetUserID(r)

			attrs := []any{
				"method", r.Method,
				"path", r.URL.Path,
				"status", rw.statusCode,
				"duration_ms", durationMs,
				"bytes", rw.bytesWritten,
				"remote_ip", r.RemoteAddr,
				"user_agent", r.UserAgent(),
			}

			if userID != "" {
				attrs = append(attrs, "user_id", userID)
			}

			msg := "HTTP request completed"
			switch {
			case rw.statusCode >= 500:
				reqLogger.ErrorContext(ctx, msg, attrs...)
			case rw.statusCode >= 400:
				reqLogger.WarnContext(ctx, msg, attrs...)
			default:
				reqLogger.InfoContext(ctx, msg, attrs...)
			}
		})
	}
}
