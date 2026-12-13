package saga

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"mediapulse/services/payments/internal/payment/domain"
)

type fakeBank struct {
	authorize StatusFn
	capture   StatusFn
	void      StatusFn
	refund    StatusFn
	getOp     func(id uuid.UUID) (BankOperation, error)
	findKey   func(key string) (BankOperation, error)
}

type StatusFn func(key string) (BankOperation, error)

func (f *fakeBank) Authorize(_ context.Context, key, _ string, _ int64, _ string) (BankOperation, error) {
	return f.authorize(key)
}
func (f *fakeBank) Capture(_ context.Context, key string, _ uuid.UUID) (BankOperation, error) {
	return f.capture(key)
}
func (f *fakeBank) Void(_ context.Context, key string, _ uuid.UUID) (BankOperation, error) {
	if f.void == nil {
		return BankOperation{}, errors.New("void not configured")
	}
	return f.void(key)
}
func (f *fakeBank) Refund(_ context.Context, key string, _ uuid.UUID) (BankOperation, error) {
	if f.refund == nil {
		return BankOperation{}, errors.New("refund not configured")
	}
	return f.refund(key)
}
func (f *fakeBank) GetOperation(_ context.Context, id uuid.UUID) (BankOperation, error) {
	if f.getOp == nil {
		return BankOperation{}, errors.New("get operation not configured")
	}
	return f.getOp(id)
}
func (f *fakeBank) FindByIdempotencyKey(_ context.Context, key string) (BankOperation, error) {
	if f.findKey == nil {
		return BankOperation{}, ErrBankOperationNotFound
	}
	return f.findKey(key)
}

type fakePlatform struct {
	reserve  error
	activate error
	cancel   error
	calls    []string
}

func (f *fakePlatform) Reserve(_ context.Context, key string, _, _ uuid.UUID) error {
	f.calls = append(f.calls, "reserve:"+key)
	return f.reserve
}
func (f *fakePlatform) Activate(_ context.Context, key string, _, _ uuid.UUID) error {
	f.calls = append(f.calls, "activate:"+key)
	return f.activate
}
func (f *fakePlatform) Cancel(_ context.Context, key string, _, _ uuid.UUID) error {
	f.calls = append(f.calls, "cancel:"+key)
	return f.cancel
}

type memPayments struct {
	p domain.Payment
}

func (m *memPayments) GetByID(context.Context, uuid.UUID) (domain.Payment, error) {
	return m.p, nil
}
func (m *memPayments) UpdateState(_ context.Context, _ uuid.UUID, state domain.State, lastStep *string) (domain.Payment, error) {
	m.p.State = state
	if lastStep != nil {
		m.p.LastConfirmedStep = lastStep
	}
	return m.p, nil
}

type memSteps struct {
	data map[StepName]Step
}

func (m *memSteps) Upsert(_ context.Context, step Step) error {
	if m.data == nil {
		m.data = map[StepName]Step{}
	}
	m.data[step.Step] = step
	return nil
}
func (m *memSteps) Get(_ context.Context, _ uuid.UUID, step StepName) (Step, error) {
	s, ok := m.data[step]
	if !ok {
		return Step{}, domain.ErrNotFound
	}
	return s, nil
}
func (m *memSteps) GetByIdempotencyKey(_ context.Context, key string) (Step, error) {
	for _, s := range m.data {
		if s.IdempotencyKey == key {
			return s, nil
		}
	}
	return Step{}, domain.ErrNotFound
}
func (m *memSteps) GetByExternalRef(_ context.Context, externalRef string) (Step, error) {
	for _, s := range m.data {
		if s.ExternalRef == externalRef {
			return s, nil
		}
	}
	return Step{}, domain.ErrNotFound
}
func (m *memSteps) List(context.Context, uuid.UUID) ([]Step, error) {
	out := make([]Step, 0, len(m.data))
	for _, name := range []StepName{StepAuthorize, StepReserve, StepCapture, StepActivate, StepCancel, StepVoid, StepRefund} {
		if s, ok := m.data[name]; ok {
			out = append(out, s)
		}
	}
	return out, nil
}

