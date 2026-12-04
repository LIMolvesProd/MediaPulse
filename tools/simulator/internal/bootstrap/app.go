package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"

	"github.com/jackc/pgx/v5/pgxpool"

	"mediapulse/tools/simulator/internal/bank"
	"mediapulse/tools/simulator/internal/config"
	"mediapulse/tools/simulator/internal/scenarios"
	"mediapulse/tools/simulator/internal/sources"
	httppkg "mediapulse/tools/simulator/internal/transport/http"
)

type App struct {
	cfg    *config.Config
	logger *slog.Logger
	server *httppkg.Server
	pool   *pgxpool.Pool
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

	sourcesHandlers := sources.NewHandlers(store, reg, trigger)

	bankStore, pool, err := openBankStore(ctx, cfg, logger)
	if err != nil {
		return nil, err
	}
	bankSvc := bank.NewService(bankStore)
	if err := bankSvc.EnsureSeedAccount(ctx, cfg.BankSeedAccountID, cfg.BankSeedBalanceKop); err != nil {
		if pool != nil {
			pool.Close()
		}
		return nil, fmt.Errorf("seed bank account: %w", err)
	}
	if cfg.PaymentsBankWebhookURL != "" && cfg.BankWebhookSecret != "" {
		bankSvc.SetNotifier(bank.NewNotifierWithDelay(cfg.PaymentsBankWebhookURL, cfg.BankWebhookSecret, cfg.BankWebhookDelay, logger))
		logger.Info("bank→payments webhook enabled", "url", cfg.PaymentsBankWebhookURL, "delay", cfg.BankWebhookDelay)
	} else {
		logger.Info("bank→payments webhook disabled; set PAYMENTS_BANK_WEBHOOK_URL and BANK_WEBHOOK_SECRET")
	}
	bankHandlers := bank.NewHandlers(bankSvc)

	ready := func(c context.Context) error {
		return bankSvc.Ping(c)
	}
	srv := httppkg.NewServer(cfg.HTTPPort, logger, sourcesHandlers, bankHandlers, ready)

	if pusher != nil && cfg.WebhookInterval > 0 {
		go pusher.RunPeriodic(ctx, cfg.WebhookInterval)
	}

	return &App{cfg: cfg, logger: logger, server: srv, pool: pool}, nil
}

func openBankStore(ctx context.Context, cfg *config.Config, logger *slog.Logger) (bank.Store, *pgxpool.Pool, error) {
	if cfg.DatabaseURL == "" {
		logger.Warn("DATABASE_URL is empty; bank uses in-memory store")
		return bank.NewMemoryStore(), nil, nil
	}
	if cfg.RunMigrations {
		if err := bank.RunMigrations(cfg.DatabaseURL); err != nil {
			return nil, nil, fmt.Errorf("bank migrations: %w", err)
		}
		logger.Info("bank database migrations applied")
	}
	pool, err := bank.NewPool(ctx, cfg.DatabaseURL, cfg.DBMaxConns, cfg.DBMinConns)
	if err != nil {
		return nil, nil, err
	}
	return bank.NewPostgresStore(pool), pool, nil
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
		err := a.server.Shutdown(shutdownCtx)
		if a.pool != nil {
			a.pool.Close()
		}
		return err
	case err := <-errCh:
		if a.pool != nil {
			a.pool.Close()
		}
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
