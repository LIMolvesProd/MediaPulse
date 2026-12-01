package outbox

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"mediapulse/services/payments/internal/payment/domain"
)

const EventTypePaymentStateChanged = "payment.state_changed"

type Envelope struct {
	EventID       uuid.UUID       `json:"event_id"`
	EventType     string          `json:"event_type"`
	Version       int             `json:"version"`
	OccurredAt    time.Time       `json:"occurred_at"`
	AggregateID   uuid.UUID       `json:"aggregate_id"`
	CorrelationID string          `json:"correlation_id"`
	Payload       json.RawMessage `json:"payload"`
}

type PaymentStatePayload struct {
	PaymentID         string  `json:"payment_id"`
	OrderID           string  `json:"order_id"`
	State             string  `json:"state"`
	AmountKopecks     int64   `json:"amount_kopecks"`
	Currency          string  `json:"currency"`
	LastConfirmedStep *string `json:"last_confirmed_step"`
}

type Record struct {
	ID            uuid.UUID
	AggregateID   uuid.UUID
	EventType     string
	EventVersion  int
	Payload       []byte
	CorrelationID string
	OccurredAt    time.Time
	CreatedAt     time.Time
	PublishedAt   *time.Time
	Attempts      int
}

func NewPaymentStateChanged(payment domain.Payment, occurredAt time.Time) (Record, error) {
	payload := PaymentStatePayload{
		PaymentID:         payment.ID.String(),
		OrderID:           payment.OrderID.String(),
		State:             string(payment.State),
		AmountKopecks:     payment.AmountKopecks,
		Currency:          payment.Currency,
		LastConfirmedStep: payment.LastConfirmedStep,
	}
	rawPayload, err := json.Marshal(payload)
	if err != nil {
		return Record{}, err
	}
	envelope := Envelope{
		EventID:       uuid.New(),
		EventType:     EventTypePaymentStateChanged,
		Version:       1,
		OccurredAt:    occurredAt.UTC(),
		AggregateID:   payment.ID,
		CorrelationID: payment.IdempotencyKey,
		Payload:       rawPayload,
	}
	raw, err := json.Marshal(envelope)
	if err != nil {
		return Record{}, err
	}
	return Record{
		ID:            envelope.EventID,
		AggregateID:   payment.ID,
		EventType:     EventTypePaymentStateChanged,
		EventVersion:  1,
		Payload:       raw,
		CorrelationID: payment.IdempotencyKey,
		OccurredAt:    occurredAt.UTC(),
		CreatedAt:     occurredAt.UTC(),
	}, nil
}
