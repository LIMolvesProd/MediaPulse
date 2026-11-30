package application

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"mediapulse/services/payments/internal/payment/domain"
)

func TestCreateAndGet(t *testing.T) {
	svc := NewService(newMemoryRepo(), nil, nil)
	orderID := uuid.MustParse("6524cf89-9278-42ff-8311-c6ef2be48705")

	created, err := svc.Create(context.Background(), domain.CreateCommand{
		IdempotencyKey: "order-1-pay",
		OrderID:        orderID,
		AmountKopecks:  50_000,
		Currency:       domain.CurrencyRUB,
		BankAccountID:  "acct-demo",
	})
	if err != nil || !created.Created || created.Payment.State != domain.StatePending {
		t.Fatalf("create = %+v err=%v", created, err)
	}

	got, err := svc.Get(context.Background(), created.Payment.ID)
	if err != nil || got.OrderID != orderID || got.AmountKopecks != 50_000 {
		t.Fatalf("get = %+v err=%v", got, err)
	}
}

func TestIdempotentReplay(t *testing.T) {
	svc := NewService(newMemoryRepo(), newMemoryCache(), nil)
	cmd := domain.CreateCommand{
		IdempotencyKey: "same-key",
		OrderID:        uuid.New(),
		AmountKopecks:  50_000,
		Currency:       domain.CurrencyRUB,
		BankAccountID:  "acct-demo",
	}
	first, err := svc.Create(context.Background(), cmd)
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Create(context.Background(), cmd)
	if err != nil || second.Created || second.Payment.ID != first.Payment.ID {
		t.Fatalf("replay = %+v err=%v", second, err)
	}
}

func TestIdempotencyConflict(t *testing.T) {
	svc := NewService(newMemoryRepo(), nil, nil)
	orderA := uuid.New()
	_, err := svc.Create(context.Background(), domain.CreateCommand{
		IdempotencyKey: "k",
		OrderID:        orderA,
		AmountKopecks:  50_000,
		Currency:       domain.CurrencyRUB,
		BankAccountID:  "acct-demo",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Create(context.Background(), domain.CreateCommand{
		IdempotencyKey: "k",
		OrderID:        orderA,
		AmountKopecks:  60_000,
		Currency:       domain.CurrencyRUB,
		BankAccountID:  "acct-demo",
	})
	if err != domain.ErrIdempotencyConflict {
		t.Fatalf("want conflict, got %v", err)
	}
}

func TestOrderAlreadyHasPayment(t *testing.T) {
	svc := NewService(newMemoryRepo(), nil, nil)
	orderID := uuid.New()
	_, err := svc.Create(context.Background(), domain.CreateCommand{
		IdempotencyKey: "k1",
		OrderID:        orderID,
		AmountKopecks:  50_000,
		Currency:       domain.CurrencyRUB,
		BankAccountID:  "acct-demo",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.Create(context.Background(), domain.CreateCommand{
		IdempotencyKey: "k2",
		OrderID:        orderID,
		AmountKopecks:  50_000,
		Currency:       domain.CurrencyRUB,
		BankAccountID:  "acct-demo",
	})
	if err != domain.ErrOrderPaymentExists {
		t.Fatalf("want order_payment_exists, got %v", err)
	}
}

func TestRedisDownStillIdempotent(t *testing.T) {
	cache := newMemoryCache()
	cache.fail = true
	svc := NewService(newMemoryRepo(), cache, nil)
	cmd := domain.CreateCommand{
		IdempotencyKey: "redis-down",
		OrderID:        uuid.New(),
		AmountKopecks:  50_000,
		Currency:       domain.CurrencyRUB,
		BankAccountID:  "acct-demo",
	}
	first, err := svc.Create(context.Background(), cmd)
	if err != nil {
		t.Fatal(err)
	}
	second, err := svc.Create(context.Background(), cmd)
	if err != nil || second.Payment.ID != first.Payment.ID {
		t.Fatalf("replay without cache = %+v err=%v", second, err)
	}
}
