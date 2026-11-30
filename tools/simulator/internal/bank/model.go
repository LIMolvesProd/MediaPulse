package bank

import (
	"time"

	"github.com/google/uuid"
)

const CurrencyRUB = "RUB"

type OpType string

const (
	TypeAuthorize OpType = "authorize"
	TypeCapture   OpType = "capture"
	TypeVoid      OpType = "void"
	TypeRefund    OpType = "refund"
)

type OpStatus string

const (
	StatusSucceeded OpStatus = "succeeded"
	StatusDeclined  OpStatus = "declined"
)

type Account struct {
	AccountID         string `json:"account_id"`
	Currency          string `json:"currency"`
	AvailableKopecks  int64  `json:"available_kopecks"`
	HeldKopecks       int64  `json:"held_kopecks"`
}

type Operation struct {
	OperationID       uuid.UUID  `json:"operation_id"`
	AccountID         string     `json:"account_id"`
	Type              OpType     `json:"type"`
	Status            OpStatus   `json:"status"`
	AmountKopecks     int64      `json:"amount_kopecks"`
	Currency          string     `json:"currency"`
	ParentOperationID *uuid.UUID `json:"parent_operation_id"`
	IdempotencyKey    string     `json:"idempotency_key"`
	CreatedAt         time.Time  `json:"created_at"`
}

// OperationDTO is the HTTP/OpenAPI shape with string ids.
type OperationDTO struct {
	OperationID       string  `json:"operation_id"`
	AccountID         string  `json:"account_id"`
	Type              OpType  `json:"type"`
	Status            OpStatus `json:"status"`
	AmountKopecks     int64   `json:"amount_kopecks"`
	Currency          string  `json:"currency"`
	ParentOperationID *string `json:"parent_operation_id"`
	IdempotencyKey    string  `json:"idempotency_key"`
	CreatedAt         string  `json:"created_at"`
}

func (o Operation) ToDTO() OperationDTO {
	dto := OperationDTO{
		OperationID:    o.OperationID.String(),
		AccountID:      o.AccountID,
		Type:           o.Type,
		Status:         o.Status,
		AmountKopecks:  o.AmountKopecks,
		Currency:       o.Currency,
		IdempotencyKey: o.IdempotencyKey,
		CreatedAt:      o.CreatedAt.UTC().Format(time.RFC3339),
	}
	if o.ParentOperationID != nil {
		s := o.ParentOperationID.String()
		dto.ParentOperationID = &s
	}
	return dto
}

type AuthorizeRequest struct {
	AccountID     string `json:"account_id"`
	AmountKopecks int64  `json:"amount_kopecks"`
	Currency      string `json:"currency"`
}

type CaptureRequest struct {
	AuthorizeOperationID uuid.UUID `json:"authorize_operation_id"`
}

type VoidRequest struct {
	AuthorizeOperationID uuid.UUID `json:"authorize_operation_id"`
}

type RefundRequest struct {
	CaptureOperationID uuid.UUID `json:"capture_operation_id"`
}
