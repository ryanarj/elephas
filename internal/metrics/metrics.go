package metrics

import (
	"crypto/subtle"
	"database/sql"
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics manages application Prometheus collectors and the registry.
type Metrics struct {
	Registry         *prometheus.Registry
	RequestsTotal    *prometheus.CounterVec
	RequestDuration  *prometheus.HistogramVec
	RequestsInFlight prometheus.Gauge
	PanicsTotal      *prometheus.CounterVec
	ResponseSize     *prometheus.HistogramVec
}

// NewMetrics creates and registers all APM metrics with an isolated Prometheus registry.
func NewMetrics() *Metrics {
	reg := prometheus.NewRegistry()

	// Register Go runtime & process collectors
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)

	m := &Metrics{
		Registry: reg,
		RequestsTotal: prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: "elephas",
				Subsystem: "http",
				Name:      "requests_total",
				Help:      "Total number of HTTP requests processed by method, path, and status code.",
			},
			[]string{"method", "path", "status", "status_class"},
		),
		RequestDuration: prometheus.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace: "elephas",
				Subsystem: "http",
				Name:      "request_duration_seconds",
				Help:      "Histogram of HTTP request latency in seconds.",
				Buckets:   []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10},
			},
			[]string{"method", "path", "status"},
		),
		RequestsInFlight: prometheus.NewGauge(
			prometheus.GaugeOpts{
				Namespace: "elephas",
				Subsystem: "http",
				Name:      "requests_in_flight",
				Help:      "Current number of HTTP requests being served concurrently.",
			},
		),
		PanicsTotal: prometheus.NewCounterVec(
			prometheus.CounterOpts{
				Namespace: "elephas",
				Subsystem: "http",
				Name:      "panics_total",
				Help:      "Total number of recovered panics in HTTP handlers.",
			},
			[]string{"method", "path"},
		),
		ResponseSize: prometheus.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace: "elephas",
				Subsystem: "http",
				Name:      "response_size_bytes",
				Help:      "Histogram of HTTP response payload sizes in bytes.",
				Buckets:   []float64{100, 500, 1000, 5000, 10000, 50000, 100000, 500000, 1000000},
			},
			[]string{"method", "path"},
		),
	}

	reg.MustRegister(
		m.RequestsTotal,
		m.RequestDuration,
		m.RequestsInFlight,
		m.PanicsTotal,
		m.ResponseSize,
	)

	return m
}

// RecordRequest records traffic, latency, and response size metrics for an HTTP transaction.
func (m *Metrics) RecordRequest(method, path string, status int, duration time.Duration, sizeBytes int64) {
	if m == nil {
		return
	}
	statusStr := strconv.Itoa(status)
	statusClass := strconv.Itoa(status/100) + "xx"

	if m.RequestsTotal != nil {
		m.RequestsTotal.WithLabelValues(method, path, statusStr, statusClass).Inc()
	}
	if m.RequestDuration != nil {
		m.RequestDuration.WithLabelValues(method, path, statusStr).Observe(duration.Seconds())
	}
	if m.ResponseSize != nil {
		m.ResponseSize.WithLabelValues(method, path).Observe(float64(sizeBytes))
	}
}

// RecordPanic records a recovered panic metric for the given HTTP method and route pattern.
func (m *Metrics) RecordPanic(method, path string) {
	if m == nil || m.PanicsTotal == nil {
		return
	}
	m.PanicsTotal.WithLabelValues(method, path).Inc()
}

// RegisterDBStats registers a database connection pool metrics collector into the registry.
func (m *Metrics) RegisterDBStats(db *sql.DB) {
	if m == nil || m.Registry == nil || db == nil {
		return
	}
	m.Registry.MustRegister(NewDBCollector(db))
}

// Handler returns an HTTP handler serving Prometheus metrics.
// If user or pass are configured, HTTP Basic Authentication is enforced.
func (m *Metrics) Handler(user, pass string) http.Handler {
	promHandler := promhttp.HandlerFor(m.Registry, promhttp.HandlerOpts{})
	if user == "" && pass == "" {
		return promHandler
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqUser, reqPass, ok := r.BasicAuth()
		if !ok ||
			subtle.ConstantTimeCompare([]byte(reqUser), []byte(user)) != 1 ||
			subtle.ConstantTimeCompare([]byte(reqPass), []byte(pass)) != 1 {
			w.Header().Set("WWW-Authenticate", `Basic realm="metrics"`)
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		promHandler.ServeHTTP(w, r)
	})
}

// MetricsHandler is an alias for Handler.
func (m *Metrics) MetricsHandler(user, pass string) http.Handler {
	return m.Handler(user, pass)
}
