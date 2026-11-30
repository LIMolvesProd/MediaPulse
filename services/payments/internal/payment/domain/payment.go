package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

const CurrencyRUB = "RUB"

type State string

const (
	StatePending   State = "pending"
	StateHeld      State = "held"
	StateCaptured  State = "captured"
	StateDeclined  State = "declined"
	StateVoided    State = "voided"
	StateRefunded  State = "refunded"
)

var (
	ErrNotFound            = errors.New("not found")
	ErrInvalidRequest      = errors.New("invalid request")
	ErrIdempotencyConflict = errors.New("idempotency conflict")
	ErrOrderPaymentExists  = errors.New("order payment exists")
)

type Payment struct {
	ID                 uuid.UUID
	OrderID            uuid.UUID
	AmountKopecks      int64
	Currency           string
	State              State
	BankAccountID      string
	IdempotencyKey     string
	RequestHash        string
	LastConfirmedStep  *string
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

type CreateCommand struct {
	IdempotencyKey string
	OrderID        uuid.UUID
	AmountKopecks  int64
	Currency       string
	BankAccountID  string
}

func (c CreateCommand) Validate() error {
	if c.IdempotencyKey == "" || len(c.IdempotencyKey) > 128 {
		return ErrInvalidRequest
	}
	if c.OrderID == uuid.Nil || c.AmountKopecks < 1 || c.Currency != CurrencyRUB || c.BankAccountID == "" || len(c.BankAccountID) > 128 {
		return ErrInvalidRequest
	}
	for _, r := range c.IdempotencyKey {
		ok := (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-'
		if !ok {
			return ErrInvalidRequest
		}
	}
	return nil
}
