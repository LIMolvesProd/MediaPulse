package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"mediapulse/services/payments/internal/payment/application"
	"mediapulse/services/payments/internal/payment/domain"
)

type PaymentRepo struct {
	pool *pgxpool.Pool
}

func NewPaymentRepo(pool *pgxpool.Pool) *PaymentRepo {
	return &PaymentRepo{pool: pool}
}

func (r *PaymentRepo) Insert(ctx context.Context, payment domain.Payment) error {
	_, err := r.pool.Exec(ctx, `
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
	return nil
}

func (r *PaymentRepo) GetByID(ctx context.Context, id uuid.UUID) (domain.Payment, error) {
	return r.scan(r.pool.QueryRow(ctx, paymentSelect+` WHERE id = $1`, id))
}

func (r *PaymentRepo) GetByIdempotencyKey(ctx context.Context, key string) (domain.Payment, error) {
	return r.scan(r.pool.QueryRow(ctx, paymentSelect+` WHERE idempotency_key = $1`, key))
}

func (r *PaymentRepo) UpdateState(ctx context.Context, id uuid.UUID, state domain.State, lastStep *string) (domain.Payment, error) {
	return r.scan(r.pool.QueryRow(ctx, `
		UPDATE payments.payments
		SET state = $2,
		    last_confirmed_step = COALESCE($3, last_confirmed_step),
		    updated_at = $4
		WHERE id = $1
		RETURNING id, order_id, amount_kopecks, currency, state, bank_account_id,
		          idempotency_key, request_hash, last_confirmed_step, created_at, updated_at
	`, id, state, lastStep, time.Now().UTC()))
}

const paymentSelect = `
	SELECT id, order_id, amount_kopecks, currency, state, bank_account_id,
	       idempotency_key, request_hash, last_confirmed_step, created_at, updated_at
	FROM payments.payments
`

func (r *PaymentRepo) scan(row pgx.Row) (domain.Payment, error) {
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
