package bank

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestBuildWebhookPayloadUsesStableNotificationID(t *testing.T) {
	opID := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	op := Operation{
		OperationID:    opID,
		AccountID:      "acct-demo",
		Type:           TypeAuthorize,
		Status:         StatusSucceeded,
		AmountKopecks:  50_000,
		Currency:       CurrencyRUB,
		IdempotencyKey: "pay-1-authorize",
		CreatedAt:      time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC),
	}
	raw, err := buildWebhookPayload(op)
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	if body["notification_id"] != opID.String() {
		t.Fatalf("notification_id=%v", body["notification_id"])
	}
	sig := signBody("secret", raw)
	if len(sig) != len("sha256=")+64 {
		t.Fatalf("sig=%s", sig)
	}
}

func TestNotifierHonoursDelayBeforeDelivery(t *testing.T) {
	delivered := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Bank-Signature") == "" {
			t.Error("missing X-Bank-Signature")
		}
		delivered <- struct{}{}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	const delay = 80 * time.Millisecond
	notifier := NewNotifierWithDelay(srv.URL, "secret", delay, nil)
	op := Operation{
		OperationID:    uuid.New(),
		AccountID:      "acct-demo",
		Type:           TypeCapture,
		Status:         StatusSucceeded,
		AmountKopecks:  50_000,
		Currency:       CurrencyRUB,
		IdempotencyKey: "pay-1-capture",
		CreatedAt:      time.Now().UTC(),
	}

	started := time.Now()
	if err := notifier.Notify(context.Background(), op); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(started); elapsed < delay {
		t.Fatalf("webhook delivered after %s, want at least %s", elapsed, delay)
	}
	select {
	case <-delivered:
	default:
		t.Fatal("webhook was not delivered")
	}
}

func TestNotifierStopsDelayedDeliveryWhenContextIsCancelled(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	notifier := NewNotifierWithDelay(srv.URL, "secret", time.Second, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := notifier.Notify(ctx, Operation{
		OperationID:    uuid.New(),
		AccountID:      "acct-demo",
		Type:           TypeAuthorize,
		Status:         StatusSucceeded,
		AmountKopecks:  10_000,
		Currency:       CurrencyRUB,
		IdempotencyKey: "pay-2-authorize",
		CreatedAt:      time.Now().UTC(),
	})
	if err == nil {
		t.Fatal("expected cancellation error")
	}
	if calls != 0 {
		t.Fatalf("webhook requests=%d, want 0", calls)
	}
}
