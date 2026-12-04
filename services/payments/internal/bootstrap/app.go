package bootstrap

import (
	"context"
	"fmt"
	"log/slog"

	goredis "github.com/redis/go-redis/v9"

	"mediapulse/services/payments/internal/adapters/bank"
	"mediapulse/services/payments/internal/adapters/postgres"
	"mediapulse/services/payments/internal/adapters/platform"
	redisadapter "mediapulse/services/payments/internal/adapters/redis"
	"mediapulse/services/payments/internal/config"
	"mediapulse/services/payments/internal/payment/application"
	"mediapulse/services/payments/internal/payment/saga"
	httppkg "mediapulse/services/payments/internal/transport/http"
)

type App struct {
	cfg         *config.Config
	logger      *slog.Logger
	server      *httppkg.Server
	db          *postgres.Pool
	redisClient *goredis.Client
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

	var (
		cache       application.IdempotencyCache
		redisClient *goredis.Client
	)
	if cfg.RedisURL != "" {
		client, err := redisadapter.NewClient(cfg.RedisURL)
		if err != nil {
			db.Close()
			return nil, fmt.Errorf("redis: %w", err)
		}
		if err := client.Ping(ctx).Err(); err != nil {
			_ = client.Close()
			logger.Warn("redis unavailable at startup; continuing without cache", "error", err)
		} else {
			redisClient = client
			cache = redisadapter.NewIdempotencyCache(client, cfg.IdempotencyCacheTTL)
			logger.Info("redis idempotency cache enabled")
		}
	} else {
		logger.Info("REDIS_URL empty; idempotency cache disabled")
	}

	paymentRepo := postgres.NewPaymentRepo(db.Pgx())
	sagaRepo := postgres.NewSagaRepo(db.Pgx())
	payments := application.NewService(paymentRepo, cache, logger)

	if cfg.BankBaseURL != "" && cfg.PlatformBaseURL != "" && cfg.PlatformPurchaseToken != "" {
		timeout := cfg.BankTimeout
		if timeout <= 0 {
			timeout = cfg.HTTPClientTimeout
		}
		rawBank := bank.SagaClient{Client: bank.NewClient(cfg.BankBaseURL, timeout)}
		bankClient := bank.NewResilientClient(rawBank, bank.ResilienceConfig{
			Timeout:          timeout,
			MaxConcurrent:    cfg.BankMaxConcurrent,
			FailureThreshold: cfg.BankCBFailureThreshold,
			SuccessThreshold: cfg.BankCBSuccessThreshold,
			OpenTimeout:      cfg.BankCBOpenTimeout,
		})
		platformClient := platform.NewClient(cfg.PlatformBaseURL, cfg.PlatformPurchaseToken, cfg.HTTPClientTimeout)
		runner := saga.NewRunner(paymentRepo, sagaRepo, bankClient, platformClient, logger)
		payments.SetPurchaseRunner(saga.PurchaseAdapter{Runner: runner})
		logger.Info("purchase saga enabled",
			"bank", cfg.BankBaseURL,
			"platform", cfg.PlatformBaseURL,
			"bank_timeout", timeout,
			"bank_max_concurrent", cfg.BankMaxConcurrent,
		)
	} else {
		logger.Info("purchase saga disabled; set BANK_BASE_URL, PLATFORM_BASE_URL, PLATFORM_PURCHASE_TOKEN")
	}

	if cfg.BankWebhookSecret != "" {
		payments.SetBankWebhook(cfg.BankWebhookSecret, postgres.NewWebhookInboxRepo(db.Pgx()), sagaRepo)
		logger.Info("bank webhook receiver enabled")
	} else {
		logger.Info("BANK_WEBHOOK_SECRET empty; POST /webhooks/bank disabled")
	}

	handlers := httppkg.NewHandlers(db.Ping, payments)
	srv := httppkg.NewServer(cfg.HTTPPort, logger, handlers)

	return &App{
		cfg:         cfg,
		logger:      logger,
		server:      srv,
		db:          db,
		redisClient: redisClient,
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
			a.closeDeps()
			return fmt.Errorf("http shutdown: %w", err)
		}
		a.closeDeps()
		return nil
	case err := <-errCh:
		a.closeDeps()
		return fmt.Errorf("server error: %w", err)
	}
}

func (a *App) closeDeps() {
	if a.redisClient != nil {
		_ = a.redisClient.Close()
	}
	a.db.Close()
}
