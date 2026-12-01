package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"mediapulse/services/payments/internal/outbox"
)

type OutboxRepo struct {
	pool *pgxpool.Pool
}

func NewOutboxRepo(pool *pgxpool.Pool) *OutboxRepo {
	return &OutboxRepo{pool: pool}
}

func (r *OutboxRepo) Insert(ctx context.Context, record outbox.Record) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO payments.outbox (
			id, aggregate_id, event_type, event_version, payload, correlation_id, occurred_at, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
	`, record.ID, record.AggregateID, record.EventType, record.EventVersion, record.Payload,
		record.CorrelationID, record.OccurredAt, record.CreatedAt)
	return err
}

func (r *OutboxRepo) ClaimBatch(ctx context.Context, workerID string, limit int, lockFor time.Duration) ([]outbox.Record, error) {
	rows, err := r.pool.Query(ctx, `
		WITH claimed AS (
			SELECT id
			FROM payments.outbox
			WHERE published_at IS NULL
			  AND (locked_until IS NULL OR locked_until < now())
			ORDER BY created_at
			FOR UPDATE SKIP LOCKED
			LIMIT $1
		)
		UPDATE payments.outbox o
		SET locked_until = now() + $2::interval,
		    locked_by = $3,
		    attempts = attempts + 1
		FROM claimed
		WHERE o.id = claimed.id
		RETURNING o.id, o.aggregate_id, o.event_type, o.event_version, o.payload, o.correlation_id,
		          o.occurred_at, o.created_at, o.published_at, o.attempts
	`, limit, lockFor.String(), workerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []outbox.Record
	for rows.Next() {
		var rec outbox.Record
		var published *time.Time
		if err := rows.Scan(
			&rec.ID, &rec.AggregateID, &rec.EventType, &rec.EventVersion, &rec.Payload, &rec.CorrelationID,
			&rec.OccurredAt, &rec.CreatedAt, &published, &rec.Attempts,
		); err != nil {
			return nil, err
		}
		rec.PublishedAt = published
		out = append(out, rec)
	}
	return out, rows.Err()
}

func (r *OutboxRepo) MarkPublished(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := r.pool.Exec(ctx, `
		UPDATE payments.outbox
		SET published_at = now(), locked_until = NULL, locked_by = NULL
		WHERE id = ANY($1)
	`, ids)
	return err
}

func (r *OutboxRepo) Release(ctx context.Context, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := r.pool.Exec(ctx, `
		UPDATE payments.outbox
		SET locked_until = NULL, locked_by = NULL
		WHERE id = ANY($1) AND published_at IS NULL
	`, ids)
	return err
}
