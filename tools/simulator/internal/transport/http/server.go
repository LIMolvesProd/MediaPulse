package http

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"mediapulse/tools/simulator/internal/bank"
	"mediapulse/tools/simulator/internal/sources"
)

type Server struct {
	httpServer *http.Server
	logger     *slog.Logger
}

type ReadyFunc func(context.Context) error

func NewServer(port string, logger *slog.Logger, sourcesH *sources.Handlers, bankH *bank.Handlers, ready ReadyFunc) *Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", sourcesH.Health)
	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, r *http.Request) {
		if ready != nil {
			if err := ready(r.Context()); err != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusServiceUnavailable)
				_ = json.NewEncoder(w).Encode(map[string]string{
					"status": "not_ready",
					"error":  err.Error(),
				})
				return
			}
		}
		sourcesH.Ready(w, r)
	})
	mux.HandleFunc("GET /sources/paged/mentions", sourcesH.ListPaged)
	mux.HandleFunc("GET /sources/cursor/mentions", sourcesH.ListCursor)
	mux.HandleFunc("POST /sources/webhook/trigger", sourcesH.TriggerWebhook)
	mux.HandleFunc("GET /admin/scenario", sourcesH.GetScenario)
	mux.HandleFunc("PUT /admin/scenario", sourcesH.SetScenario)

	if bankH != nil {
		mux.HandleFunc("GET /bank/accounts/{account_id}", bankH.GetAccount)
		mux.HandleFunc("GET /bank/accounts/{account_id}/operations", bankH.ListOperations)
		mux.HandleFunc("GET /bank/operations", bankH.GetByIdempotencyKey)
		mux.HandleFunc("GET /bank/operations/{operation_id}", bankH.GetOperation)
		mux.HandleFunc("POST /bank/authorize", bankH.Authorize)
		mux.HandleFunc("POST /bank/capture", bankH.Capture)
		mux.HandleFunc("POST /bank/void", bankH.Void)
		mux.HandleFunc("POST /bank/refund", bankH.Refund)
		mux.HandleFunc("POST /bank/operations/{operation_id}/notify", bankH.NotifyOperation)
	}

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
