package saga

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"mediapulse/services/payments/internal/payment/domain"
)

type fakeBank struct {
	authorize StatusFn
	capture   StatusFn
}

type StatusFn func(key string) (BankOperation, error)

func (f *fakeBank) Authorize(_ context.Context, key, _ string, _ int64, _ string) (BankOperation, error) {
	return f.authorize(key)
}
func (f *fakeBank) Capture(_ context.Context, key string, _ uuid.UUID) (BankOperation, error) {
	return f.capture(key)
}

type fakePlatform struct {
	reserve  error
	activate error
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

type memPayments struct {
	p domain.Payment
}

func (m *memPayments) GetByID(context.Context, uuid.UUID) (domain.Payment, error) {
	return m.p, nil
}
func (m *memPayments) UpdateState(_ context.Context, _ uuid.UUID, state domain.State, lastStep *string) (domain.Payment, error) {
	m.p.State = state
	m.p.LastConfirmedStep = lastStep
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
func (m *memSteps) List(context.Context, uuid.UUID) ([]Step, error) {
	out := make([]Step, 0, len(m.data))
	for _, name := range HappyPath {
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

	// Replay must not fail and keeps same keys/outcomes.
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

func TestRunnerStopsOnUnknownBankError(t *testing.T) {
	paymentID := uuid.New()
	bank := &fakeBank{
		authorize: func(string) (BankOperation, error) {
			return BankOperation{}, errors.New("timeout")
		},
		capture: func(string) (BankOperation, error) { return BankOperation{}, nil },
	}
	payments := &memPayments{p: domain.Payment{
		ID: paymentID, OrderID: uuid.New(), AmountKopecks: 50_000, Currency: domain.CurrencyRUB,
		State: domain.StatePending, BankAccountID: "acct-demo",
	}}
	runner := NewRunner(payments, &memSteps{}, bank, &fakePlatform{}, nil)
	_, steps, err := runner.Run(context.Background(), paymentID)
	if !errors.Is(err, ErrStopped) || len(steps) != 1 || steps[0].Status != StatusUnknown {
		t.Fatalf("steps=%+v err=%v", steps, err)
	}
}
