package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"mediapulse/tools/simulator/internal/bootstrap"
	"mediapulse/tools/simulator/internal/config"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config", "error", err)
		os.Exit(1)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: config.ParseLogLevel(cfg.LogLevel),
	}))
	logger.Info("simulator starting",
		"http_port", cfg.HTTPPort,
		"default_scenario", cfg.DefaultScenario,
		"seed_path", cfg.SeedPath,
		"bank_database_configured", cfg.DatabaseURL != "",
		"webhook_configured", cfg.PlatformWebhookURL != "",
	)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	scenariosPath := bootstrap.ResolveScenariosPath(os.Getenv("SCENARIOS_PATH"))
	app, err := bootstrap.New(ctx, cfg, logger, scenariosPath)
	if err != nil {
		logger.Error("bootstrap failed", "error", err)
		os.Exit(1)
	}

	if err := app.Run(ctx); err != nil {
		logger.Error("app failed", "error", err)
		os.Exit(1)
	}
	logger.Info("simulator stopped")
}
