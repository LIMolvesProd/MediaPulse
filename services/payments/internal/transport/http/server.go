package http

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"mediapulse/services/payments/internal/telemetry"
)

type Server struct {
	httpServer *http.Server
	logger     *slog.Logger
}

func NewServer(port string, logger *slog.Logger, handlers *Handlers) *Server {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", handlers.Health)
	mux.HandleFunc("GET /ready", handlers.Ready)
	mux.HandleFunc("POST /payments", handlers.CreatePayment)
	mux.HandleFunc("GET /payments/{payment_id}", handlers.GetPayment)
	mux.HandleFunc("POST /payments/{payment_id}/execute", handlers.ExecutePayment)
	mux.HandleFunc("POST /webhooks/bank", handlers.BankWebhook)
	mux.Handle("GET /metrics", telemetry.MetricsHandler())

	handler := CorrelationID(RequestLogger(logger)(metricsByPath(mux)))

	return &Server{
		httpServer: &http.Server{
			Addr:         ":" + port,
			Handler:      handler,
			ReadTimeout:  5 * time.Second,
			WriteTimeout: 10 * time.Second,
			IdleTimeout:  60 * time.Second,
		},
		logger: logger,
	}
}

func (s *Server) Start() error {
	s.logger.Info("http server starting", "addr", s.httpServer.Addr)
	if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("listen: %w", err)
	}
	return nil
}

func (s *Server) Shutdown(ctx context.Context) error {
	s.logger.Info("shutting down http server")
	return s.httpServer.Shutdown(ctx)
}

func metricsByPath(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		telemetry.HTTPMetrics(telemetry.RouteLabel(r.URL.Path), mux).ServeHTTP(w, r)
	})
}