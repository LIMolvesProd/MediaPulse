package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"mediapulse/services/payments/internal/bootstrap"
	"mediapulse/services/payments/internal/config"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: config.ParseLogLevel(cfg.LogLevel),
	}))
	logger.Info("payments starting",
		"http_port", cfg.HTTPPort,
		"log_level", cfg.LogLevel,
		"run_migrations", cfg.RunMigrations,
	)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	app, err := bootstrap.New(ctx, cfg, logger)
	if err != nil {
		logger.Error("bootstrap failed", "error", err)
		os.Exit(1)
	}

	if err := app.Run(ctx); err != nil {
		logger.Error("app failed", "error", err)
		os.Exit(1)
	}

	logger.Info("payments service stopped")
}