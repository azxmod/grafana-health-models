package rendering

import (
	"github.com/prometheus/client_golang/prometheus"
)

// The image metrics, on the process's default registry, which the plugin SDK serves to Grafana (diagnostics
// CollectMetrics) and Grafana exposes at /metrics/plugins/<plugin id>. Only the app's process imports this package, so
// only the app's endpoint has them.
var (
	// drawBuckets (seconds) fit a drawing from 50 ms to a slow one on a small host
	drawBuckets = []float64{0.05, 0.1, 0.2, 0.4, 0.8, 1.5, 3, 6, 12}

	durationHist = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "azxmod_render_duration_seconds",
		Help:    "How long drawing a card's graph image took, by outcome.",
		Buckets: drawBuckets,
	}, []string{"outcome"})
	rendersTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "azxmod_renders_total",
		Help: "Images drawn, by outcome (ok, error, canceled).",
	}, []string{"outcome"})
	reusedTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "azxmod_render_images_reused_total",
		Help: "Cards whose images were reused because the model's graph hadn't changed, instead of drawn.",
	})
)

func init() {
	prometheus.MustRegister(durationHist, rendersTotal, reusedTotal)
}

// CountReused counts a card whose images were reused instead of drawn.
func CountReused() { reusedTotal.Inc() }
