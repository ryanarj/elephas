# Prometheus Metrics Implementation Plan (RPS, Errors, Latency & Grafana Cloud)

## Goal Description
Implement application performance monitoring (APM) and operational metrics for the Elephas API using `github.com/prometheus/client_golang`. The metrics architecture is designed symmetrically to the existing structured logging subsystem (`internal/logger` & `internal/middleware/logging.go`), providing:
1. **The Four Golden Signals**:
   - **Traffic (RPS)**: `http_requests_total` tracking request volume by HTTP method, matched route pattern, and status code.
   - **Latency**: `http_request_duration_seconds` histogram with granular buckets (5ms up to 10s) to calculate p50, p95, and p99 latencies.
   - **Errors**: Real-time error rate tracking across 4xx and 5xx responses, plus an explicit `http_panics_total` counter for recovered panics.
   - **Saturation & Concurrency**: `http_requests_in_flight` gauge tracking active concurrent requests and `http_response_size_bytes` histogram.
2. **Infrastructure & Resource Monitoring ("Major Reasons to Use Prometheus")**:
   - **PostgreSQL Connection Pool Stats**: Tracking open, in-use, idle connections, wait counts, and wait durations from `*sql.DB.Stats()`.
   - **Go Runtime & Process Collector**: Exposing goroutines, heap allocations, GC pause duration, and OS threads via official Prometheus collectors.
3. **Scraping & Security for Grafana Cloud**:
   - A dedicated `GET /metrics` endpoint serving the standard Prometheus exposition format.
   - Optional HTTP Basic Authentication support via environment variables (`METRICS_USER` and `METRICS_PASSWORD`) so Grafana Cloud Hosted Prometheus / Grafana Agent / Alloy can scrape securely across public or private networks.
   - Route normalization using Go 1.22+ `r.Pattern` to prevent high-cardinality label explosions caused by dynamic path parameters (such as `/v1/pets/{pet_id}`).

---

## User Review Required

> [!IMPORTANT]
> **Dependency Addition**:
> We will add `github.com/prometheus/client_golang v1.20.5` to `go.mod`. This is the official, battle-tested Prometheus client for Go with minimal overhead.

> [!NOTE]
> **Metrics Authentication (Grafana Cloud Scraper)**:
> Grafana Cloud scrapes remote targets using either unauthenticated HTTPS or HTTP Basic Authentication.
> By default, `/metrics` will be open if no `METRICS_USER` / `METRICS_PASSWORD` is configured in the environment. If credentials are set, the `/metrics` endpoint will enforce HTTP Basic Auth, while excluding the internal scraper traffic from skewing application metrics.

---

## Architecture Overview

```mermaid
flowchart TD
    subgraph ClientLayer ["Clients & Scrapers"]
        U[Mobile App / User Request]
        GC["Grafana Cloud Scraper (Alloy / Agent)"]
    end

    subgraph MiddlewareChain ["HTTP Pipeline (internal/server/router.go)"]
        R0[RequestIDMiddleware]
        R1[MetricsMiddleware]
        R2[LoggingMiddleware]
        R3[RecoveryMiddleware]
        R4[AuthMiddleware]
        R0 --> R1 --> R2 --> R3 --> R4
    end

    subgraph Handlers ["ServeMux Endpoints"]
        Mux["http.ServeMux"]
        H1["/v1/pets, /api/v1/check-ins, etc."]
        H2["/health"]
        HM["/metrics (promhttp.Handler)"]
    end

    subgraph MetricsSubsystem ["Metrics Subsystem (internal/metrics)"]
        REG[Prometheus Registry]
        C1["http_requests_total (Counter)"]
        C2["http_request_duration_seconds (Histogram)"]
        C3["http_requests_in_flight (Gauge)"]
        C4["http_panics_total (Counter)"]
        C5["http_response_size_bytes (Histogram)"]
        C6["DB Pool Collector (sql.DBStats)"]
        C7["Go Runtime & Process Collector"]
    end

    U --> R0
    R4 --> Mux
    Mux --> H1
    Mux --> H2
    Mux --> HM

    R1 -.->|Record duration, status, RPS| C1 & C2 & C3 & C5
    R3 -.->|On panic| C4
    C6 -.->|Query db.Stats| DB[(PostgreSQL)]
    REG --> C1 & C2 & C3 & C4 & C5 & C6 & C7

    GC -->|Scrapes /metrics| HM
    HM -->|Expose metrics text| REG
```

