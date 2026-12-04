package bank

import (
	"encoding/json"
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