func TestRunnerHappyPathUsesStableKeys(t *testing.T) {
	paymentID := uuid.MustParse("700cabc9-e5d4-4713-96f9-1773c5874315")
	orderID := uuid.MustParse("6524cf89-9278-42ff-8311-c6ef2be48705")
	authOp := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	capOp := uuid.MustParse("22222222-2222-4222-8222-222222222222")

	bank := &fakeBank{
		authorize: func(key string) (BankOperation, error) {
			if key != StepKey(paymentID, StepAuthorize) {
				t.Fatalf("authorize key = %s", key)
			}
			return BankOperation{OperationID: authOp.String(), Status: "succeeded"}, nil
		},
		capture: func(key string) (BankOperation, error) {
			if key != StepKey(paymentID, StepCapture) {
				t.Fatalf("capture key = %s", key)
			}
			return BankOperation{OperationID: capOp.String(), Status: "succeeded"}, nil
		},
	}
	platform := &fakePlatform{}
	payments := &memPayments{p: domain.Payment{
		ID: paymentID, OrderID: orderID, AmountKopecks: 50_000, Currency: domain.CurrencyRUB,
		State: domain.StatePending, BankAccountID: "acct-demo",
	}}
	steps := &memSteps{}
	runner := NewRunner(payments, steps, bank, platform, nil)

	payment, gotSteps, err := runner.Run(context.Background(), paymentID)
	if err != nil {
		t.Fatal(err)
	}
	if payment.State != domain.StateCaptured || payment.LastConfirmedStep == nil || *payment.LastConfirmedStep != string(StepActivate) {
		t.Fatalf("payment=%+v", payment)
	}
	if len(gotSteps) != 4 {
		t.Fatalf("steps=%d", len(gotSteps))
	}
	if len(platform.calls) != 2 {
		t.Fatalf("platform calls=%v", platform.calls)
	}

	payment, _, err = runner.Run(context.Background(), paymentID)
	if err != nil || payment.State != domain.StateCaptured {
		t.Fatalf("replay payment=%+v err=%v", payment, err)
	}
}

func TestRunnerStopsOnAuthorizeDecline(t *testing.T) {
	paymentID := uuid.New()
	bank := &fakeBank{
		authorize: func(string) (BankOperation, error) {
			return BankOperation{OperationID: uuid.NewString(), Status: "declined"}, nil
		},
		capture: func(string) (BankOperation, error) {
			t.Fatal("capture should not run")
			return BankOperation{}, nil
		},
	}
	payments := &memPayments{p: domain.Payment{
		ID: paymentID, OrderID: uuid.New(), AmountKopecks: 50_000, Currency: domain.CurrencyRUB,
		State: domain.StatePending, BankAccountID: "acct-demo",
	}}
	runner := NewRunner(payments, &memSteps{}, bank, &fakePlatform{}, nil)
	payment, _, err := runner.Run(context.Background(), paymentID)
	if !errors.Is(err, ErrStopped) || payment.State != domain.StateDeclined {
		t.Fatalf("payment=%+v err=%v", payment, err)
	}
}

