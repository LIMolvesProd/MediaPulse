package saga

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"mediapulse/services/payments/internal/payment/domain"
	"mediapulse/services/payments/internal/reconciliation"
)

var (
	ErrNotConfigured = errors.New("purchase saga is not configured")
	ErrStopped       = errors.New("purchase saga stopped")
	ErrTemporary     = errors.New("temporary bank failure")
	ErrPermanent     = errors.New("permanent bank failure")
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
// Unknown/failed steps are retried (idempotent keys); declined steps stop the saga.
func (r *Runner) Run(ctx context.Context, paymentID uuid.UUID) (domain.Payment, []Step, error) {
	if !r.Enabled() {
		return domain.Payment{}, nil, ErrNotConfigured
	}

	payment, err := r.payments.GetByID(ctx, paymentID)
	if err != nil {
		return domain.Payment{}, nil, err
	}
	if isTerminal(payment.State) {
		existing, listErr := r.steps.List(ctx, paymentID)
		return payment, existing, listErr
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
				if isBankStep(name) {
					reconciled, pay, recErr := r.reconcileBankStep(ctx, payment, step)
					if !errors.Is(recErr, reconciliation.ErrNotFound) {
						_ = r.steps.Upsert(ctx, reconciled)
						byName[name] = reconciled
						payment = pay
						if recErr != nil {
							return payment, mapValues(byName), fmt.Errorf("%w: %s: %v", ErrStopped, name, recErr)
						}
						if reconciled.Status == StatusDeclined {
							return payment, mapValues(byName), fmt.Errorf("%w: %s declined", ErrStopped, name)
						}
						if reconciled.Status == StatusSucceeded {
							if name == StepAuthorize {
								authorizeRef = reconciled.ExternalRef
							}
							continue
						}
					}
				}
				// The bank has no record of the command. Retry with the same idempotency key.
			}
		}

		step, pay, runErr := r.runStep(ctx, payment, name, authorizeRef)
		_ = r.steps.Upsert(ctx, step)
		byName[name] = step
		payment = pay

		if runErr != nil || step.Status != StatusSucceeded {
			if step.Status == StatusDeclined {
				return payment, mapValues(byName), fmt.Errorf("%w: %w: %s declined", ErrStopped, ErrPermanent, name)
			}
			if runErr != nil && IsTemporary(runErr) {
				return payment, mapValues(byName), fmt.Errorf("%w: %s: %w", ErrStopped, name, runErr)
			}
			return payment, mapValues(byName), fmt.Errorf("%w: %s: %v", ErrStopped, name, runErr)
		}
		if name == StepAuthorize {
			authorizeRef = step.ExternalRef
		}
	}

	return payment, mapValues(byName), nil
}

