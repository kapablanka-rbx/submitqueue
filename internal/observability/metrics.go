package observability

import "github.com/prometheus/client_golang/prometheus"

type Metrics struct {
	EpochDuration       prometheus.Histogram
	PendingChanges      prometheus.Gauge
	ActiveBuilds        prometheus.Gauge
	ChangesCommitted    prometheus.Counter
	ChangesRejected     prometheus.Counter
	BuildDuration       prometheus.Histogram
	SpeculationAccuracy prometheus.Gauge
}

func NewMetrics(reg prometheus.Registerer) *Metrics {
	m := &Metrics{
		EpochDuration: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "sq_epoch_duration_seconds",
			Help:    "Duration of each planner epoch.",
			Buckets: prometheus.DefBuckets,
		}),
		PendingChanges: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "sq_pending_changes_total",
			Help: "Number of changes currently pending in the queue.",
		}),
		ActiveBuilds: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "sq_active_builds_total",
			Help: "Number of speculative builds currently active.",
		}),
		ChangesCommitted: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "sq_changes_committed_total",
			Help: "Total number of changes successfully committed.",
		}),
		ChangesRejected: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "sq_changes_rejected_total",
			Help: "Total number of changes rejected from the queue.",
		}),
		BuildDuration: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "sq_build_duration_seconds",
			Help:    "Duration of speculative builds.",
			Buckets: []float64{60, 120, 300, 600, 900, 1200, 1800, 3600},
		}),
		SpeculationAccuracy: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "sq_speculation_accuracy",
			Help: "Ratio of correct speculative predictions.",
		}),
	}

	reg.MustRegister(
		m.EpochDuration,
		m.PendingChanges,
		m.ActiveBuilds,
		m.ChangesCommitted,
		m.ChangesRejected,
		m.BuildDuration,
		m.SpeculationAccuracy,
	)

	return m
}
