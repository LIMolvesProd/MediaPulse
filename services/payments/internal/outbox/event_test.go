package outbox

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	"mediapulse/services/payments/internal/payment/domain"
)

func TestNewPaymentStateChangedEnvelope(t *testing.T) {
	step := "authorize"
	payment := domain.Payment{
		ID:                uuid.MustParse("700cabc9-e5d4-4713-96f9-1773c5874315"),
		OrderID:           uuid.MustParse("6524cf89-9278-42ff-8311-c6ef2be48705"),
		AmountKopecks:     50_000,
		Currency:          domain.CurrencyRUB,
		State:             domain.StateHeld,
		IdempotencyKey:    "order-6524cf89-create-payment",
		LastConfirmedStep: &step,
	}

	rec, err := NewPaymentStateChanged(payment, time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if rec.EventType != EventTypePaymentStateChanged || rec.EventVersion != 1 {
		t.Fatalf("record=%+v", rec)
	}

	var envelope Envelope
	if err := json.Unmarshal(rec.Payload, &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.EventType != EventTypePaymentStateChanged || envelope.Version != 1 {
		t.Fatalf("envelope=%+v", envelope)
	}
	var payload PaymentStatePayload
	if err := json.Unmarshal(envelope.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.State != "held" || payload.AmountKopecks != 50_000 || payload.LastConfirmedStep == nil || *payload.LastConfirmedStep != "authorize" {
		t.Fatalf("payload=%+v", payload)
	}
}