---

## Proposed Changes

### Component 1: Core Metrics Package (`internal/metrics`)

#### [NEW] `internal/metrics/metrics.go`
Design and implement a clean, isolated metrics management layer:
- **Custom Prometheus Registry**: Use an isolated `prometheus.Registry` (avoiding global pollutions while still registering standard Go runtime and process collectors).
- **Core Metric Descriptors**:
  - `http_requests_total`: Counter vector with labels `{"method", "path", "status", "status_class"}`.
  - `http_request_duration_seconds`: Histogram vector with labels `{"method", "path", "status"}` and response buckets:
    `[]float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}`.
  - `http_requests_in_flight`: Gauge tracking active concurrent requests.
  - `http_panics_total`: Counter vector with labels `{"method", "path"}`.
  - `http_response_size_bytes`: Histogram vector with labels `{"method", "path"}` and size buckets (`100B, 1KB, 10KB, 100KB, 1MB, 10MB`).
- **DB Stats Integration**: Function to register a DB collector for `*sql.DB` connection pool telemetry.
- **Exposition Handler**: Expose `Handler(user, pass string) http.Handler` using `promhttp.HandlerFor(reg, ...)` with optional Basic Auth validator.

```go
package metrics

import (
	"crypto/subtle"
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Metrics struct {
	Registry         *prometheus.Registry
	RequestsTotal    *prometheus.CounterVec
	RequestDuration  *prometheus.HistogramVec
	RequestsInFlight prometheus.Gauge
	PanicsTotal      *prometheus.CounterVec
	ResponseSize     *prometheus.HistogramVec
}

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
```

#### [NEW] `internal/metrics/db_collector.go`
Implement a dedicated Prometheus collector for `*sql.DB`:
- Collects:
  - `elephas_db_connections_max_open`
  - `elephas_db_connections_open`
  - `elephas_db_connections_in_use`
  - `elephas_db_connections_idle`
  - `elephas_db_wait_count_total`
  - `elephas_db_wait_duration_seconds_total`
- Provides real-time visibility into database connection pool starvation and contention.

---

### Component 2: HTTP Middleware (`internal/middleware`)

#### [NEW] `internal/middleware/metrics.go`
Create HTTP middleware modeled after `internal/middleware/logging.go`:
- Tracks in-flight gauge (`Inc()` on arrival, `Dec()` on defer).
- Measures wall-clock execution time with `time.Since(start)`.
- Uses Go 1.22+ `r.Pattern` to normalize parameterized routes (e.g. `GET /v1/pets/{pet_id}` instead of raw dynamic path `/v1/pets/12345`) to prevent cardinality explosion. Fallback to `"unmatched"` if not found.
- Categorizes status into `status_class` (`2xx`, `3xx`, `4xx`, `5xx`).
- Ignores internal scraper calls to `/metrics` so that Grafana Cloud scraping does not pollute application latency histograms.

#### [MODIFY] `internal/middleware/recovery.go`
- Optionally notify the metrics system of a panic by calling `metrics.RecordPanic(method, path)` before writing the 500 response.

---

### Component 3: Configuration & Server Wiring

#### [MODIFY] `internal/config/config.go`
Add configuration fields:
- `MetricsUser string` (`METRICS_USER`, default empty / disabled)
- `MetricsPassword string` (`METRICS_PASSWORD`, default empty / disabled)
- `MetricsPath string` (`METRICS_PATH`, default `"/metrics"`)

#### [MODIFY] `internal/server/router.go`
- Initialize metrics subsystem in router or accept `*metrics.Metrics` in `RouterOptions`.
- Register the `/metrics` endpoint:
  ```go
  mux.Handle("GET /metrics", m.MetricsHandler(cfg.MetricsUser, cfg.MetricsPassword))
  ```
