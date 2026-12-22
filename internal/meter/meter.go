// Package meter counts what the hub does. The numbers are on the address of --metrics-addr.
package meter

import (
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

var (
	requests = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "kazami_http_request_duration_seconds", Help: "Time to answer a request, without streams of events.", Buckets: []float64{.005, .02, .1, .5, 2, 10, 30},
	}, []string{"route", "code"})
	deliveries = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "kazami_notify_deliveries_total", Help: "Attempts to send a message to a channel.",
	}, []string{"channel_type", "result"})
	tokens = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "kazami_ai_tokens_total", Help: "Tokens of Kazami AI.",
	}, []string{"provider", "kind"})
	backup = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "kazami_backup_last_success_timestamp", Help: "Unix time of the last good backup, 0 if there is none.",
	})
)

// Register adds the metrics to a registry.
func Register(r prometheus.Registerer) { r.MustRegister(requests, deliveries, tokens, backup) }

// Request notes an answer. The route is the pattern, not the path: paths would never end.
func Request(route string, code int, took time.Duration) {
	requests.WithLabelValues(route, strconv.Itoa(code)).Observe(took.Seconds())
}

// Delivery notes an attempt to send a message.
func Delivery(kind string, ok bool) {
	result := "ok"
	if !ok {
		result = "error"
	}
	deliveries.WithLabelValues(kind, result).Inc()
}

// Tokens notes the use of a model.
func Tokens(provider, kind string, n int64) { tokens.WithLabelValues(provider, kind).Add(float64(n)) }

// Backup notes a good backup.
func Backup(at time.Time) { backup.Set(float64(at.Unix())) }
