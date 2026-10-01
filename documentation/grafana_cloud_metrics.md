# Grafana Cloud Prometheus Metrics & Scraping Guide

This guide details how to scrape and monitor the Elephas API using Prometheus, Grafana Cloud, and Grafana Alloy / Grafana Agent.

---

## 1. Overview & Golden Signals

The Elephas API exposes Prometheus metrics formatted according to the OpenMetrics / Prometheus standard at `GET /metrics`.

The metrics capture:
- **Traffic (RPS)**: `elephas_http_requests_total` partitioned by `method`, `path` (normalized), `status`, and `status_class` (`2xx`, `3xx`, `4xx`, `5xx`).
- **Latency**: `elephas_http_request_duration_seconds` histogram with sub-millisecond up to 10s buckets for calculating p50, p95, and p99 percentiles.
- **Errors & Panics**: Request error rates by status class, alongside an explicit `elephas_http_panics_total` counter.
- **Saturation**: `elephas_http_requests_in_flight` gauge and response size distribution `elephas_http_response_size_bytes`.
- **Database Connection Pool**: `elephas_db_*` metrics tracking open, active, idle connections and wait events.
- **Runtime & Process**: Standard Go runtime metrics (`go_goroutines`, `go_memstats_*`, `process_cpu_seconds_total`, etc.).

---

## 2. Authentication Configuration

Grafana Cloud can scrape the `/metrics` endpoint securely using HTTP Basic Authentication:

Configure environment variables on the Elephas API server:
```bash
METRICS_USER="grafana_scraper"
METRICS_PASSWORD="your-strong-metrics-password"
METRICS_PATH="/metrics" # Optional, defaults to /metrics
```

If neither `METRICS_USER` nor `METRICS_PASSWORD` is configured, `/metrics` is unauthenticated (suitable for internal VPC scrapers or Kubernetes cluster-internal ServiceMonitors).

---

## 3. Ready-to-Use Grafana Dashboard (`monitoring/grafana_dashboard.json`)