// Compensate cancels the package when needed and voids or refunds money after retries are exhausted.
func (r *Runner) Compensate(ctx context.Context, paymentID uuid.UUID) (domain.Payment, []Step, error) {
	if !r.Enabled() {
		return domain.Payment{}, nil, ErrNotConfigured
	}

	payment, err := r.payments.GetByID(ctx, paymentID)
	if err != nil {
		return domain.Payment{}, nil, err
	}
	if isTerminal(payment.State) {
		existing, listErr := r.steps.List(ctx, paymentID)
		return payment, existing, listErr
	}

	existing, err := r.steps.List(ctx, paymentID)
	if err != nil {
		return domain.Payment{}, nil, err
	}
	byName := map[StepName]Step{}
	for _, step := range existing {
		byName[step.Step] = step
	}

	auth, hasAuth := byName[StepAuthorize]
	reserve, hasReserve := byName[StepReserve]
	capture, hasCapture := byName[StepCapture]

	switch {
	case payment.State == domain.StateCaptured || (hasCapture && capture.Status == StatusSucceeded):
		if hasReserve && reserve.Status == StatusSucceeded {
			step, pay, runErr := r.runCancel(ctx, payment)
			_ = r.steps.Upsert(ctx, step)
			byName[StepCancel] = step
			payment = pay
			if runErr != nil || step.Status != StatusSucceeded {
				return payment, mapCompValues(byName), fmt.Errorf("%w: cancel: %v", ErrStopped, runErr)
			}
		}
		step, pay, runErr := r.runRefund(ctx, payment, capture.ExternalRef)
		_ = r.steps.Upsert(ctx, step)
		byName[StepRefund] = step
		payment = pay
		if runErr != nil || step.Status != StatusSucceeded {
			return payment, mapCompValues(byName), fmt.Errorf("%w: refund: %v", ErrStopped, runErr)
		}

	case payment.State == domain.StateHeld || (hasAuth && auth.Status == StatusSucceeded):
		if hasReserve && reserve.Status == StatusSucceeded {
			step, pay, runErr := r.runCancel(ctx, payment)
			_ = r.steps.Upsert(ctx, step)
			byName[StepCancel] = step
			payment = pay
			if runErr != nil || step.Status != StatusSucceeded {
				return payment, mapCompValues(byName), fmt.Errorf("%w: cancel: %v", ErrStopped, runErr)
			}
		}
		step, pay, runErr := r.runVoid(ctx, payment, auth.ExternalRef)
		_ = r.steps.Upsert(ctx, step)
		byName[StepVoid] = step
		payment = pay
		if runErr != nil || step.Status != StatusSucceeded {
			return payment, mapCompValues(byName), fmt.Errorf("%w: void: %v", ErrStopped, runErr)
		}

	default:
		updated, updErr := r.payments.UpdateState(ctx, payment.ID, domain.StateDeclined, nil)
		if updErr != nil {
			return payment, mapCompValues(byName), updErr
		}
		payment = prefer(updated, payment)
	}

	return payment, mapCompValues(byName), nil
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

func (r *Runner) runCancel(ctx context.Context, payment domain.Payment) (Step, domain.Payment, error) {
	key := StepKey(payment.ID, StepCancel)
	step := Step{
		PaymentID:      payment.ID,
		Step:           StepCancel,
		IdempotencyKey: key,
		ConfirmedAt:    r.now(),
	}
	if err := r.platform.Cancel(ctx, key, payment.OrderID, payment.ID); err != nil {
		step.Status = StatusUnknown
		step.Detail = err.Error()
		return step, payment, err
	}
	step.Status = StatusSucceeded
	updated, err := r.payments.UpdateState(ctx, payment.ID, payment.State, stepNamePtr(StepCancel))
	return step, prefer(updated, payment), err
}

func (r *Runner) runVoid(ctx context.Context, payment domain.Payment, authorizeRef string) (Step, domain.Payment, error) {
	key := StepKey(payment.ID, StepVoid)
	step := Step{
		PaymentID:      payment.ID,
		Step:           StepVoid,
		IdempotencyKey: key,
		ConfirmedAt:    r.now(),
	}
	authID, err := uuid.Parse(authorizeRef)
	if err != nil {
		step.Status = StatusFailed
		step.Detail = "missing authorize operation id"
		return step, payment, err
	}
	op, err := r.bank.Void(ctx, key, authID)
	if err != nil {
		step.Status = StatusUnknown
		step.Detail = err.Error()
		return step, payment, err
	}
	step.ExternalRef = op.OperationID
	if op.Status != "succeeded" {
		step.Status = StatusDeclined
		step.Detail = "bank void " + op.Status
		return step, payment, nil
	}
	step.Status = StatusSucceeded
	updated, err := r.payments.UpdateState(ctx, payment.ID, domain.StateVoided, stepNamePtr(StepVoid))
	return step, prefer(updated, payment), err
}

func (r *Runner) runRefund(ctx context.Context, payment domain.Payment, captureRef string) (Step, domain.Payment, error) {
	key := StepKey(payment.ID, StepRefund)
	step := Step{
		PaymentID:      payment.ID,
		Step:           StepRefund,
		IdempotencyKey: key,
		ConfirmedAt:    r.now(),
	}
	capID, err := uuid.Parse(captureRef)
	if err != nil {
		step.Status = StatusFailed
		step.Detail = "missing capture operation id"
		return step, payment, err
	}
	op, err := r.bank.Refund(ctx, key, capID)
	if err != nil {
		step.Status = StatusUnknown
		step.Detail = err.Error()
		return step, payment, err
	}
	step.ExternalRef = op.OperationID
	if op.Status != "succeeded" {
		step.Status = StatusDeclined
		step.Detail = "bank refund " + op.Status
		return step, payment, nil
	}
	step.Status = StatusSucceeded
	updated, err := r.payments.UpdateState(ctx, payment.ID, domain.StateRefunded, stepNamePtr(StepRefund))
	return step, prefer(updated, payment), err
}

func (r *Runner) reconcileBankStep(ctx context.Context, payment domain.Payment, step Step) (Step, domain.Payment, error) {
	op, err := reconciliation.Lookup(ctx, reconBank{r.bank}, step.ExternalRef, step.IdempotencyKey)
	if err != nil {
		if errors.Is(err, reconciliation.ErrNotFound) {
			return step, payment, err
		}
		if IsTemporary(err) {
			step.Detail = err.Error()
			return step, payment, fmt.Errorf("%w: %v", ErrTemporary, err)
		}
		step.Status = StatusFailed
		step.Detail = err.Error()
		return step, payment, fmt.Errorf("%w: %v", ErrPermanent, err)
	}
	step.ExternalRef = op.OperationID
	step.ConfirmedAt = r.now()
	switch op.Status {
	case "succeeded":
		step.Status = StatusSucceeded
		step.Detail = "confirmed by bank status API"
		switch step.Step {
		case StepAuthorize:
			updated, updErr := r.payments.UpdateState(ctx, payment.ID, domain.StateHeld, stepNamePtr(StepAuthorize))
			return step, prefer(updated, payment), updErr
		case StepCapture:
			updated, updErr := r.payments.UpdateState(ctx, payment.ID, domain.StateCaptured, stepNamePtr(StepCapture))
			return step, prefer(updated, payment), updErr
		case StepVoid:
			updated, updErr := r.payments.UpdateState(ctx, payment.ID, domain.StateVoided, stepNamePtr(StepVoid))
			return step, prefer(updated, payment), updErr
		case StepRefund:
			updated, updErr := r.payments.UpdateState(ctx, payment.ID, domain.StateRefunded, stepNamePtr(StepRefund))
			return step, prefer(updated, payment), updErr
		default:
			return step, payment, nil
		}
	case "declined":
		step.Status = StatusDeclined
		step.Detail = "declined by bank status API"
		if step.Step == StepAuthorize {
			updated, _ := r.payments.UpdateState(ctx, payment.ID, domain.StateDeclined, nil)
			return step, prefer(updated, payment), fmt.Errorf("%w: authorize declined", ErrPermanent)
		}
		return step, payment, fmt.Errorf("%w: %s declined", ErrPermanent, step.Step)
	default:
		step.Detail = "bank status " + op.Status
		return step, payment, fmt.Errorf("%w: unexpected bank status %s", ErrTemporary, op.Status)
	}
}

type reconBank struct {
	inner BankClient
}

func (b reconBank) GetOperation(ctx context.Context, id uuid.UUID) (reconciliation.Operation, error) {
	return b.mapOp(b.inner.GetOperation(ctx, id))
}

func (b reconBank) FindByIdempotencyKey(ctx context.Context, key string) (reconciliation.Operation, error) {
	return b.mapOp(b.inner.FindByIdempotencyKey(ctx, key))
}

func (b reconBank) mapOp(op BankOperation, err error) (reconciliation.Operation, error) {
	if errors.Is(err, ErrBankOperationNotFound) {
		return reconciliation.Operation{}, reconciliation.ErrNotFound
	}
	if err != nil {
		return reconciliation.Operation{}, err
	}
	return reconciliation.Operation{OperationID: op.OperationID, Status: op.Status, Type: op.Type}, nil
}

func isBankStep(name StepName) bool {
	switch name {
	case StepAuthorize, StepCapture, StepVoid, StepRefund:
		return true
	default:
		return false
	}
}

func IsTemporary(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, ErrTemporary) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled)
}

func isTerminal(state domain.State) bool {
	switch state {
	case domain.StateDeclined, domain.StateVoided, domain.StateRefunded:
		return true
	default:
		return false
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

func mapCompValues(in map[StepName]Step) []Step {
	order := []StepName{StepAuthorize, StepReserve, StepCapture, StepActivate, StepCancel, StepVoid, StepRefund}
	out := make([]Step, 0, len(order))
	for _, name := range order {
		if step, ok := in[name]; ok {
			out = append(out, step)
		}
	}
	return out
}
