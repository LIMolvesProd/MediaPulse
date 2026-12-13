package application

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"mediapulse/services/payments/internal/payment/domain"
	"mediapulse/services/payments/internal/payment/saga"
)

type memInbox struct {
	mu    sync.Mutex
	byID  map[uuid.UUID]BankWebhookNotification
	dupes map[uuid.UUID]int
}

func (m *memInbox) TryInsert(_ context.Context, note BankWebhookNotification, _ []byte) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.byID == nil {
		m.byID = map[uuid.UUID]BankWebhookNotification{}
	}
	if _, ok := m.byID[note.NotificationID]; ok {
		return false, nil
	}
	m.byID[note.NotificationID] = note
	return true, nil
}
func (m *memInbox) MarkProcessed(context.Context, uuid.UUID) error { return nil }
func (m *memInbox) BumpDuplicate(_ context.Context, id uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.dupes == nil {
		m.dupes = map[uuid.UUID]int{}
	}
	m.dupes[id]++
	return nil
}

type memWebhookSteps struct {
	data map[saga.StepName]saga.Step
}

func (m *memWebhookSteps) Upsert(_ context.Context, step saga.Step) error {
	if m.data == nil {
		m.data = map[saga.StepName]saga.Step{}
	}
	m.data[step.Step] = step
	return nil
}
func (m *memWebhookSteps) Get(_ context.Context, _ uuid.UUID, step saga.StepName) (saga.Step, error) {
	s, ok := m.data[step]
	if !ok {
		return saga.Step{}, domain.ErrNotFound
	}
	return s, nil
}
func (m *memWebhookSteps) GetByIdempotencyKey(_ context.Context, key string) (saga.Step, error) {
	for _, s := range m.data {
		if s.IdempotencyKey == key {
			return s, nil
		}
	}
	return saga.Step{}, domain.ErrNotFound
}
func (m *memWebhookSteps) GetByExternalRef(_ context.Context, ref string) (saga.Step, error) {
	for _, s := range m.data {
		if s.ExternalRef == ref {
			return s, nil
		}
	}
	return saga.Step{}, domain.ErrNotFound
}
func (m *memWebhookSteps) List(context.Context, uuid.UUID) ([]saga.Step, error) { return nil, nil }

func TestHandleBankWebhookDedupAndConfirmUnknown(t *testing.T) {
	secret := "test-secret"
	paymentID := uuid.New()
	opID := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	repo := newMemoryRepo()
	_ = repo.Insert(context.Background(), domain.Payment{
		ID: paymentID, OrderID: uuid.New(), AmountKopecks: 50_000, Currency: domain.CurrencyRUB,
		State: domain.StatePending, BankAccountID: "acct-demo", IdempotencyKey: "k1", RequestHash: "h",
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	})
	svc := NewService(repo, nil, nil)
	steps := &memWebhookSteps{data: map[saga.StepName]saga.Step{
		saga.StepAuthorize: {
			PaymentID: paymentID, Step: saga.StepAuthorize, Status: saga.StatusUnknown,
			IdempotencyKey: saga.StepKey(paymentID, saga.StepAuthorize),
		},
	}}
	inbox := &memInbox{}
	svc.SetBankWebhook(secret, inbox, steps)

	body, _ := json.Marshal(map[string]any{
		"notification_id": opID.String(),
		"occurred_at":     "2026-12-01T12:00:00Z",
		"operation": map[string]any{
			"operation_id":        opID.String(),
			"account_id":          "acct-demo",
			"type":                "authorize",
			"status":              "succeeded",
			"amount_kopecks":      50000,
			"currency":            "RUB",
			"parent_operation_id": nil,
			"idempotency_key":     saga.StepKey(paymentID, saga.StepAuthorize),
		},
	})
	sig := SignBankWebhook(secret, body)

	first, err := svc.HandleBankWebhook(context.Background(), sig, body)
	if err != nil || !first.Accepted || first.Duplicate {
		t.Fatalf("first=%+v err=%v", first, err)
	}
	p, _ := repo.GetByID(context.Background(), paymentID)
	if p.State != domain.StateHeld || steps.data[saga.StepAuthorize].Status != saga.StatusSucceeded {
		t.Fatalf("payment=%+v step=%+v", p, steps.data[saga.StepAuthorize])
	}

	second, err := svc.HandleBankWebhook(context.Background(), sig, body)
	if err != nil || !second.Accepted || !second.Duplicate {
		t.Fatalf("second=%+v err=%v", second, err)
	}
	if inbox.dupes[opID] != 1 {
		t.Fatalf("dupes=%v", inbox.dupes)
	}
}

func TestHandleBankWebhookRejectsBadSignature(t *testing.T) {
	svc := NewService(newMemoryRepo(), nil, nil)
	svc.SetBankWebhook("secret", &memInbox{}, &memWebhookSteps{})
	_, err := svc.HandleBankWebhook(context.Background(), "sha256=00", []byte(`{}`))
	if err != ErrInvalidSignature {
		t.Fatalf("err=%v", err)
	}
}

func TestLateAuthorizeWebhookDoesNotRegressCapturedPayment(t *testing.T) {
	secret := "test-secret"
	paymentID := uuid.New()
	opID := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	step := string(saga.StepCapture)
	repo := newMemoryRepo()
	_ = repo.Insert(context.Background(), domain.Payment{
		ID: paymentID, OrderID: uuid.New(), AmountKopecks: 50_000, Currency: domain.CurrencyRUB,
		State: domain.StateCaptured, BankAccountID: "acct-demo", IdempotencyKey: "k1", RequestHash: "h",
		LastConfirmedStep: &step, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	})
	svc := NewService(repo, nil, nil)
	steps := &memWebhookSteps{data: map[saga.StepName]saga.Step{
		saga.StepAuthorize: {
			PaymentID: paymentID, Step: saga.StepAuthorize, Status: saga.StatusSucceeded,
			ExternalRef: opID.String(), IdempotencyKey: saga.StepKey(paymentID, saga.StepAuthorize),
		},
	}}
	svc.SetBankWebhook(secret, &memInbox{}, steps)

	body, _ := json.Marshal(map[string]any{
		"notification_id": opID.String(),
		"occurred_at":     "2026-12-01T12:00:00Z",
		"operation": map[string]any{
			"operation_id":        opID.String(),
			"account_id":          "acct-demo",
			"type":                "authorize",
			"status":              "succeeded",
			"amount_kopecks":      50000,
			"currency":            "RUB",
			"parent_operation_id": nil,
			"idempotency_key":     saga.StepKey(paymentID, saga.StepAuthorize),
		},
	})
	result, err := svc.HandleBankWebhook(context.Background(), SignBankWebhook(secret, body), body)
	if err != nil || !result.Accepted {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	payment, _ := repo.GetByID(context.Background(), paymentID)
	if payment.State != domain.StateCaptured {
		t.Fatalf("late webhook changed state to %s", payment.State)
	}
	if steps.data[saga.StepAuthorize].Status != saga.StatusSucceeded {
		t.Fatalf("step=%+v", steps.data[saga.StepAuthorize])
	}
}
