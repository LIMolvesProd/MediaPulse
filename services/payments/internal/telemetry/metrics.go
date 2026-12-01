package telemetry

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	httpRequestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "payments_http_requests_total",
		Help: "Total HTTP requests handled by payments API.",
	}, []string{"handler", "method", "status"})

	httpRequestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "payments_http_request_duration_seconds",
		Help:    "HTTP request latency in seconds for payments API.",
		Buckets: prometheus.DefBuckets,
	}, []string{"handler", "method"})
)

func MetricsHandler() http.Handler {
	return promhttp.Handler()
}

type metricsResponseWriter struct {
	http.ResponseWriter
	status int
}

func (w *metricsResponseWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

// RouteLabel maps a path to a low-cardinality handler label.
func RouteLabel(path string) string {
	switch {
	case path == "/health":
		return "health"
	case path == "/ready":
		return "ready"
	case path == "/metrics":
		return "metrics"
	case path == "/payments":
		return "payments_create"
	case path == "/webhooks/bank":
		return "webhooks_bank"
	case len(path) > len("/payments/") && path[:len("/payments/")] == "/payments/" &&
		len(path) > len("/execute") && path[len(path)-len("/execute"):] == "/execute":
		return "payments_execute"
	case len(path) > len("/payments/") && path[:len("/payments/")] == "/payments/":
		return "payments_get"
	default:
		return "other"
	}
}

// HTTPMetrics records request count and latency for a named handler.
func HTTPMetrics(handlerName string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		mw := &metricsResponseWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(mw, r)

		status := strconv.Itoa(mw.status)
		httpRequestsTotal.WithLabelValues(handlerName, r.Method, status).Inc()
		httpRequestDuration.WithLabelValues(handlerName, r.Method).Observe(time.Since(start).Seconds())
	})
}
