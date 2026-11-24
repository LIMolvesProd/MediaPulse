package bootstrap

import (
	"context"
	"fmt"
	"log/slog"

	"mediapulse/services/payments/internal/adapters/postgres"
	"mediapulse/services/payments/internal/config"
	httppkg "mediapulse/services/payments/internal/transport/http"
)

type App struct {
	cfg    *config.Config
	logger *slog.Logger
	server *httppkg.Server
	db     *postgres.Pool
}

func New(ctx context.Context, cfg *config.Config, logger *slog.Logger) (*App, error) {
	if cfg.RunMigrations {
		if err := postgres.RunMigrations(cfg.DatabaseURL); err != nil {
			return nil, fmt.Errorf("migrations: %w", err)
		}
		logger.Info("database migrations applied")
	}

	db, err := postgres.NewPool(ctx, cfg)
	if err != nil {
		return nil, err
	}

	handlers := httppkg.NewHandlers(db.Ping)
	srv := httppkg.NewServer(cfg.HTTPPort, logger, handlers)

	return &App{
		cfg:    cfg,
		logger: logger,
		server: srv,
		db:     db,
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

		if err := a.server.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("http shutdown: %w", err)
		}
		a.db.Close()
		return nil
	case err := <-errCh:
		a.db.Close()
		return fmt.Errorf("server error: %w", err)
	}
}