- Register DB pool metrics collector if `db != nil`.
- Chain `MetricsMiddleware` into the pipeline:
  ```go
  // Pipeline: RequestID -> Metrics -> Logging -> Recovery -> Auth -> Handlers
  var handler http.Handler = mux
  handler = middleware.AuthMiddleware(handler)
  handler = middleware.RecoveryMiddlewareWithMetrics(m)(handler)
  handler = middleware.LoggingMiddleware(nil)(handler)
  handler = middleware.MetricsMiddleware(m)(handler)
  handler = middleware.RequestIDMiddleware(handler)
  ```

---

### Component 4: Grafana Cloud Integration & Documentation

#### [NEW] `documentation/grafana_cloud_metrics.md`
Provide an end-to-end operational guide for scraping the API via Grafana Cloud:
1. **Scraper Configuration Examples**:
   - **Grafana Alloy** configuration snippet (`prometheus.scrape "elephas_api"`).
   - **Grafana Agent** / standard `prometheus.yml` scrape job configuration with Basic Auth credentials and scrape interval.
2. **Key PromQL Queries for Dashboards & Alerts**:
   - **RPS (Traffic)**: `sum(rate(elephas_http_requests_total[1m])) by (method, path)`
   - **Error Rate (%)**: `sum(rate(elephas_http_requests_total{status_class=~"[45]xx"}[1m])) / sum(rate(elephas_http_requests_total[1m])) * 100`
   - **Latency (p50, p95, p99)**: `histogram_quantile(0.95, sum(rate(elephas_http_request_duration_seconds_bucket[5m])) by (le, path))`
   - **Concurrent Requests (In-Flight)**: `elephas_http_requests_in_flight`
   - **Database Pool Saturation**: `elephas_db_connections_in_use / elephas_db_connections_max_open * 100`
   - **Panic Count**: `sum(increase(elephas_http_panics_total[1h]))`

---

## Verification Plan

### Automated Tests
1. **Metrics Unit Tests**:
   - `internal/metrics/metrics_test.go`: Verify registry instantiation, counter increments, histogram observations, and Prometheus output parsing using `testutil` or `dto.Metric`.
   - `internal/metrics/db_collector_test.go`: Verify collection of DB connection pool stats using `sqlmock`.
2. **Middleware Unit Tests**:
   - `internal/middleware/metrics_test.go`:
     - Test that requests to sample endpoints increment `elephas_http_requests_total` with correct `method`, `path`, and `status`.
     - Test route normalization: requests to `/v1/pets/12345` are labeled as `/v1/pets/{pet_id}`.
     - Test that `/metrics` scraper requests are not recorded in request totals.
     - Test that panic recovery records an `elephas_http_panics_total` metric.
3. **HTTP Server & Security Tests**:
   - `internal/server/router_test.go`:
     - Test `GET /metrics` returns HTTP 200 with `Content-Type: text/plain; version=0.0.4`.
     - Test Basic Auth enforcement when `METRICS_USER` / `METRICS_PASSWORD` are configured (401 Unauthorized without auth, 200 OK with correct Basic Auth header).
4. **Full Test Suite Run**:
   - Execute: `go test -v ./...` to guarantee no regressions across existing database, handler, and middleware test suites.

### Manual Verification
1. Start the server locally: `go run cmd/api/main.go`.
2. Generate test traffic:
   - Call health endpoint: `curl http://localhost:8080/health`.
   - Call pets endpoints: `curl http://localhost:8080/v1/pets`.
3. Inspect `/metrics`:
   - `curl -s http://localhost:8080/metrics | grep elephas_http_`
   - Confirm presence of `elephas_http_requests_total`, `elephas_http_request_duration_seconds_bucket`, `elephas_http_requests_in_flight`, and `elephas_db_connections_open`.
4. Validate Basic Auth when enabled:
   - Run with `METRICS_USER=grafana METRICS_PASSWORD=secret`.
   - Confirm unauthenticated request returns 401: `curl -I http://localhost:8080/metrics`.
   - Confirm authenticated request succeeds: `curl -u grafana:secret http://localhost:8080/metrics`.
