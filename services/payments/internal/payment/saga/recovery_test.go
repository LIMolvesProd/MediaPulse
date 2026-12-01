package saga

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"mediapulse/services/payments/internal/payment/domain"
)

type memRecovery struct {
	claims   []RecoveryClaim
	retries  []time.Time
	cleared  int
	schedule error
}

func (m *memRecovery) ClaimForRecovery(context.Context, string, int, time.Duration) ([]RecoveryClaim, error) {
	out := m.claims
	m.claims = nil
	return out, nil
}
func (m *memRecovery) ScheduleRetry(_ context.Context, _ uuid.UUID, next time.Time) error {
	m.retries = append(m.retries, next)
	return m.schedule
}
func (m *memRecovery) ClearLock(context.Context, uuid.UUID) error {
	m.cleared++
	return nil
}

func TestRecoveryWorkerSchedulesRetryThenCompensates(t *testing.T) {
	paymentID := uuid.New()
	authOp := uuid.New()
	voidOp := uuid.New()

	bank := &fakeBank{
		authorize: func(string) (BankOperation, error) {
			return BankOperation{}, errors.New("still down")
		},
		capture: func(string) (BankOperation, error) { return BankOperation{}, nil },
		void: func(string) (BankOperation, error) {
			return BankOperation{OperationID: voidOp.String(), Status: "succeeded"}, nil
		},
	}
	step := string(StepAuthorize)
	payments := &memPayments{p: domain.Payment{
		ID: paymentID, OrderID: uuid.New(), AmountKopecks: 1, Currency: domain.CurrencyRUB,
		State: domain.StateHeld, BankAccountID: "acct", LastConfirmedStep: &step,
	}}
	steps := &memSteps{data: map[StepName]Step{
		StepAuthorize: {PaymentID: paymentID, Step: StepAuthorize, Status: StatusSucceeded, ExternalRef: authOp.String(), IdempotencyKey: StepKey(paymentID, StepAuthorize)},
	}}
	runner := NewRunner(payments, steps, bank, &fakePlatform{}, nil)
	store := &memRecovery{claims: []RecoveryClaim{{Payment: payments.p, Attempts: 2}}}
	w := NewRecoveryWorker(runner, store, "w", 10, time.Minute, time.Second, 5, time.Second, nil)

	if err := w.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(store.retries) != 1 || store.cleared != 0 {
		t.Fatalf("retries=%v cleared=%d", store.retries, store.cleared)
	}

	store.claims = []RecoveryClaim{{Payment: payments.p, Attempts: 6}}
	if err := w.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if payments.p.State != domain.StateVoided || store.cleared != 1 {
		t.Fatalf("state=%s cleared=%d", payments.p.State, store.cleared)
	}
}
