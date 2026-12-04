package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"mediapulse/services/payments/internal/adapters/bank"
	"mediapulse/services/payments/internal/adapters/kafka"
	"mediapulse/services/payments/internal/adapters/platform"
	"mediapulse/services/payments/internal/adapters/postgres"
	"mediapulse/services/payments/internal/config"
	"mediapulse/services/payments/internal/outbox"
	"mediapulse/services/payments/internal/payment/saga"
)

type WorkerApp struct {
	cfg      *config.Config
	logger   *slog.Logger
	db       *postgres.Pool
	kafka    *kafka.Publisher
	outbox   *outbox.Worker
	recovery *saga.RecoveryWorker
}

func NewWorker(ctx context.Context, cfg *config.Config, logger *slog.Logger) (*WorkerApp, error) {
	if len(cfg.KafkaBrokers) == 0 {
		return nil, fmt.Errorf("KAFKA_BROKERS is required for the worker")
	}
	if cfg.BankBaseURL == "" || cfg.PlatformBaseURL == "" || cfg.PlatformPurchaseToken == "" {
		return nil, fmt.Errorf("BANK_BASE_URL, PLATFORM_BASE_URL and PLATFORM_PURCHASE_TOKEN are required for saga recovery")
	}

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

	publisher, err := kafka.NewPublisher(cfg.KafkaBrokers, cfg.KafkaTopicPaymentEvents)
	if err != nil {
		db.Close()
		return nil, err
	}

	paymentRepo := postgres.NewPaymentRepo(db.Pgx())
	outboxRepo := postgres.NewOutboxRepo(db.Pgx())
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
	runner := saga.NewRunner(paymentRepo, postgres.NewSagaRepo(db.Pgx()), bankClient, platformClient, logger)

	workerID := cfg.WorkerID
	outboxWorker := outbox.NewWorker(
		outboxRepo,
		publisher,
		workerID,
		cfg.OutboxBatchSize,
		cfg.OutboxLockDuration,
		cfg.OutboxPollInterval,
		logger,
	)
	recoveryWorker := saga.NewRecoveryWorker(
		runner,
		paymentRepo,
		workerID,
		cfg.SagaRecoveryBatchSize,
		cfg.SagaRecoveryLockDuration,
		cfg.SagaRecoveryPollInterval,
		cfg.SagaMaxAttempts,
		cfg.SagaRetryBaseDelay,
		logger,
	)

	return &WorkerApp{
		cfg:      cfg,
		logger:   logger,
		db:       db,
		kafka:    publisher,
		outbox:   outboxWorker,
		recovery: recoveryWorker,
	}, nil
}

func (a *WorkerApp) Run(ctx context.Context) error {
	var wg sync.WaitGroup
	errCh := make(chan error, 2)

	wg.Add(2)
	go func() {
		defer wg.Done()
		a.logger.Info("outbox publisher started", "topic", a.cfg.KafkaTopicPaymentEvents)
		if err := a.outbox.Run(ctx); err != nil && ctx.Err() == nil {
			errCh <- fmt.Errorf("outbox worker: %w", err)
		}
	}()
	go func() {
		defer wg.Done()
		a.logger.Info("saga recovery started", "max_attempts", a.cfg.SagaMaxAttempts)
		if err := a.recovery.Run(ctx); err != nil && ctx.Err() == nil {
			errCh <- fmt.Errorf("saga recovery: %w", err)
		}
	}()

	select {
	case <-ctx.Done():
		wg.Wait()
		a.closeDeps()
		return nil
	case err := <-errCh:
		a.closeDeps()
		return err
	}
}

func (a *WorkerApp) closeDeps() {
	if a.kafka != nil {
		_ = a.kafka.Close()
	}
	a.db.Close()
}
