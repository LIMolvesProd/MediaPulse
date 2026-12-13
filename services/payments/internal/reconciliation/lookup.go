package reconciliation

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
)

// ErrNotFound means the bank has no operation for this id or idempotency key.
// The caller may repeat the original command.
var ErrNotFound = errors.New("bank operation is not recorded")

type Operation struct {
	OperationID string
	Status      string
	Type        string
}

type Client interface {
	GetOperation(ctx context.Context, id uuid.UUID) (Operation, error)
	FindByIdempotencyKey(ctx context.Context, key string) (Operation, error)
}

// Lookup reads the bank status API before a command is repeated or compensated.
// A stored operation id is tried first. A lost response leaves no id, so the
// same idempotency key is used instead.
func Lookup(ctx context.Context, bank Client, operationID, idempotencyKey string) (Operation, error) {
	if operationID != "" {
		id, err := uuid.Parse(operationID)
		if err != nil {
			return Operation{}, fmt.Errorf("invalid bank operation id: %w", err)
		}
		op, err := bank.GetOperation(ctx, id)
		if err == nil || !errors.Is(err, ErrNotFound) {
			return op, err
		}
	}
	if idempotencyKey == "" {
		return Operation{}, ErrNotFound
	}
	return bank.FindByIdempotencyKey(ctx, idempotencyKey)
}
