package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"

	"mediapulse/tools/simulator/internal/config"
	"mediapulse/tools/simulator/internal/scenarios"
	"mediapulse/tools/simulator/internal/sources"
	httppkg "mediapulse/tools/simulator/internal/transport/http"
)

type App struct {
	cfg    *config.Config
	logger *slog.Logger
	server *httppkg.Server
}

func New(ctx context.Context, cfg *config.Config, logger *slog.Logger, scenariosPath string) (*App, error) {
	var reg *scenarios.Registry
	var err error
	if scenariosPath != "" {
		reg, err = scenarios.LoadFile(scenariosPath, cfg.DefaultScenario)
		if err != nil {
			logger.Warn("scenarios file unavailable, using built-in", "path", scenariosPath, "error", err)
			reg = scenarios.DefaultInMemory(cfg.DefaultScenario)
		}
	} else {
		reg = scenarios.DefaultInMemory(cfg.DefaultScenario)
	}

	dataset, err := loadDataset(cfg.SeedPath)
	if err != nil {
		return nil, err
	}
	store := sources.NewStore(dataset)
	var pusher *sources.WebhookPusher
	if cfg.PlatformWebhookURL != "" {
		pusher = sources.NewWebhookPusher(cfg.PlatformWebhookURL, store, logger)
	}

	trigger := func() error {
		if pusher == nil {
			return fmt.Errorf("PLATFORM_WEBHOOK_URL is not set")
		}
		return pusher.PushAll(context.Background())
	}

	handlers := sources.NewHandlers(store, reg, trigger)
	srv := httppkg.NewServer(cfg.HTTPPort, logger, handlers)

	if pusher != nil && cfg.WebhookInterval > 0 {
		go pusher.RunPeriodic(ctx, cfg.WebhookInterval)
	}

	return &App{cfg: cfg, logger: logger, server: srv}, nil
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
		return err
	}
}

func ResolveScenariosPath(explicit string) string {
	if explicit != "" {
		return explicit
	}
	return filepath.Join("scenarios", "scenarios.json")
}

func loadDataset(seedPath string) (sources.Dataset, error) {
	if seedPath == "" {
		return sources.DefaultSeed(), nil
	}
	dataset, err := sources.LoadDatasetFile(seedPath)
	if err != nil {
		return sources.Dataset{}, fmt.Errorf("load seed from %s: %w", seedPath, err)
	}
	return dataset, nil
}
