package bank

import (
	"context"

	"github.com/google/uuid"
)

// Store persists accounts and operations. Implementations must be safe for concurrent use.
type Store interface {
	EnsureAccount(ctx context.Context, accountID string, currency string, availableKopecks int64) error
	GetAccount(ctx context.Context, accountID string) (Account, error)
	GetOperation(ctx context.Context, id uuid.UUID) (Operation, string, error) // op, requestHash, err
	GetOperationByIdempotencyKey(ctx context.Context, key string) (Operation, string, error)
	ListOperations(ctx context.Context, accountID string, limit int) ([]Operation, error)
	// WithTx runs fn inside a transaction / critical section.
	WithTx(ctx context.Context, fn func(tx Tx) error) error
	Ping(ctx context.Context) error
}

type Tx interface {
	GetAccountForUpdate(ctx context.Context, accountID string) (Account, error)
	UpdateAccount(ctx context.Context, account Account) error
	GetOperation(ctx context.Context, id uuid.UUID) (Operation, string, error)
	GetOperationByIdempotencyKey(ctx context.Context, key string) (Operation, string, error)
	InsertOperation(ctx context.Context, op Operation, requestHash string) error
	HasSuccessfulChild(ctx context.Context, parentID uuid.UUID, typ OpType) (bool, error)
}
