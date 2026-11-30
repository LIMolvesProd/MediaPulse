package application

import (
	"context"

	"github.com/google/uuid"

	"mediapulse/services/payments/internal/payment/domain"
)

type Repository interface {
	Insert(ctx context.Context, payment domain.Payment) error
	GetByID(ctx context.Context, id uuid.UUID) (domain.Payment, error)
	GetByIdempotencyKey(ctx context.Context, key string) (domain.Payment, error)
	UpdateState(ctx context.Context, id uuid.UUID, state domain.State, lastStep *string) (domain.Payment, error)
}

// IdempotencyCache is optional. Failures must be ignored by callers.
type IdempotencyCache interface {
	Get(ctx context.Context, key string) (domain.Payment, bool, error)
	Set(ctx context.Context, payment domain.Payment) error
}
