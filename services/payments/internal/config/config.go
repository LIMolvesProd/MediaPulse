package config

import (
	"fmt"
	"log/slog"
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
