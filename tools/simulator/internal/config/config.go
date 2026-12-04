package config

import (
	"fmt"
	"log/slog"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/go-playground/validator/v10"
)

type Config struct {
	HTTPPort           string        `env:"HTTP_PORT" envDefault:"8090" validate:"required"`
	LogLevel           string        `env:"LOG_LEVEL" envDefault:"info" validate:"oneof=debug info warn error"`
	ShutdownTimeout    time.Duration `env:"SHUTDOWN_TIMEOUT" envDefault:"10s"`
	DefaultScenario    string        `env:"DEFAULT_SCENARIO" envDefault:"ok"`
	PlatformWebhookURL string        `env:"PLATFORM_WEBHOOK_URL"`
	WebhookInterval    time.Duration `env:"WEBHOOK_INTERVAL" envDefault:"0s"`
	SeedPath           string        `env:"SEED_PATH"`

	DatabaseURL        string `env:"DATABASE_URL"`
	RunMigrations      bool   `env:"RUN_MIGRATIONS" envDefault:"false"`
	DBMaxConns         int32  `env:"DB_MAX_CONNS" envDefault:"10"`
	DBMinConns         int32  `env:"DB_MIN_CONNS" envDefault:"1"`
	BankSeedAccountID  string `env:"BANK_SEED_ACCOUNT_ID" envDefault:"acct-demo"`
	BankSeedBalanceKop int64  `env:"BANK_SEED_BALANCE_KOPECKS" envDefault:"1000000"`


	PaymentsBankWebhookURL string        `env:"PAYMENTS_BANK_WEBHOOK_URL"`
	BankWebhookSecret      string        `env:"BANK_WEBHOOK_SECRET"`
	BankWebhookDelay       time.Duration `env:"BANK_WEBHOOK_DELAY" envDefault:"0s"`
}

func Load() (*Config, error) {
	cfg := &Config{}
	if err := env.Parse(cfg); err != nil {
		return nil, fmt.Errorf("parse env: %w", err)
	}
	if err := validator.New().Struct(cfg); err != nil {
		return nil, fmt.Errorf("validate config: %w", err)
	}
	return cfg, nil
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
