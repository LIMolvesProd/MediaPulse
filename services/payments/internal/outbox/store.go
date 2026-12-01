package outbox

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type Store interface {
	Insert(ctx context.Context, record Record) error
	ClaimBatch(ctx context.Context, workerID string, limit int, lockFor time.Duration) ([]Record, error)
	MarkPublished(ctx context.Context, ids []uuid.UUID) error
	Release(ctx context.Context, ids []uuid.UUID) error
}
