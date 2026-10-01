package metrics

import (
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/prometheus/client_golang/prometheus"
)

func TestDBCollector(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	reg := prometheus.NewRegistry()
	collector := NewDBCollector(db)
	if err := reg.Register(collector); err != nil {
		t.Fatalf("Failed to register DB collector: %v", err)
	}

	families, err := reg.Gather()
	if err != nil {
		t.Fatalf("Failed to gather DB metrics: %v", err)
	}

	found := make(map[string]bool)
	for _, mf := range families {
		found[mf.GetName()] = true
	}

	expectedMetrics := []string{
		"elephas_db_connections_max_open",
		"elephas_db_connections_open",
		"elephas_db_connections_in_use",
		"elephas_db_connections_idle",
		"elephas_db_wait_count_total",
		"elephas_db_wait_duration_seconds_total",
	}

	for _, name := range expectedMetrics {
		if !found[name] {
			t.Errorf("Expected DB metric '%s' to be collected", name)
		}
	}
}

func TestDBCollector_NilDB(t *testing.T) {
	reg := prometheus.NewRegistry()
	collector := NewDBCollector(nil)
	if err := reg.Register(collector); err != nil {
		t.Fatalf("Failed to register collector with nil DB: %v", err)
	}

	families, err := reg.Gather()
	if err != nil {
		t.Fatalf("Gather failed on nil db collector: %v", err)
	}

	if len(families) != 0 {
		t.Errorf("Expected 0 metrics for nil DB, got %d", len(families))
	}
}
