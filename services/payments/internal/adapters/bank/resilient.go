package bank

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/sync/semaphore"

	"mediapulse/services/payments/internal/payment/saga"
)

// ResilientClient wraps a saga.BankClient with timeout, concurrency limit and circuit breaker.
type ResilientClient struct {
	inner   saga.BankClient
	sem     *semaphore.Weighted
	breaker *Breaker
	timeout time.Duration
}

type ResilienceConfig struct {
	Timeout          time.Duration
	MaxConcurrent    int64
	FailureThreshold int
	SuccessThreshold int
	OpenTimeout      time.Duration
}

func NewResilientClient(inner saga.BankClient, cfg ResilienceConfig) *ResilientClient {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 5 * time.Second
	}
	if cfg.MaxConcurrent <= 0 {
		cfg.MaxConcurrent = 8
	}
	return &ResilientClient{
		inner:   inner,
		sem:     semaphore.NewWeighted(cfg.MaxConcurrent),
		breaker: NewBreaker(cfg.FailureThreshold, cfg.SuccessThreshold, cfg.OpenTimeout),
		timeout: cfg.Timeout,
	}
}

func (c *ResilientClient) Authorize(ctx context.Context, key, accountID string, amountKopecks int64, currency string) (saga.BankOperation, error) {
	var out saga.BankOperation
	err := c.do(ctx, func(ctx context.Context) error {
		var err error
		out, err = c.inner.Authorize(ctx, key, accountID, amountKopecks, currency)
		return err
	})
	return out, err
}

func (c *ResilientClient) Capture(ctx context.Context, key string, authorizeOperationID uuid.UUID) (saga.BankOperation, error) {
	var out saga.BankOperation
	err := c.do(ctx, func(ctx context.Context) error {
		var err error
		out, err = c.inner.Capture(ctx, key, authorizeOperationID)
		return err
	})
	return out, err
}

func (c *ResilientClient) Void(ctx context.Context, key string, authorizeOperationID uuid.UUID) (saga.BankOperation, error) {
	var out saga.BankOperation
	err := c.do(ctx, func(ctx context.Context) error {
		var err error
		out, err = c.inner.Void(ctx, key, authorizeOperationID)
		return err
	})
	return out, err
}

func (c *ResilientClient) Refund(ctx context.Context, key string, captureOperationID uuid.UUID) (saga.BankOperation, error) {
	var out saga.BankOperation
	err := c.do(ctx, func(ctx context.Context) error {
		var err error
		out, err = c.inner.Refund(ctx, key, captureOperationID)
		return err
	})
	return out, err
}

func (c *ResilientClient) FindByIdempotencyKey(ctx context.Context, key string) (saga.BankOperation, error) {
	var out saga.BankOperation
	err := c.do(ctx, func(ctx context.Context) error {
		var err error
		out, err = c.inner.FindByIdempotencyKey(ctx, key)
		return err
	})
	return out, err
}

func (c *ResilientClient) GetOperation(ctx context.Context, operationID uuid.UUID) (saga.BankOperation, error) {
	var out saga.BankOperation
	err := c.do(ctx, func(ctx context.Context) error {
		getter, ok := c.inner.(interface {
			GetOperation(context.Context, uuid.UUID) (saga.BankOperation, error)
		})
		if !ok {
			return fmt.Errorf("bank client does not support GetOperation")
		}
		var err error
		out, err = getter.GetOperation(ctx, operationID)
		return err
	})
	return out, err
}

func (c *ResilientClient) do(ctx context.Context, fn func(context.Context) error) error {
	if err := c.breaker.Allow(); err != nil {
		return fmt.Errorf("%w: %w", saga.ErrTemporary, err)
	}
	if err := c.sem.Acquire(ctx, 1); err != nil {
		return fmt.Errorf("%w: acquire bank slot: %v", saga.ErrTemporary, err)
	}
	defer c.sem.Release(1)

	callCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	err := fn(callCtx)
	if errors.Is(err, saga.ErrBankOperationNotFound) {
		return err
	}
	if err != nil {
		if isBankTemporary(err) {
			c.breaker.Failure()
			if errors.Is(err, saga.ErrTemporary) {
				return err
			}
			return fmt.Errorf("%w: %w", saga.ErrTemporary, err)
		}
		// The bank answered with a definitive 4xx. It is reachable, so this
		// must not open the circuit: only outages and timeouts do.
		c.breaker.Success()
		return err
	}
	c.breaker.Success()
	return nil
}

func isBankTemporary(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || errors.Is(err, ErrCircuitOpen) {
		return true
	}
	if errors.Is(err, saga.ErrTemporary) {
		return true
	}
	var statusErr *StatusError
	if errors.As(err, &statusErr) {
		return statusErr.Status >= 500 || statusErr.Status == 408 || statusErr.Status == 429
	}
	msg := err.Error()
	return strings.Contains(msg, "status=500") ||
		strings.Contains(msg, "status=502") ||
		strings.Contains(msg, "status=503") ||
		strings.Contains(msg, "status=504") ||
		strings.Contains(msg, "status=408") ||
		strings.Contains(msg, "status=429") ||
		strings.Contains(msg, "timeout") ||
		strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "connection reset") ||
		strings.Contains(msg, "no such host") ||
		strings.Contains(msg, "i/o timeout")
}
