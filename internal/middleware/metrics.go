package middleware

import (
	"net/http"
	"strings"
	"time"

	"elephas/internal/metrics"
)

// metricsResponseWriter wraps http.ResponseWriter to track response status code and size.
type metricsResponseWriter struct {
	http.ResponseWriter
	statusCode   int
	bytesWritten int64
	wroteHeader  bool
}

func newMetricsResponseWriter(w http.ResponseWriter) *metricsResponseWriter {
	return &metricsResponseWriter{
		ResponseWriter: w,
		statusCode:     http.StatusOK,
	}
}

func (rw *metricsResponseWriter) WriteHeader(code int) {
	if !rw.wroteHeader {
		rw.statusCode = code
		rw.wroteHeader = true
		rw.ResponseWriter.WriteHeader(code)
	}
}

func (rw *metricsResponseWriter) Write(b []byte) (int, error) {
	if !rw.wroteHeader {
		rw.WriteHeader(http.StatusOK)
	}
	n, err := rw.ResponseWriter.Write(b)
	rw.bytesWritten += int64(n)
	return n, err
}

func (rw *metricsResponseWriter) Flush() {
	if f, ok := rw.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (rw *metricsResponseWriter) Unwrap() http.ResponseWriter {
	return rw.ResponseWriter
}

// NormalizeRoute extracts a normalized route pattern from an HTTP request.
// It uses Go 1.22+ r.Pattern to avoid high cardinality, falling back to "unmatched".
func NormalizeRoute(pattern string) string {
	if pattern == "" {
		return "unmatched"
	}
	// r.Pattern for Go 1.22+ contains method prefix if registered with one, e.g. "GET /v1/pets/{pet_id}"
	if idx := strings.Index(pattern, " "); idx != -1 {
		pattern = pattern[idx+1:]
	}
	return pattern
}

// MetricsMiddleware tracks HTTP request volume, latency, response size, and in-flight requests.
// Calls to /metrics (or any specified ignorePaths) are skipped to avoid skewing application metrics.
func MetricsMiddleware(m *metrics.Metrics, ignorePaths ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if m == nil {
				next.ServeHTTP(w, r)
				return
			}

			// Skip scraping endpoint to avoid polluting latency/RPS
			if r.URL.Path == "/metrics" {
				next.ServeHTTP(w, r)
				return
			}
			for _, ignored := range ignorePaths {
				if r.URL.Path == ignored {
					next.ServeHTTP(w, r)
					return
				}
			}

			m.RequestsInFlight.Inc()
			defer m.RequestsInFlight.Dec()

			start := time.Now()
			mrw := newMetricsResponseWriter(w)

			next.ServeHTTP(mrw, r)

			duration := time.Since(start)
			normPath := NormalizeRoute(r.Pattern)

			status := mrw.statusCode
			if status == 0 {
				status = http.StatusOK
			}

			m.RecordRequest(r.Method, normPath, status, duration, mrw.bytesWritten)
		})
	}
}
