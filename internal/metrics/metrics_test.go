package metrics

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	dto "github.com/prometheus/client_model/go"
)

func TestNewMetrics_Registration(t *testing.T) {
	m := NewMetrics()
	if m == nil {
		t.Fatal("Expected NewMetrics() to return non-nil")
	}

	m.RecordRequest("GET", "/health", 200, 15*time.Millisecond, 256)
	m.RecordPanic("POST", "/panic")
	m.RequestsInFlight.Inc()

	metricFamilies, err := m.Registry.Gather()
	if err != nil {
		t.Fatalf("Failed to gather metrics: %v", err)
	}

	familyMap := make(map[string]*dto.MetricFamily)
	for _, mf := range metricFamilies {
		familyMap[mf.GetName()] = mf
	}

	expectedMetrics := []string{
		"elephas_http_requests_total",
		"elephas_http_request_duration_seconds",
		"elephas_http_requests_in_flight",
		"elephas_http_panics_total",
		"elephas_http_response_size_bytes",
		"go_goroutines",
	}

	for _, name := range expectedMetrics {
		if _, exists := familyMap[name]; !exists {
			t.Errorf("Expected metric family '%s' to be registered and present", name)
		}
	}

	// Verify requests_total metric labels and counter value
	reqTotal := familyMap["elephas_http_requests_total"]
	if len(reqTotal.Metric) == 0 {
		t.Fatalf("Expected at least one metric in requests_total")
	}
	metric := reqTotal.Metric[0]
	if metric.GetCounter().GetValue() != 1 {
		t.Errorf("Expected requests_total = 1, got %f", metric.GetCounter().GetValue())
	}

	labelMap := make(map[string]string)
	for _, pair := range metric.Label {
		labelMap[pair.GetName()] = pair.GetValue()
	}

	if labelMap["method"] != "GET" {
		t.Errorf("Expected method=GET, got %s", labelMap["method"])
	}
	if labelMap["path"] != "/health" {
		t.Errorf("Expected path=/health, got %s", labelMap["path"])
	}
	if labelMap["status"] != "200" {
		t.Errorf("Expected status=200, got %s", labelMap["status"])
	}
	if labelMap["status_class"] != "2xx" {
		t.Errorf("Expected status_class=2xx, got %s", labelMap["status_class"])
	}

	// Verify panics_total metric
	panics := familyMap["elephas_http_panics_total"]
	if len(panics.Metric) == 0 {
		t.Fatalf("Expected at least one metric in panics_total")
	}
	pMetric := panics.Metric[0]
	if pMetric.GetCounter().GetValue() != 1 {
		t.Errorf("Expected panics_total = 1, got %f", pMetric.GetCounter().GetValue())
	}

	// Verify in-flight gauge
	inFlight := familyMap["elephas_http_requests_in_flight"]
	if len(inFlight.Metric) == 0 || inFlight.Metric[0].GetGauge().GetValue() != 1 {
		t.Errorf("Expected in_flight = 1, got %v", inFlight)
	}
}

func TestMetricsHandler_NoAuth(t *testing.T) {
	m := NewMetrics()
	h := m.Handler("", "")

	req := httptest.NewRequest("GET", "/metrics", nil)
	rec := httptest.NewRecorder()

	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d", rec.Code)
	}
	body, _ := io.ReadAll(rec.Body)
	if !strings.Contains(string(body), "elephas_http_requests_in_flight") {
		t.Errorf("Expected /metrics output to contain elephas_http_requests_in_flight")
	}
}

func TestMetricsHandler_BasicAuth(t *testing.T) {
	m := NewMetrics()
	h := m.Handler("grafana", "secure_secret")

	// 1. Missing credentials -> 401
	reqUnauth := httptest.NewRequest("GET", "/metrics", nil)
	recUnauth := httptest.NewRecorder()
	h.ServeHTTP(recUnauth, reqUnauth)

	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("Expected 401 Unauthorized, got %d", recUnauth.Code)
	}
	if recUnauth.Header().Get("WWW-Authenticate") != `Basic realm="metrics"` {
		t.Errorf("Expected WWW-Authenticate header, got %q", recUnauth.Header().Get("WWW-Authenticate"))
	}

	// 2. Incorrect credentials -> 401
	reqWrong := httptest.NewRequest("GET", "/metrics", nil)
	reqWrong.SetBasicAuth("grafana", "wrong_pass")
	recWrong := httptest.NewRecorder()
	h.ServeHTTP(recWrong, reqWrong)

	if recWrong.Code != http.StatusUnauthorized {
		t.Fatalf("Expected 401 Unauthorized for wrong pass, got %d", recWrong.Code)
	}

	// 3. Valid credentials -> 200
	reqAuth := httptest.NewRequest("GET", "/metrics", nil)
	reqAuth.SetBasicAuth("grafana", "secure_secret")
	recAuth := httptest.NewRecorder()
	h.ServeHTTP(recAuth, reqAuth)

	if recAuth.Code != http.StatusOK {
		t.Fatalf("Expected 200 OK for valid auth, got %d", recAuth.Code)
	}
}
