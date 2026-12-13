package saga

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"mediapulse/services/payments/internal/payment/domain"
)

// ErrBankOperationNotFound is returned by status lookup when the bank has no such operation.
var ErrBankOperationNotFound = errors.New("bank operation is not recorded")

type BankClient interface {
	Authorize(ctx context.Context, key, accountID string, amountKopecks int64, currency string) (BankOperation, error)
	Capture(ctx context.Context, key string, authorizeOperationID uuid.UUID) (BankOperation, error)
	Void(ctx context.Context, key string, authorizeOperationID uuid.UUID) (BankOperation, error)
	Refund(ctx context.Context, key string, captureOperationID uuid.UUID) (BankOperation, error)
	GetOperation(ctx context.Context, operationID uuid.UUID) (BankOperation, error)
	FindByIdempotencyKey(ctx context.Context, key string) (BankOperation, error)
}

type BankOperation struct {
	OperationID string
	Status      string
	Type        string
}

type PlatformClient interface {
	Reserve(ctx context.Context, key string, orderID, paymentID uuid.UUID) error
	Activate(ctx context.Context, key string, orderID, paymentID uuid.UUID) error
	Cancel(ctx context.Context, key string, orderID, paymentID uuid.UUID) error
}

type PaymentStore interface {
	GetByID(ctx context.Context, id uuid.UUID) (domain.Payment, error)
	UpdateState(ctx context.Context, id uuid.UUID, state domain.State, lastStep *string) (domain.Payment, error)
}

type RecoveryClaim struct {
	Payment  domain.Payment
	Attempts int
}

type RecoveryStore interface {
	ClaimForRecovery(ctx context.Context, workerID string, limit int, lockFor time.Duration) ([]RecoveryClaim, error)
	ScheduleRetry(ctx context.Context, id uuid.UUID, nextAttemptAt time.Time) error
	ClearLock(ctx context.Context, id uuid.UUID) error
}

type StepStore interface {
	Upsert(ctx context.Context, step Step) error
	Get(ctx context.Context, paymentID uuid.UUID, step StepName) (Step, error)
	GetByIdempotencyKey(ctx context.Context, key string) (Step, error)
	GetByExternalRef(ctx context.Context, externalRef string) (Step, error)
	List(ctx context.Context, paymentID uuid.UUID) ([]Step, error)
}
