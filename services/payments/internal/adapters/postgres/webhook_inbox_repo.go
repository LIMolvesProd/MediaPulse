package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"mediapulse/services/payments/internal/payment/application"
)

type WebhookInboxRepo struct {
	pool *pgxpool.Pool
}

func NewWebhookInboxRepo(pool *pgxpool.Pool) *WebhookInboxRepo {
	return &WebhookInboxRepo{pool: pool}
}

func (r *WebhookInboxRepo) TryInsert(ctx context.Context, note application.BankWebhookNotification, raw []byte) (bool, error) {
	_, err := r.pool.Exec(ctx, `
		INSERT INTO payments.bank_webhook_inbox (
			notification_id, operation_id, operation_type, operation_status, payload, received_at
		) VALUES ($1,$2,$3,$4,$5,now())
	`, note.NotificationID, note.OperationID, note.Type, note.Status, raw)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (r *WebhookInboxRepo) MarkProcessed(ctx context.Context, notificationID uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE payments.bank_webhook_inbox
		SET processed_at = COALESCE(processed_at, now())
		WHERE notification_id = $1
	`, notificationID)
	return err
}

func (r *WebhookInboxRepo) BumpDuplicate(ctx context.Context, notificationID uuid.UUID) error {
	ct, err := r.pool.Exec(ctx, `
		UPDATE payments.bank_webhook_inbox
		SET duplicate_count = duplicate_count + 1
		WHERE notification_id = $1
	`, notificationID)
	if err != nil {
		return err
	}
	if ct.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}
