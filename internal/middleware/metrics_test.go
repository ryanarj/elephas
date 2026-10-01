package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"elephas/internal/metrics"
	dto "github.com/prometheus/client_model/go"
)

func getMetricFamily(m *metrics.Metrics, name string) *dto.MetricFamily {
	families, err := m.Registry.Gather()
	if err != nil {
		return nil
	}
	for _, f := range families {
		if f.GetName() == name {
			return f
		}
	}
	return nil
}

func TestMetricsMiddleware_RequestRecording(t *testing.T) {
	m := metrics.NewMetrics()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/pets/{pet_id}", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"pet_id":"12345"}`))
	})

	handler := MetricsMiddleware(m)(mux)

	req := httptest.NewRequest("GET", "/v1/pets/12345", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d", rec.Code)
	}

	mf := getMetricFamily(m, "elephas_http_requests_total")
	if mf == nil || len(mf.Metric) == 0 {
		t.Fatalf("Expected elephas_http_requests_total to be recorded")
	}

	metric := mf.Metric[0]
	labels := make(map[string]string)
	for _, l := range metric.Label {
		labels[l.GetName()] = l.GetValue()
	}

	if labels["method"] != "GET" {
		t.Errorf("Expected method=GET, got %s", labels["method"])
	}
	// Route normalization check: should be /v1/pets/{pet_id}, NOT /v1/pets/12345
	if labels["path"] != "/v1/pets/{pet_id}" {
		t.Errorf("Expected path=/v1/pets/{pet_id}, got %s", labels["path"])
	}
	if labels["status"] != "200" {
		t.Errorf("Expected status=200, got %s", labels["status"])
	}
	if labels["status_class"] != "2xx" {
		t.Errorf("Expected status_class=2xx, got %s", labels["status_class"])
	}
	if metric.GetCounter().GetValue() != 1 {
		t.Errorf("Expected count=1, got %f", metric.GetCounter().GetValue())
	}

	// Verify duration histogram has observation
	df := getMetricFamily(m, "elephas_http_request_duration_seconds")
	if df == nil || len(df.Metric) == 0 {
		t.Fatalf("Expected duration histogram to be recorded")
	}
	if df.Metric[0].GetHistogram().GetSampleCount() != 1 {
		t.Errorf("Expected sample count 1, got %d", df.Metric[0].GetHistogram().GetSampleCount())
	}

	// Verify in-flight is 0 after completion
	iff := getMetricFamily(m, "elephas_http_requests_in_flight")
	if iff != nil && len(iff.Metric) > 0 {
		if iff.Metric[0].GetGauge().GetValue() != 0 {
			t.Errorf("Expected in_flight to be 0 after request, got %f", iff.Metric[0].GetGauge().GetValue())
		}
	}
}

func TestMetricsMiddleware_IgnoreMetricsEndpoint(t *testing.T) {
	m := metrics.NewMetrics()

	mux := http.NewServeMux()
	mux.Handle("GET /metrics", m.Handler("", ""))

	handler := MetricsMiddleware(m)(mux)

	req := httptest.NewRequest("GET", "/metrics", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d", rec.Code)
	}

	// elephas_http_requests_total should NOT have recorded the /metrics scrape
	mf := getMetricFamily(m, "elephas_http_requests_total")
	if mf != nil && len(mf.Metric) > 0 {
		for _, metric := range mf.Metric {
			for _, l := range metric.Label {
				if l.GetName() == "path" && l.GetValue() == "/metrics" {
					t.Fatalf("Expected /metrics to NOT be recorded in elephas_http_requests_total")
				}
			}
		}
	}
}

func TestMetricsMiddleware_UnmatchedRoute(t *testing.T) {
	m := metrics.NewMetrics()

	mux := http.NewServeMux()
	handler := MetricsMiddleware(m)(mux)

	req := httptest.NewRequest("GET", "/unregistered-path", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("Expected status 404, got %d", rec.Code)
	}

	mf := getMetricFamily(m, "elephas_http_requests_total")
	if mf == nil || len(mf.Metric) == 0 {
		t.Fatalf("Expected requests_total to be recorded for 404")
	}

	metric := mf.Metric[0]
	labels := make(map[string]string)
	for _, l := range metric.Label {
		labels[l.GetName()] = l.GetValue()
	}

	if labels["path"] != "unmatched" {
		t.Errorf("Expected path=unmatched for unknown route, got %s", labels["path"])
	}
	if labels["status"] != "404" {
		t.Errorf("Expected status=404, got %s", labels["status"])
	}
	if labels["status_class"] != "4xx" {
		t.Errorf("Expected status_class=4xx, got %s", labels["status_class"])
	}
}

func TestRecoveryMiddlewareWithMetrics(t *testing.T) {
	m := metrics.NewMetrics()

	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/panic-endpoint", func(w http.ResponseWriter, r *http.Request) {
		panic("database connection lost")
	})

	// Wrap with Recovery then Metrics
	pipeline := MetricsMiddleware(m)(RecoveryMiddlewareWithMetrics(m)(mux))

	req := httptest.NewRequest("POST", "/v1/panic-endpoint", nil)
	rec := httptest.NewRecorder()

	pipeline.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("Expected status 500, got %d", rec.Code)
	}

	// Verify panic counter metric
	pf := getMetricFamily(m, "elephas_http_panics_total")
	if pf == nil || len(pf.Metric) == 0 {
		t.Fatalf("Expected elephas_http_panics_total to be recorded")
	}

	pMetric := pf.Metric[0]
	pLabels := make(map[string]string)
	for _, l := range pMetric.Label {
		pLabels[l.GetName()] = l.GetValue()
	}

	if pLabels["method"] != "POST" {
		t.Errorf("Expected method=POST, got %s", pLabels["method"])
	}
	if pLabels["path"] != "/v1/panic-endpoint" {
		t.Errorf("Expected path=/v1/panic-endpoint, got %s", pLabels["path"])
	}
	if pMetric.GetCounter().GetValue() != 1 {
		t.Errorf("Expected panics count=1, got %f", pMetric.GetCounter().GetValue())
	}

	// Verify request counter also recorded the 500 status
	rf := getMetricFamily(m, "elephas_http_requests_total")
	if rf == nil || len(rf.Metric) == 0 {
		t.Fatalf("Expected elephas_http_requests_total to be recorded for panic 500")
	}
	rMetric := rf.Metric[0]
	rLabels := make(map[string]string)
	for _, l := range rMetric.Label {
		rLabels[l.GetName()] = l.GetValue()
	}
	if rLabels["status"] != "500" {
		t.Errorf("Expected status=500, got %s", rLabels["status"])
	}
	if rLabels["status_class"] != "5xx" {
		t.Errorf("Expected status_class=5xx, got %s", rLabels["status_class"])
	}
}
