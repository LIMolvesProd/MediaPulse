package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"mediapulse/services/payments/internal/payment/domain"
	"mediapulse/services/payments/internal/payment/saga"
)

type SagaRepo struct {
	pool *pgxpool.Pool
}

func NewSagaRepo(pool *pgxpool.Pool) *SagaRepo {
	return &SagaRepo{pool: pool}
}

func (r *SagaRepo) Upsert(ctx context.Context, step saga.Step) error {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO payments.saga_steps (
			payment_id, step, status, idempotency_key, external_ref, detail, confirmed_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (payment_id, step) DO UPDATE SET
			status = EXCLUDED.status,
			idempotency_key = EXCLUDED.idempotency_key,
			external_ref = EXCLUDED.external_ref,
			detail = EXCLUDED.detail,
			confirmed_at = EXCLUDED.confirmed_at
	`, step.PaymentID, step.Step, step.Status, step.IdempotencyKey, nullIfEmpty(step.ExternalRef),
		nullIfEmpty(step.Detail), step.ConfirmedAt)
	return err
}

func (r *SagaRepo) Get(ctx context.Context, paymentID uuid.UUID, step saga.StepName) (saga.Step, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT payment_id, step, status, idempotency_key, COALESCE(external_ref, ''), COALESCE(detail, ''), confirmed_at
		FROM payments.saga_steps
		WHERE payment_id = $1 AND step = $2
	`, paymentID, step)
	return scanStep(row)
}

func (r *SagaRepo) GetByIdempotencyKey(ctx context.Context, key string) (saga.Step, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT payment_id, step, status, idempotency_key, COALESCE(external_ref, ''), COALESCE(detail, ''), confirmed_at
		FROM payments.saga_steps
		WHERE idempotency_key = $1
	`, key)
	return scanStep(row)
}

func (r *SagaRepo) GetByExternalRef(ctx context.Context, externalRef string) (saga.Step, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT payment_id, step, status, idempotency_key, COALESCE(external_ref, ''), COALESCE(detail, ''), confirmed_at
		FROM payments.saga_steps
		WHERE external_ref = $1
		ORDER BY confirmed_at DESC
		LIMIT 1
	`, externalRef)
	return scanStep(row)
}

func (r *SagaRepo) List(ctx context.Context, paymentID uuid.UUID) ([]saga.Step, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT payment_id, step, status, idempotency_key, COALESCE(external_ref, ''), COALESCE(detail, ''), confirmed_at
		FROM payments.saga_steps
		WHERE payment_id = $1
		ORDER BY confirmed_at ASC
	`, paymentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []saga.Step
	for rows.Next() {
		step, err := scanStep(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, step)
	}
	return out, rows.Err()
}

type scannable interface {
	Scan(dest ...any) error
}

func scanStep(row scannable) (saga.Step, error) {
	var (
		step   saga.Step
		name   string
		status string
	)
	err := row.Scan(&step.PaymentID, &name, &status, &step.IdempotencyKey, &step.ExternalRef, &step.Detail, &step.ConfirmedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return saga.Step{}, domain.ErrNotFound
	}
	if err != nil {
		return saga.Step{}, err
	}
	step.Step = saga.StepName(name)
	step.Status = saga.StepStatus(status)
	step.ConfirmedAt = step.ConfirmedAt.UTC()
	return step, nil
}

func nullIfEmpty(v string) any {
	if v == "" {
		return nil
	}
	return v
}
