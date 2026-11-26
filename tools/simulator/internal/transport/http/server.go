package http

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"mediapulse/tools/simulator/internal/sources"
)

type Server struct {
	httpServer *http.Server
	logger     *slog.Logger
}

func NewServer(port string, logger *slog.Logger, h *sources.Handlers) *Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", h.Health)
	mux.HandleFunc("GET /ready", h.Ready)
	mux.HandleFunc("GET /sources/paged/mentions", h.ListPaged)
	mux.HandleFunc("GET /sources/cursor/mentions", h.ListCursor)
	mux.HandleFunc("POST /sources/webhook/trigger", h.TriggerWebhook)
	mux.HandleFunc("GET /admin/scenario", h.GetScenario)
	mux.HandleFunc("PUT /admin/scenario", h.SetScenario)

	return &Server{
		httpServer: &http.Server{
			Addr:         ":" + port,
			Handler:      mux,
			ReadTimeout:  5 * time.Second,
			WriteTimeout: 15 * time.Second,
			IdleTimeout:  60 * time.Second,
		},
		logger: logger,
	}
}

func (s *Server) Start() error {
	s.logger.Info("simulator http starting", "addr", s.httpServer.Addr)
	if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("listen: %w", err)
	}
	return nil
}

func (s *Server) Shutdown(ctx context.Context) error {
	return s.httpServer.Shutdown(ctx)
}
