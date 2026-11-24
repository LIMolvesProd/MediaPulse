package http

import (
	"log/slog"
	"net/http"
	"time"

	"mediapulse/services/payments/internal/telemetry"
)

func CorrelationID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(telemetry.CorrelationIDHeader)
		ctx := telemetry.WithCorrelationID(r.Context(), id)
		id = telemetry.CorrelationIDFromContext(ctx)
		w.Header().Set(telemetry.CorrelationIDHeader, id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func RequestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := &responseWriter{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(ww, r)

			attrs := []any{
				"method", r.Method,
				"path", r.URL.Path,
				"status", ww.status,
				"duration_ms", time.Since(start).Milliseconds(),
				"correlation_id", telemetry.CorrelationIDFromContext(r.Context()),
			}

			// Scrapes of /metrics are noisy at info level.
			if r.URL.Path == "/metrics" {
				logger.Debug("http request", attrs...)
				return
			}
			logger.Info("http request", attrs...)
		})
	}
}

type responseWriter struct {
	http.ResponseWriter
	status int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.status = code
	rw.ResponseWriter.WriteHeader(code)
}
