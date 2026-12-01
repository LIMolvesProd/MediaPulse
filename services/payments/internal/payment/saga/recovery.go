package saga

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
)

type RecoveryWorker struct {
	runner     *Runner
	store      RecoveryStore
	workerID   string
	batchSize  int
	lockFor    time.Duration
	pollEvery  time.Duration
	maxAttempts int
	baseDelay  time.Duration
	log        *slog.Logger
	now        func() time.Time
}

func NewRecoveryWorker(
	runner *Runner,
	store RecoveryStore,
	workerID string,
	batchSize int,
	lockFor, pollEvery time.Duration,
	maxAttempts int,
	baseDelay time.Duration,
	log *slog.Logger,
) *RecoveryWorker {
	if log == nil {
		log = slog.Default()
	}
	if batchSize <= 0 {
		batchSize = 20
	}
	if lockFor <= 0 {
		lockFor = time.Minute
	}
	if pollEvery <= 0 {
		pollEvery = 2 * time.Second
	}
	if maxAttempts <= 0 {
		maxAttempts = 5
	}
	if baseDelay <= 0 {
		baseDelay = 2 * time.Second
	}
	if workerID == "" {
		workerID = "saga-" + uuid.NewString()
	}
	return &RecoveryWorker{
		runner:      runner,
		store:       store,
		workerID:    workerID,
		batchSize:   batchSize,
		lockFor:     lockFor,
		pollEvery:   pollEvery,
		maxAttempts: maxAttempts,
		baseDelay:   baseDelay,
		log:         log,
		now:         func() time.Time { return time.Now().UTC() },
	}
}

func (w *RecoveryWorker) Run(ctx context.Context) error {
	ticker := time.NewTicker(w.pollEvery)
	defer ticker.Stop()

	for {
		if err := w.Tick(ctx); err != nil {
			w.log.Warn("saga recovery tick failed", "error", err, "worker_id", w.workerID)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (w *RecoveryWorker) Tick(ctx context.Context) error {
	if w.runner == nil || !w.runner.Enabled() {
		return nil
	}
	claims, err := w.store.ClaimForRecovery(ctx, w.workerID, w.batchSize, w.lockFor)
	if err != nil {
		return err
	}
	for _, claim := range claims {
		if err := w.handle(ctx, claim); err != nil {
			w.log.Warn("saga recovery item failed",
				"payment_id", claim.Payment.ID,
				"attempts", claim.Attempts,
				"error", err,
			)
		}
	}
	return nil
}

func (w *RecoveryWorker) handle(ctx context.Context, claim RecoveryClaim) error {
	paymentID := claim.Payment.ID

	if claim.Attempts > w.maxAttempts {
		payment, _, err := w.runner.Compensate(ctx, paymentID)
		if err != nil {
			_ = w.store.ScheduleRetry(ctx, paymentID, w.now().Add(backoff(w.baseDelay, claim.Attempts)))
			return err
		}
		if err := w.store.ClearLock(ctx, paymentID); err != nil {
			return err
		}
		w.log.Info("saga compensated",
			"payment_id", paymentID,
			"state", payment.State,
			"attempts", claim.Attempts,
		)
		return nil
	}

	payment, _, err := w.runner.Run(ctx, paymentID)
	if err == nil {
		if clearErr := w.store.ClearLock(ctx, paymentID); clearErr != nil {
			return clearErr
		}
		w.log.Info("saga recovered", "payment_id", paymentID, "state", payment.State)
		return nil
	}

	if errors.Is(err, ErrStopped) && isTerminal(payment.State) {
		return w.store.ClearLock(ctx, paymentID)
	}

	next := w.now().Add(backoff(w.baseDelay, claim.Attempts))
	if schedErr := w.store.ScheduleRetry(ctx, paymentID, next); schedErr != nil {
		return schedErr
	}
	w.log.Info("saga retry scheduled",
		"payment_id", paymentID,
		"attempts", claim.Attempts,
		"next_attempt_at", next,
		"error", err,
	)
	return nil
}

func backoff(base time.Duration, attempts int) time.Duration {
	if attempts < 1 {
		attempts = 1
	}
	d := base
	for i := 1; i < attempts; i++ {
		if d > 5*time.Minute/2 {
			return 5 * time.Minute
		}
		d *= 2
	}
	if d > 5*time.Minute {
		return 5 * time.Minute
	}
	return d
}
