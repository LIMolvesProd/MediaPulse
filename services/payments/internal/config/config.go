package config

import (
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/go-playground/validator/v10"
)

type Config struct {
	HTTPPort        string        `env:"HTTP_PORT" envDefault:"8080" validate:"required"`
	LogLevel        string        `env:"LOG_LEVEL" envDefault:"info" validate:"oneof=debug info warn error"`
	ShutdownTimeout time.Duration `env:"SHUTDOWN_TIMEOUT" envDefault:"10s"`

	DatabaseURL       string        `env:"DATABASE_URL" validate:"required,url"`
	RunMigrations     bool          `env:"RUN_MIGRATIONS" envDefault:"true"`
	DBMaxConns        int32         `env:"DB_MAX_CONNS" envDefault:"10" validate:"min=1"`
	DBMinConns        int32         `env:"DB_MIN_CONNS" envDefault:"2" validate:"min=0"`
	DBMaxConnLifetime  time.Duration `env:"DB_MAX_CONN_LIFETIME" envDefault:"30m"`
	DBMaxConnIdleTime time.Duration `env:"DB_MAX_CONN_IDLE_TIME" envDefault:"5m"`

	// RedisURL enables optional idempotency response cache. Empty disables cache.
	RedisURL            string        `env:"REDIS_URL"`
	IdempotencyCacheTTL time.Duration `env:"IDEMPOTENCY_CACHE_TTL" envDefault:"24h"`

	BankBaseURL           string        `env:"BANK_BASE_URL"`
	PlatformBaseURL       string        `env:"PLATFORM_BASE_URL"`
	PlatformPurchaseToken string        `env:"PLATFORM_PURCHASE_TOKEN"`
	HTTPClientTimeout     time.Duration `env:"HTTP_CLIENT_TIMEOUT" envDefault:"5s"`
	BankWebhookSecret     string        `env:"BANK_WEBHOOK_SECRET"`

	
	BankTimeout              time.Duration `env:"BANK_TIMEOUT" envDefault:"3s"`
	BankMaxConcurrent        int64         `env:"BANK_MAX_CONCURRENT" envDefault:"8" validate:"min=1"`
	BankCBFailureThreshold   int           `env:"BANK_CB_FAILURE_THRESHOLD" envDefault:"5" validate:"min=1"`
	BankCBSuccessThreshold   int           `env:"BANK_CB_SUCCESS_THRESHOLD" envDefault:"2" validate:"min=1"`
	BankCBOpenTimeout        time.Duration `env:"BANK_CB_OPEN_TIMEOUT" envDefault:"30s"`

	// Worker / outbox / saga recovery (4.2–4.3).
	WorkerID                 string        `env:"WORKER_ID"`
	KafkaBrokers             []string      `env:"KAFKA_BROKERS" envSeparator:","`
	KafkaTopicPaymentEvents  string        `env:"KAFKA_TOPIC_PAYMENT_EVENTS" envDefault:"payments.payment-state-changed"`
	OutboxBatchSize          int           `env:"OUTBOX_BATCH_SIZE" envDefault:"50" validate:"min=1"`
	OutboxLockDuration       time.Duration `env:"OUTBOX_LOCK_DURATION" envDefault:"30s"`
	OutboxPollInterval       time.Duration `env:"OUTBOX_POLL_INTERVAL" envDefault:"1s"`
	SagaRecoveryBatchSize    int           `env:"SAGA_RECOVERY_BATCH_SIZE" envDefault:"20" validate:"min=1"`
	SagaRecoveryLockDuration time.Duration `env:"SAGA_RECOVERY_LOCK_DURATION" envDefault:"60s"`
	SagaRecoveryPollInterval time.Duration `env:"SAGA_RECOVERY_POLL_INTERVAL" envDefault:"2s"`
	SagaMaxAttempts          int           `env:"SAGA_MAX_ATTEMPTS" envDefault:"5" validate:"min=1"`
	SagaRetryBaseDelay       time.Duration `env:"SAGA_RETRY_BASE_DELAY" envDefault:"2s"`
}

func Load() (*Config, error) {
	cfg := &Config{}
	if err := env.Parse(cfg); err != nil {
		return nil, fmt.Errorf("parse env: %w", err)
	}
	cfg.KafkaBrokers = cleanBrokers(cfg.KafkaBrokers)

	if err := validator.New().Struct(cfg); err != nil {
		return nil, fmt.Errorf("validate config: %w", err)
	}

	return cfg, nil
}

func cleanBrokers(in []string) []string {
	out := make([]string, 0, len(in))
	for _, b := range in {
		b = strings.TrimSpace(b)
		if b != "" {
			out = append(out, b)
		}
	}
	return out
}

func ParseLogLevel(level string) slog.Level {
	switch level {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
