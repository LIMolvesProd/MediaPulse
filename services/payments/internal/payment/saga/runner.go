package saga

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"mediapulse/services/payments/internal/payment/domain"
)

var (
	ErrNotConfigured = errors.New("purchase saga is not configured")
	ErrStopped       = errors.New("purchase saga stopped")
)

type Runner struct {
	payments PaymentStore
	steps    StepStore
	bank     BankClient
	platform PlatformClient
	log      *slog.Logger
	now      func() time.Time
}

func NewRunner(payments PaymentStore, steps StepStore, bank BankClient, platform PlatformClient, log *slog.Logger) *Runner {
	if log == nil {
		log = slog.Default()
	}
	return &Runner{
		payments: payments,
		steps:    steps,
		bank:     bank,
		platform: platform,
		log:      log,
		now:      func() time.Time { return time.Now().UTC() },
	}
}

func (r *Runner) Enabled() bool {
	return r != nil && r.bank != nil && r.platform != nil
}

// Run continues the happy-path purchase until completed, declined, or an unknown outcome.
func (r *Runner) Run(ctx context.Context, paymentID uuid.UUID) (domain.Payment, []Step, error) {
	if !r.Enabled() {
		return domain.Payment{}, nil, ErrNotConfigured
	}

	payment, err := r.payments.GetByID(ctx, paymentID)
	if err != nil {
		return domain.Payment{}, nil, err
	}

	existing, err := r.steps.List(ctx, paymentID)
	if err != nil {
		return domain.Payment{}, nil, err
	}
	byName := map[StepName]Step{}
	for _, step := range existing {
		byName[step.Step] = step
	}

	var authorizeRef string
	if step, ok := byName[StepAuthorize]; ok && step.Status == StatusSucceeded {
		authorizeRef = step.ExternalRef
	}

	for _, name := range HappyPath {
		if step, ok := byName[name]; ok {
			switch step.Status {
			case StatusSucceeded:
				continue
			case StatusDeclined:
				return payment, mapValues(byName), fmt.Errorf("%w: %s declined", ErrStopped, name)
			case StatusUnknown, StatusFailed:
				return payment, mapValues(byName), fmt.Errorf("%w: %s is %s", ErrStopped, name, step.Status)
			}
		}

		step, pay, runErr := r.runStep(ctx, payment, name, authorizeRef)
		_ = r.steps.Upsert(ctx, step)
		byName[name] = step
		payment = pay

		if runErr != nil || step.Status != StatusSucceeded {
			if step.Status == StatusSucceeded {
				return payment, mapValues(byName), runErr
			}
			if step.Status == StatusDeclined {
				return payment, mapValues(byName), fmt.Errorf("%w: %s declined", ErrStopped, name)
			}
			return payment, mapValues(byName), fmt.Errorf("%w: %s: %v", ErrStopped, name, runErr)
		}
		if name == StepAuthorize {
			authorizeRef = step.ExternalRef
		}
	}

	return payment, mapValues(byName), nil
}

func (r *Runner) runStep(ctx context.Context, payment domain.Payment, name StepName, authorizeRef string) (Step, domain.Payment, error) {
	key := StepKey(payment.ID, name)
	step := Step{
		PaymentID:      payment.ID,
		Step:           name,
		IdempotencyKey: key,
		ConfirmedAt:    r.now(),
	}

	switch name {
	case StepAuthorize:
		op, err := r.bank.Authorize(ctx, key, payment.BankAccountID, payment.AmountKopecks, payment.Currency)
		if err != nil {
			step.Status = StatusUnknown
			step.Detail = err.Error()
			return step, payment, err
		}
		step.ExternalRef = op.OperationID
		if op.Status != "succeeded" {
			step.Status = StatusDeclined
			step.Detail = "bank authorize " + op.Status
			updated, _ := r.payments.UpdateState(ctx, payment.ID, domain.StateDeclined, nil)
			return step, prefer(updated, payment), nil
		}
		step.Status = StatusSucceeded
		updated, err := r.payments.UpdateState(ctx, payment.ID, domain.StateHeld, stepNamePtr(StepAuthorize))
		return step, prefer(updated, payment), err

	case StepReserve:
		if err := r.platform.Reserve(ctx, key, payment.OrderID, payment.ID); err != nil {
			step.Status = StatusUnknown
			step.Detail = err.Error()
			return step, payment, err
		}
		step.Status = StatusSucceeded
		updated, err := r.payments.UpdateState(ctx, payment.ID, domain.StateHeld, stepNamePtr(StepReserve))
		return step, prefer(updated, payment), err

	case StepCapture:
		authID, err := uuid.Parse(authorizeRef)
		if err != nil {
			step.Status = StatusFailed
			step.Detail = "missing authorize operation id"
			return step, payment, err
		}
		op, err := r.bank.Capture(ctx, key, authID)
		if err != nil {
			step.Status = StatusUnknown
			step.Detail = err.Error()
			return step, payment, err
		}
		step.ExternalRef = op.OperationID
		if op.Status != "succeeded" {
			step.Status = StatusDeclined
			step.Detail = "bank capture " + op.Status
			return step, payment, nil
		}
		step.Status = StatusSucceeded
		updated, err := r.payments.UpdateState(ctx, payment.ID, domain.StateCaptured, stepNamePtr(StepCapture))
		return step, prefer(updated, payment), err

	case StepActivate:
		if err := r.platform.Activate(ctx, key, payment.OrderID, payment.ID); err != nil {
			step.Status = StatusUnknown
			step.Detail = err.Error()
			return step, payment, err
		}
		step.Status = StatusSucceeded
		updated, err := r.payments.UpdateState(ctx, payment.ID, domain.StateCaptured, stepNamePtr(StepActivate))
		return step, prefer(updated, payment), err
	default:
		step.Status = StatusFailed
		step.Detail = "unknown step"
		return step, payment, fmt.Errorf("unknown step %s", name)
	}
}

func stepNamePtr(s StepName) *string {
	v := string(s)
	return &v
}

func prefer(updated domain.Payment, fallback domain.Payment) domain.Payment {
	if updated.ID != uuid.Nil {
		return updated
	}
	return fallback
}

func mapValues(in map[StepName]Step) []Step {
	out := make([]Step, 0, len(HappyPath))
	for _, name := range HappyPath {
		if step, ok := in[name]; ok {
			out = append(out, step)
		}
	}
	return out
}
