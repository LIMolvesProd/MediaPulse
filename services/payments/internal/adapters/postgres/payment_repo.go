package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"mediapulse/services/payments/internal/outbox"
	"mediapulse/services/payments/internal/payment/application"
	"mediapulse/services/payments/internal/payment/domain"
	"mediapulse/services/payments/internal/payment/saga"
)

type PaymentRepo struct {
	pool *pgxpool.Pool
}

func NewPaymentRepo(pool *pgxpool.Pool) *PaymentRepo {
	return &PaymentRepo{pool: pool}
}

func (r *PaymentRepo) Insert(ctx context.Context, payment domain.Payment) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, `
		INSERT INTO payments.payments (
			id, order_id, amount_kopecks, currency, state, bank_account_id,
			idempotency_key, request_hash, last_confirmed_step, created_at, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
	`, payment.ID, payment.OrderID, payment.AmountKopecks, payment.Currency, payment.State,
		payment.BankAccountID, payment.IdempotencyKey, payment.RequestHash, payment.LastConfirmedStep,
		payment.CreatedAt, payment.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return application.ErrUniqueViolation
		}
		return err
	}
	if err := insertOutbox(ctx, tx, payment); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *PaymentRepo) GetByID(ctx context.Context, id uuid.UUID) (domain.Payment, error) {
	return r.scan(r.pool.QueryRow(ctx, paymentSelect+` WHERE id = $1`, id))
}

func (r *PaymentRepo) GetByIdempotencyKey(ctx context.Context, key string) (domain.Payment, error) {
	return r.scan(r.pool.QueryRow(ctx, paymentSelect+` WHERE idempotency_key = $1`, key))
}

func (r *PaymentRepo) UpdateState(ctx context.Context, id uuid.UUID, state domain.State, lastStep *string) (domain.Payment, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.Payment{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	payment, err := r.scan(tx.QueryRow(ctx, `
		UPDATE payments.payments
		SET state = $2,
		    last_confirmed_step = COALESCE($3, last_confirmed_step),
		    updated_at = $4
		WHERE id = $1
		RETURNING id, order_id, amount_kopecks, currency, state, bank_account_id,
		          idempotency_key, request_hash, last_confirmed_step, created_at, updated_at
	`, id, state, lastStep, time.Now().UTC()))
	if err != nil {
		return domain.Payment{}, err
	}
	if err := insertOutbox(ctx, tx, payment); err != nil {
		return domain.Payment{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return domain.Payment{}, err
	}
	return payment, nil
}

func (r *PaymentRepo) ClaimForRecovery(ctx context.Context, workerID string, limit int, lockFor time.Duration) ([]saga.RecoveryClaim, error) {
	rows, err := r.pool.Query(ctx, `
		WITH claimed AS (
			SELECT id
			FROM payments.payments
			WHERE state IN ('pending', 'held', 'captured')
			  AND last_confirmed_step IS DISTINCT FROM 'activate'
			  AND (saga_next_attempt_at IS NULL OR saga_next_attempt_at <= now())
			  AND (saga_locked_until IS NULL OR saga_locked_until < now())
			ORDER BY updated_at
			FOR UPDATE SKIP LOCKED
			LIMIT $1
		)
		UPDATE payments.payments p
		SET saga_locked_until = now() + $2::interval,
		    saga_locked_by = $3,
		    saga_attempts = saga_attempts + 1
		FROM claimed
		WHERE p.id = claimed.id
		RETURNING p.id, p.order_id, p.amount_kopecks, p.currency, p.state, p.bank_account_id,
		          p.idempotency_key, p.request_hash, p.last_confirmed_step, p.created_at, p.updated_at,
		          p.saga_attempts
	`, limit, lockFor.String(), workerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []saga.RecoveryClaim
	for rows.Next() {
		var (
			claim saga.RecoveryClaim
			state string
		)
		err := rows.Scan(
			&claim.Payment.ID, &claim.Payment.OrderID, &claim.Payment.AmountKopecks, &claim.Payment.Currency, &state,
			&claim.Payment.BankAccountID, &claim.Payment.IdempotencyKey, &claim.Payment.RequestHash,
			&claim.Payment.LastConfirmedStep, &claim.Payment.CreatedAt, &claim.Payment.UpdatedAt, &claim.Attempts,
		)
		if err != nil {
			return nil, err
		}
		claim.Payment.State = domain.State(state)
		claim.Payment.CreatedAt = claim.Payment.CreatedAt.UTC()
		claim.Payment.UpdatedAt = claim.Payment.UpdatedAt.UTC()
		out = append(out, claim)
	}
	return out, rows.Err()
}

func (r *PaymentRepo) ScheduleRetry(ctx context.Context, id uuid.UUID, nextAttemptAt time.Time) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE payments.payments
		SET saga_next_attempt_at = $2,
		    saga_locked_until = NULL,
		    saga_locked_by = NULL,
		    updated_at = now()
		WHERE id = $1
	`, id, nextAttemptAt.UTC())
	return err
}

func (r *PaymentRepo) ClearLock(ctx context.Context, id uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE payments.payments
		SET saga_locked_until = NULL, saga_locked_by = NULL
		WHERE id = $1
	`, id)
	return err
}

func insertOutbox(ctx context.Context, tx pgx.Tx, payment domain.Payment) error {
	record, err := outbox.NewPaymentStateChanged(payment, time.Now().UTC())
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO payments.outbox (
			id, aggregate_id, event_type, event_version, payload, correlation_id, occurred_at, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
	`, record.ID, record.AggregateID, record.EventType, record.EventVersion, record.Payload,
		record.CorrelationID, record.OccurredAt, record.CreatedAt)
	return err
}

const paymentSelect = `
	SELECT id, order_id, amount_kopecks, currency, state, bank_account_id,
	       idempotency_key, request_hash, last_confirmed_step, created_at, updated_at
	FROM payments.payments
`

type scannableRow interface {
	Scan(dest ...any) error
}

func (r *PaymentRepo) scan(row pgx.Row) (domain.Payment, error) {
	return scanPayment(row)
}

func scanPayment(row scannableRow) (domain.Payment, error) {
	var (
		p     domain.Payment
		state string
	)
	err := row.Scan(
		&p.ID, &p.OrderID, &p.AmountKopecks, &p.Currency, &state, &p.BankAccountID,
		&p.IdempotencyKey, &p.RequestHash, &p.LastConfirmedStep, &p.CreatedAt, &p.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Payment{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Payment{}, err
	}
	p.State = domain.State(state)
	p.CreatedAt = p.CreatedAt.UTC()
	p.UpdatedAt = p.UpdatedAt.UTC()
	return p, nil
}
