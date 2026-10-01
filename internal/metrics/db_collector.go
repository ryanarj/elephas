package metrics

import (
	"database/sql"

	"github.com/prometheus/client_golang/prometheus"
)

// DBCollector implements prometheus.Collector to export sql.DBStats.
type DBCollector struct {
	db *sql.DB

	maxOpenDesc      *prometheus.Desc
	openDesc         *prometheus.Desc
	inUseDesc        *prometheus.Desc
	idleDesc         *prometheus.Desc
	waitCountDesc    *prometheus.Desc
	waitDurationDesc *prometheus.Desc
}

// NewDBCollector creates a new DBCollector for monitoring sql.DB connection pool stats.
func NewDBCollector(db *sql.DB) *DBCollector {
	return &DBCollector{
		db: db,
		maxOpenDesc: prometheus.NewDesc(
			"elephas_db_connections_max_open",
			"Maximum number of open connections to the database.",
			nil, nil,
		),
		openDesc: prometheus.NewDesc(
			"elephas_db_connections_open",
			"The number of established connections both in use and idle.",
			nil, nil,
		),
		inUseDesc: prometheus.NewDesc(
			"elephas_db_connections_in_use",
			"The number of connections currently in use.",
			nil, nil,
		),
		idleDesc: prometheus.NewDesc(
			"elephas_db_connections_idle",
			"The number of idle connections.",
			nil, nil,
		),
		waitCountDesc: prometheus.NewDesc(
			"elephas_db_wait_count_total",
			"The total number of connections waited for.",
			nil, nil,
		),
		waitDurationDesc: prometheus.NewDesc(
			"elephas_db_wait_duration_seconds_total",
			"The total time blocked waiting for a new connection in seconds.",
			nil, nil,
		),
	}
}

// Describe sends the super-set of all descriptors of metrics collected by this Collector.
func (c *DBCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.maxOpenDesc
	ch <- c.openDesc
	ch <- c.inUseDesc
	ch <- c.idleDesc
	ch <- c.waitCountDesc
	ch <- c.waitDurationDesc
}

// Collect is called by the Prometheus registry when collecting metrics.
func (c *DBCollector) Collect(ch chan<- prometheus.Metric) {
	if c.db == nil {
		return
	}
	stats := c.db.Stats()

	ch <- prometheus.MustNewConstMetric(c.maxOpenDesc, prometheus.GaugeValue, float64(stats.MaxOpenConnections))
	ch <- prometheus.MustNewConstMetric(c.openDesc, prometheus.GaugeValue, float64(stats.OpenConnections))
	ch <- prometheus.MustNewConstMetric(c.inUseDesc, prometheus.GaugeValue, float64(stats.InUse))
	ch <- prometheus.MustNewConstMetric(c.idleDesc, prometheus.GaugeValue, float64(stats.Idle))
	ch <- prometheus.MustNewConstMetric(c.waitCountDesc, prometheus.CounterValue, float64(stats.WaitCount))
	ch <- prometheus.MustNewConstMetric(c.waitDurationDesc, prometheus.CounterValue, stats.WaitDuration.Seconds())
}