A complete pre-built dashboard is located in [`monitoring/grafana_dashboard.json`](file:///Users/ryanarj/iosApps/elephas/monitoring/grafana_dashboard.json).

### How to Import into Grafana Cloud / Grafana OSS:
1. Log in to your **Grafana** instance or **Grafana Cloud**.
2. In the left-hand navigation sidebar, click **Dashboards** > **New** > **Import**.
3. Either:
   - Click **Upload dashboard JSON file** and select [`monitoring/grafana_dashboard.json`](file:///Users/ryanarj/iosApps/elephas/monitoring/grafana_dashboard.json), or
   - Copy and paste the JSON contents directly into the text box.
4. Select your Prometheus data source from the dropdown when prompted (`DS_PROMETHEUS`).
5. Click **Import**.

The imported dashboard includes:
- **Instant Golden Signal Stat Cards**: Current RPS, Error Rate %, p95 Latency, In-Flight Requests, DB Pool Saturation %, and Recovered Panics count.
- **Traffic Graphs**: Matched route pattern breakdowns, HTTP method splits, and response code distributions (`2xx`, `3xx`, `4xx`, `5xx`).
- **Latency Distribution Curves**: Visualized p50, p95, and p99 percentile timeseries.
- **Database Connection Pool Telemetry**: Max Open vs. Active vs. Idle connections, alongside connection acquisition wait latency.
- **Go Runtime Panels**: Goroutines count, OS threads, heap memory, RSS, and GC pause timeseries.

---

## 4. Scraper Configuration Examples

### 3.1 Grafana Alloy Configuration

Add the following block to your `config.alloy` file:

```alloy
prometheus.scrape "elephas_api" {
  targets = [
    {
      "__address__" = "api.elephas.internal:8080",
      "environment" = "production",
      "service"     = "elephas-api",
    },
  ]

  metrics_path = "/metrics"
  scrape_interval = "15s"
  scrape_timeout  = "10s"

  basic_auth {
    username = sys.env("METRICS_USER")
    password = sys.env("METRICS_PASSWORD")
  }

  forward_to = [prometheus.remote_write.grafana_cloud.receiver]
}

prometheus.remote_write "grafana_cloud" {
  endpoint {
    url = "https://prometheus-prod-01-eu-west-0.grafana.net/api/prom/push"

    basic_auth {
      username = sys.env("GRAFANA_CLOUD_PROMETHEUS_USER")
      password = sys.env("GRAFANA_CLOUD_API_KEY")
    }
  }
}
```

### 3.2 Grafana Agent / Standard Prometheus (`prometheus.yml`)

Add a scrape job to your Prometheus or Grafana Agent configuration:

```yaml
scrape_configs:
  - job_name: "elephas_api"
    scrape_interval: 15s
    scrape_timeout: 10s
    metrics_path: "/metrics"
    scheme: "https" # Use http if scraping within a private VPC
    static_configs:
      - targets: ["api.elephas.internal:8080"]
        labels:
          environment: "production"
          service: "elephas-api"
    basic_auth:
      username: "${METRICS_USER}"
      password: "${METRICS_PASSWORD}"
```

---

## 4. Key PromQL Queries for Dashboards & Alerts

### 4.1 Traffic & Throughput (RPS)

- **Total Requests Per Second (RPS)**:
  ```promql
  sum(rate(elephas_http_requests_total[1m]))
  ```

- **RPS by Matched Route Pattern & HTTP Method**:
  ```promql
  sum(rate(elephas_http_requests_total[1m])) by (method, path)
  ```

- **RPS by Status Code**:
  ```promql
  sum(rate(elephas_http_requests_total[1m])) by (status)
  ```

### 4.2 Latency Percentiles (p50, p95, p99)

- **95th Percentile Latency across All Endpoints**:
  ```promql
  histogram_quantile(0.95, sum(rate(elephas_http_request_duration_seconds_bucket[5m])) by (le))
  ```

- **99th Percentile Latency by Route Pattern**:
  ```promql
  histogram_quantile(0.99, sum(rate(elephas_http_request_duration_seconds_bucket[5m])) by (le, path))
  ```

- **Median (p50) Latency**:
  ```promql
  histogram_quantile(0.50, sum(rate(elephas_http_request_duration_seconds_bucket[5m])) by (le, path))
  ```

### 4.3 Error Rates & Panics

- **Application Error Rate (%) (4xx + 5xx)**:
  ```promql
  (sum(rate(elephas_http_requests_total{status_class=~"[45]xx"}[1m])) / sum(rate(elephas_http_requests_total[1m]))) * 100
  ```

- **Server-Side Error Rate (%) (5xx Only)**:
  ```promql
  (sum(rate(elephas_http_requests_total{status_class="5xx"}[1m])) / sum(rate(elephas_http_requests_total[1m]))) * 100
  ```

- **Recovered Panics in the Past Hour**:
  ```promql
  sum(increase(elephas_http_panics_total[1h]))
  ```

### 4.4 Saturation & In-Flight Concurrency

- **Concurrent HTTP Requests Being Handled**:
  ```promql
  elephas_http_requests_in_flight
  ```

- **Average Response Payload Size (Bytes)**:
  ```promql
  sum(rate(elephas_http_response_size_bytes_sum[5m])) / sum(rate(elephas_http_response_size_bytes_count[5m]))
  ```

### 4.5 Database Connection Pool Health

- **PostgreSQL Connection Pool Utilization (%)**:
  ```promql
  (elephas_db_connections_in_use / elephas_db_connections_max_open) * 100
  ```

- **Connection Pool Exhaustion / Waiting Queries (Rate/sec)**:
  ```promql
  rate(elephas_db_wait_count_total[1m])
  ```

- **Average Wait Duration for DB Connection (Seconds)**:
  ```promql
  rate(elephas_db_wait_duration_seconds_total[1m]) / rate(elephas_db_wait_count_total[1m])
  ```

### 4.6 Go Runtime & Host Health

- **Active Goroutines**:
  ```promql
  go_goroutines
  ```

- **Process Memory (Resident Set Size)**:
  ```promql
  process_resident_memory_bytes
  ```

- **GC Pause Duration (99th percentile)**:
  ```promql
  histogram_quantile(0.99, sum(rate(go_gc_duration_seconds_bucket[5m])) by (le))
  ```

---

## 5. Recommended Alert Rules

| Alert Rule Name | Condition | Severity | Description |
| :--- | :--- | :--- | :--- |
| `High5xxErrorRate` | `(sum(rate(elephas_http_requests_total{status_class="5xx"}[5m])) / sum(rate(elephas_http_requests_total[5m]))) * 100 > 5` | Critical | 5xx error rate exceeds 5% over 5 minutes. |
| `HighP95Latency` | `histogram_quantile(0.95, sum(rate(elephas_http_request_duration_seconds_bucket[5m])) by (le)) > 1.0` | Warning | 95th percentile latency exceeds 1.0 second. |
| `PanicDetected` | `sum(increase(elephas_http_panics_total[5m])) > 0` | Critical | Unhandled panic recovered in HTTP pipeline. |
| `DBPoolNearCapacity` | `(elephas_db_connections_in_use / elephas_db_connections_max_open) * 100 > 85` | Warning | DB connection pool utilization above 85%. |
| `DBWaitSpike` | `rate(elephas_db_wait_count_total[5m]) > 5` | Warning | Connections are waiting for database pool slots. |
