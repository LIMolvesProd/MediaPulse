package saga

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"

	"mediapulse/services/payments/internal/payment/domain"
)

func TestLostBankResponseThenIdempotentRetry(t *testing.T) {
	paymentID := uuid.New()
	authOp := uuid.New()
	capOp := uuid.New()
	var attempts atomic.Int32
	var authorizeKeys []string

	bank := &fakeBank{
		authorize: func(key string) (BankOperation, error) {
			authorizeKeys = append(authorizeKeys, key)
			n := attempts.Add(1)
			if n == 1 {
				return BankOperation{}, errors.New("i/o timeout")
			}
			return BankOperation{OperationID: authOp.String(), Status: "succeeded"}, nil
		},
		capture: func(string) (BankOperation, error) {
			return BankOperation{OperationID: capOp.String(), Status: "succeeded"}, nil
		},
		getOp: func(id uuid.UUID) (BankOperation, error) {
			return BankOperation{OperationID: id.String(), Status: "succeeded"}, nil
		},
	}
	payments := &memPayments{p: domain.Payment{
		ID: paymentID, OrderID: uuid.New(), AmountKopecks: 50_000, Currency: domain.CurrencyRUB,
		State: domain.StatePending, BankAccountID: "acct-demo",
	}}
	steps := &memSteps{}
	runner := NewRunner(payments, steps, bank, &fakePlatform{}, nil)

	_, _, err := runner.Run(context.Background(), paymentID)
	if !errors.Is(err, ErrStopped) {
		t.Fatalf("first run err=%v", err)
	}
	payment, _, err := runner.Run(context.Background(), paymentID)
	if err != nil || payment.State != domain.StateCaptured {
		t.Fatalf("retry payment=%+v err=%v", payment, err)
	}
	if attempts.Load() != 2 {
		t.Fatalf("attempts=%d", attempts.Load())
	}
	wantKey := StepKey(paymentID, StepAuthorize)
	if len(authorizeKeys) != 2 || authorizeKeys[0] != wantKey || authorizeKeys[1] != wantKey {
		t.Fatalf("idempotency keys=%v want %q twice", authorizeKeys, wantKey)
	}
}

func TestUnknownStepReconciledViaStatusAPI(t *testing.T) {
	paymentID := uuid.New()
	authOp := uuid.New()
	capOp := uuid.New()
	bank := &fakeBank{
		authorize: func(string) (BankOperation, error) {
			t.Fatal("authorize must not be called again")
			return BankOperation{}, nil
		},
		capture: func(string) (BankOperation, error) {
			return BankOperation{OperationID: capOp.String(), Status: "succeeded"}, nil
		},
		getOp: func(id uuid.UUID) (BankOperation, error) {
			if id != authOp {
				t.Fatalf("unexpected id %s", id)
			}
			return BankOperation{OperationID: id.String(), Status: "succeeded", Type: "authorize"}, nil
		},
	}
	payments := &memPayments{p: domain.Payment{
		ID: paymentID, OrderID: uuid.New(), AmountKopecks: 50_000, Currency: domain.CurrencyRUB,
		State: domain.StatePending, BankAccountID: "acct-demo",
	}}
	steps := &memSteps{data: map[StepName]Step{
		StepAuthorize: {
			PaymentID: paymentID, Step: StepAuthorize, Status: StatusUnknown,
			ExternalRef: authOp.String(), IdempotencyKey: StepKey(paymentID, StepAuthorize),
			Detail: "response lost after bank succeeded",
		},
	}}
	runner := NewRunner(payments, steps, bank, &fakePlatform{}, nil)

	payment, got, err := runner.Run(context.Background(), paymentID)
	if err != nil {
		t.Fatal(err)
	}
	if payment.State != domain.StateCaptured {
		t.Fatalf("state=%s", payment.State)
	}
	if got[0].Status != StatusSucceeded {
		t.Fatalf("authorize step=%+v", got[0])
	}
}

func TestDroppedResponseReconciledByIdempotencyKey(t *testing.T) {
	paymentID := uuid.New()
	authOp := uuid.New()
	capOp := uuid.New()
	key := StepKey(paymentID, StepAuthorize)
	var authorizeCalls atomic.Int32
	bank := &fakeBank{
		authorize: func(string) (BankOperation, error) {
			authorizeCalls.Add(1)
			t.Fatal("authorize must not be repeated after the bank recorded it")
			return BankOperation{}, nil
		},
		capture: func(string) (BankOperation, error) {
			return BankOperation{OperationID: capOp.String(), Status: "succeeded"}, nil
		},
		getOp: func(uuid.UUID) (BankOperation, error) {
			return BankOperation{}, ErrBankOperationNotFound
		},
		findKey: func(got string) (BankOperation, error) {
			if got != key {
				t.Fatalf("key=%s", got)
			}
			return BankOperation{OperationID: authOp.String(), Status: "succeeded", Type: "authorize"}, nil
		},
	}
	payments := &memPayments{p: domain.Payment{
		ID: paymentID, OrderID: uuid.New(), AmountKopecks: 50_000, Currency: domain.CurrencyRUB,
		State: domain.StatePending, BankAccountID: "acct-demo",
	}}
	steps := &memSteps{data: map[StepName]Step{
		StepAuthorize: {
			PaymentID: paymentID, Step: StepAuthorize, Status: StatusUnknown,
			IdempotencyKey: key, Detail: "response dropped after commit",
		},
	}}
	runner := NewRunner(payments, steps, bank, &fakePlatform{}, nil)

	payment, got, err := runner.Run(context.Background(), paymentID)
	if err != nil || payment.State != domain.StateCaptured {
		t.Fatalf("payment=%+v err=%v", payment, err)
	}
	if got[0].ExternalRef != authOp.String() || authorizeCalls.Load() != 0 {
		t.Fatalf("step=%+v calls=%d", got[0], authorizeCalls.Load())
	}
}

func TestCrashBetweenStepsRecoveryContinues(t *testing.T) {
	paymentID := uuid.New()
	authOp := uuid.New()
	capOp := uuid.New()
	bank := &fakeBank{
		authorize: func(string) (BankOperation, error) {
			t.Fatal("authorize already confirmed")
			return BankOperation{}, nil
		},
		capture: func(string) (BankOperation, error) {
			return BankOperation{OperationID: capOp.String(), Status: "succeeded"}, nil
		},
		getOp: func(id uuid.UUID) (BankOperation, error) {
			return BankOperation{OperationID: id.String(), Status: "succeeded"}, nil
		},
	}
	step := string(StepReserve)
	payments := &memPayments{p: domain.Payment{
		ID: paymentID, OrderID: uuid.New(), AmountKopecks: 50_000, Currency: domain.CurrencyRUB,
		State: domain.StateHeld, BankAccountID: "acct-demo", LastConfirmedStep: &step,
	}}
	steps := &memSteps{data: map[StepName]Step{
		StepAuthorize: {PaymentID: paymentID, Step: StepAuthorize, Status: StatusSucceeded, ExternalRef: authOp.String(), IdempotencyKey: StepKey(paymentID, StepAuthorize)},
		StepReserve:   {PaymentID: paymentID, Step: StepReserve, Status: StatusSucceeded, IdempotencyKey: StepKey(paymentID, StepReserve)},
	}}
	runner := NewRunner(payments, steps, bank, &fakePlatform{}, nil)

	payment, _, err := runner.Run(context.Background(), paymentID)
	if err != nil || payment.State != domain.StateCaptured {
		t.Fatalf("payment=%+v err=%v", payment, err)
	}
}