func TestRunnerRetriesUnknownThenSucceeds(t *testing.T) {
	paymentID := uuid.New()
	authOp := uuid.New()
	capOp := uuid.New()
	attempts := 0
	bank := &fakeBank{
		authorize: func(string) (BankOperation, error) {
			attempts++
			if attempts == 1 {
				return BankOperation{}, errors.New("timeout")
			}
			return BankOperation{OperationID: authOp.String(), Status: "succeeded"}, nil
		},
		capture: func(string) (BankOperation, error) {
			return BankOperation{OperationID: capOp.String(), Status: "succeeded"}, nil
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
		t.Fatalf("expected stop on unknown, got %v", err)
	}
	payment, _, err := runner.Run(context.Background(), paymentID)
	if err != nil || payment.State != domain.StateCaptured {
		t.Fatalf("retry payment=%+v err=%v", payment, err)
	}
	if attempts != 2 {
		t.Fatalf("authorize attempts=%d", attempts)
	}
}

func TestCompensateHeldVoidsAfterCancel(t *testing.T) {
	paymentID := uuid.New()
	authOp := uuid.New()
	voidOp := uuid.New()
	bank := &fakeBank{
		authorize: func(string) (BankOperation, error) { return BankOperation{}, nil },
		capture:   func(string) (BankOperation, error) { return BankOperation{}, nil },
		void: func(key string) (BankOperation, error) {
			if key != StepKey(paymentID, StepVoid) {
				t.Fatalf("void key=%s", key)
			}
			return BankOperation{OperationID: voidOp.String(), Status: "succeeded"}, nil
		},
	}
	platform := &fakePlatform{}
	authStep := string(StepAuthorize)
	reserveStep := string(StepReserve)
	payments := &memPayments{p: domain.Payment{
		ID: paymentID, OrderID: uuid.New(), AmountKopecks: 50_000, Currency: domain.CurrencyRUB,
		State: domain.StateHeld, BankAccountID: "acct-demo", LastConfirmedStep: &reserveStep,
	}}
	steps := &memSteps{data: map[StepName]Step{
		StepAuthorize: {PaymentID: paymentID, Step: StepAuthorize, Status: StatusSucceeded, ExternalRef: authOp.String(), IdempotencyKey: StepKey(paymentID, StepAuthorize)},
		StepReserve:   {PaymentID: paymentID, Step: StepReserve, Status: StatusSucceeded, IdempotencyKey: StepKey(paymentID, StepReserve)},
	}}
	_ = authStep
	runner := NewRunner(payments, steps, bank, platform, nil)

	payment, got, err := runner.Compensate(context.Background(), paymentID)
	if err != nil {
		t.Fatal(err)
	}
	if payment.State != domain.StateVoided {
		t.Fatalf("state=%s", payment.State)
	}
	if len(platform.calls) != 1 || platform.calls[0] != "cancel:"+StepKey(paymentID, StepCancel) {
		t.Fatalf("platform calls=%v", platform.calls)
	}
	if len(got) < 2 {
		t.Fatalf("steps=%+v", got)
	}
}

func TestCompensateCapturedRefunds(t *testing.T) {
	paymentID := uuid.New()
	authOp := uuid.New()
	capOp := uuid.New()
	refOp := uuid.New()
	bank := &fakeBank{
		authorize: func(string) (BankOperation, error) { return BankOperation{}, nil },
		capture:   func(string) (BankOperation, error) { return BankOperation{}, nil },
		refund: func(string) (BankOperation, error) {
			return BankOperation{OperationID: refOp.String(), Status: "succeeded"}, nil
		},
	}
	captureStep := string(StepCapture)
	payments := &memPayments{p: domain.Payment{
		ID: paymentID, OrderID: uuid.New(), AmountKopecks: 50_000, Currency: domain.CurrencyRUB,
		State: domain.StateCaptured, BankAccountID: "acct-demo", LastConfirmedStep: &captureStep,
	}}
	steps := &memSteps{data: map[StepName]Step{
		StepAuthorize: {PaymentID: paymentID, Step: StepAuthorize, Status: StatusSucceeded, ExternalRef: authOp.String(), IdempotencyKey: StepKey(paymentID, StepAuthorize)},
		StepReserve:   {PaymentID: paymentID, Step: StepReserve, Status: StatusSucceeded, IdempotencyKey: StepKey(paymentID, StepReserve)},
		StepCapture:   {PaymentID: paymentID, Step: StepCapture, Status: StatusSucceeded, ExternalRef: capOp.String(), IdempotencyKey: StepKey(paymentID, StepCapture)},
	}}
	runner := NewRunner(payments, steps, bank, &fakePlatform{}, nil)

	payment, _, err := runner.Compensate(context.Background(), paymentID)
	if err != nil || payment.State != domain.StateRefunded {
		t.Fatalf("payment=%+v err=%v", payment, err)
	}
}

func TestBackoffGrowsAndCaps(t *testing.T) {
	if got := backoff(2*time.Second, 1); got != 2*time.Second {
		t.Fatalf("attempt1=%s", got)
	}
	if got := backoff(2*time.Second, 3); got != 8*time.Second {
		t.Fatalf("attempt3=%s", got)
	}
	if got := backoff(2*time.Second, 20); got != 5*time.Minute {
		t.Fatalf("capped=%s", got)
	}
}
