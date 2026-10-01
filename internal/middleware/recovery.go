package middleware

import (
	"encoding/json"
	"fmt"
	"net/http"
	"runtime/debug"

	"elephas/internal/logger"
	"elephas/internal/metrics"
)

// RecoveryMiddleware catches any panics in downstream handlers, logs them with stack traces,
// and returns a clean 500 Internal Server Error JSON response.
func RecoveryMiddleware(next http.Handler) http.Handler {
	return RecoveryMiddlewareWithMetrics(nil)(next)
}

// RecoveryMiddlewareWithMetrics catches any panics in downstream handlers, records an
// elephas_http_panics_total metric, logs the panic, and returns a 500 Internal Server Error JSON response.
func RecoveryMiddlewareWithMetrics(m *metrics.Metrics) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					if m != nil {
						normPath := NormalizeRoute(r.Pattern)
						if normPath == "unmatched" && r.URL.Path != "" {
							normPath = r.URL.Path
						}
						m.RecordPanic(r.Method, normPath)
					}

					l := logger.FromContext(r.Context())
					stack := string(debug.Stack())

					l.Error("Unhandled panic recovered",
						"panic", fmt.Sprintf("%v", rec),
						"request_id", logger.GetRequestID(r.Context()),
						"path", r.URL.Path,
						"method", r.Method,
						"stack", stack,
					)

					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusInternalServerError)
					_ = json.NewEncoder(w).Encode(map[string]string{
						"error": "Internal server error",
					})
				}
			}()

			next.ServeHTTP(w, r)
		})
	}
}

