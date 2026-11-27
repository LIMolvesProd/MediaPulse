package bank

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

func (s *PostgresStore) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

func (s *PostgresStore) EnsureAccount(ctx context.Context, accountID, currency string, availableKopecks int64) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO bank_accounts (account_id, currency, available_kopecks, held_kopecks)
		VALUES ($1, $2, $3, 0)
		ON CONFLICT (account_id) DO NOTHING
	`, accountID, currency, availableKopecks)
	return err
}

func (s *PostgresStore) GetAccount(ctx context.Context, accountID string) (Account, error) {
	var acc Account
	err := s.pool.QueryRow(ctx, `
		SELECT account_id, currency, available_kopecks, held_kopecks
		FROM bank_accounts WHERE account_id = $1
	`, accountID).Scan(&acc.AccountID, &acc.Currency, &acc.AvailableKopecks, &acc.HeldKopecks)
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, ErrNotFound
	}
	return acc, err
}

func (s *PostgresStore) GetOperation(ctx context.Context, id uuid.UUID) (Operation, string, error) {
	return scanOperation(s.pool.QueryRow(ctx, operationSelect+` WHERE operation_id = $1`, id))
}

func (s *PostgresStore) GetOperationByIdempotencyKey(ctx context.Context, key string) (Operation, string, error) {
	return scanOperation(s.pool.QueryRow(ctx, operationSelect+` WHERE idempotency_key = $1`, key))
}

func (s *PostgresStore) ListOperations(ctx context.Context, accountID string, limit int) ([]Operation, error) {
	if _, err := s.GetAccount(ctx, accountID); err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT operation_id, account_id, type, status, amount_kopecks, currency,
		       parent_operation_id, idempotency_key, created_at
		FROM bank_operations
		WHERE account_id = $1
		ORDER BY created_at DESC
		LIMIT $2
	`, accountID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Operation
	for rows.Next() {
		op, err := scanOperationRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, op)
	}
	return out, rows.Err()
}

func (s *PostgresStore) WithTx(ctx context.Context, fn func(tx Tx) error) error {
	pgTx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = pgTx.Rollback(ctx) }()

	if err := fn(&postgresTx{tx: pgTx}); err != nil {
		return err
	}
	return pgTx.Commit(ctx)
}

type postgresTx struct {
	tx pgx.Tx
}

func (t *postgresTx) GetAccountForUpdate(ctx context.Context, accountID string) (Account, error) {
	var acc Account
	err := t.tx.QueryRow(ctx, `
		SELECT account_id, currency, available_kopecks, held_kopecks
		FROM bank_accounts WHERE account_id = $1 FOR UPDATE
	`, accountID).Scan(&acc.AccountID, &acc.Currency, &acc.AvailableKopecks, &acc.HeldKopecks)
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, ErrNotFound
	}
	return acc, err
}

func (t *postgresTx) UpdateAccount(ctx context.Context, account Account) error {
	ct, err := t.tx.Exec(ctx, `
		UPDATE bank_accounts
		SET available_kopecks = $2, held_kopecks = $3
		WHERE account_id = $1
	`, account.AccountID, account.AvailableKopecks, account.HeldKopecks)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (t *postgresTx) GetOperation(ctx context.Context, id uuid.UUID) (Operation, string, error) {
	return scanOperation(t.tx.QueryRow(ctx, operationSelect+` WHERE operation_id = $1`, id))
}

func (t *postgresTx) GetOperationByIdempotencyKey(ctx context.Context, key string) (Operation, string, error) {
	return scanOperation(t.tx.QueryRow(ctx, operationSelect+` WHERE idempotency_key = $1`, key))
}

func (t *postgresTx) InsertOperation(ctx context.Context, op Operation, requestHash string) error {
	_, err := t.tx.Exec(ctx, `
		INSERT INTO bank_operations (
			operation_id, account_id, type, status, amount_kopecks, currency,
			parent_operation_id, idempotency_key, request_hash, created_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
	`, op.OperationID, op.AccountID, op.Type, op.Status, op.AmountKopecks, op.Currency,
		op.ParentOperationID, op.IdempotencyKey, requestHash, op.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return ErrIdempotencyConflict
		}
		return err
	}
	return nil
}

func (t *postgresTx) HasSuccessfulChild(ctx context.Context, parentID uuid.UUID, typ OpType) (bool, error) {
	var exists bool
	err := t.tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM bank_operations
			WHERE parent_operation_id = $1 AND type = $2 AND status = 'succeeded'
		)
	`, parentID, typ).Scan(&exists)
	return exists, err
}

const operationSelect = `
	SELECT operation_id, account_id, type, status, amount_kopecks, currency,
	       parent_operation_id, idempotency_key, request_hash, created_at
	FROM bank_operations
`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanOperation(row rowScanner) (Operation, string, error) {
	var (
		op   Operation
		hash string
		typ  string
		st   string
	)
	err := row.Scan(
		&op.OperationID, &op.AccountID, &typ, &st, &op.AmountKopecks, &op.Currency,
		&op.ParentOperationID, &op.IdempotencyKey, &hash, &op.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Operation{}, "", ErrNotFound
	}
	if err != nil {
		return Operation{}, "", err
	}
	op.Type = OpType(typ)
	op.Status = OpStatus(st)
	op.CreatedAt = op.CreatedAt.UTC()
	return op, hash, nil
}

func scanOperationRow(rows pgx.Rows) (Operation, error) {
	var (
		op  Operation
		typ string
		st  string
	)
	err := rows.Scan(
		&op.OperationID, &op.AccountID, &typ, &st, &op.AmountKopecks, &op.Currency,
		&op.ParentOperationID, &op.IdempotencyKey, &op.CreatedAt,
	)
	if err != nil {
		return Operation{}, err
	}
	op.Type = OpType(typ)
	op.Status = OpStatus(st)
	op.CreatedAt = op.CreatedAt.UTC()
	return op, nil
}

func NewPool(ctx context.Context, databaseURL string, maxConns, minConns int32) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	if maxConns > 0 {
		cfg.MaxConns = maxConns
	}
	if minConns > 0 {
		cfg.MinConns = minConns
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect database: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return pool, nil
}
