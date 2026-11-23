package bootstrap

import (
	"context"
	"fmt"
	"log/slog"

	"mediapulse/services/payments/internal/config"
	httppkg "mediapulse/services/payments/internal/transport/http"
)

type App struct {
	cfg    *config.Config
	logger *slog.Logger
	server *httppkg.Server
}

func New(cfg *config.Config, logger *slog.Logger) (*App, error) {
	srv := httppkg.NewServer(cfg.HTTPPort, logger)

	return &App{
		cfg:    cfg,
		logger: logger,
		server: srv,
	}, nil
}

func (a *App) Run(ctx context.Context) error {
	errCh := make(chan error, 1)

	go func() {
		if err := a.server.Start(); err != nil {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), a.cfg.ShutdownTimeout)
		defer cancel()
		return a.server.Shutdown(shutdownCtx)
	case err := <-errCh:
		return fmt.Errorf("server error: %w", err)
	}
}