package redis

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	goredis "github.com/redis/go-redis/v9"

	"mediapulse/services/payments/internal/payment/domain"
)

type IdempotencyCache struct {
	client *goredis.Client
	ttl    time.Duration
}

func NewIdempotencyCache(client *goredis.Client, ttl time.Duration) *IdempotencyCache {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	return &IdempotencyCache{client: client, ttl: ttl}
}

type cachePayload struct {
	ID             string `json:"id"`
	OrderID        string `json:"order_id"`
	AmountKopecks  int64  `json:"amount_kopecks"`
	Currency       string `json:"currency"`
	State          string `json:"state"`
	BankAccountID  string `json:"bank_account_id"`
	IdempotencyKey string `json:"idempotency_key"`
	RequestHash    string `json:"request_hash"`
	CreatedAt      string `json:"created_at"`
	UpdatedAt      string `json:"updated_at"`
}

func (c *IdempotencyCache) Get(ctx context.Context, key string) (domain.Payment, bool, error) {
	raw, err := c.client.Get(ctx, cacheKey(key)).Bytes()
	if err == goredis.Nil {
		return domain.Payment{}, false, nil
	}
	if err != nil {
		return domain.Payment{}, false, err
	}
	var payload cachePayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return domain.Payment{}, false, err
	}
	payment, err := payload.toDomain()
	if err != nil {
		return domain.Payment{}, false, err
	}
	return payment, true, nil
}

func (c *IdempotencyCache) Set(ctx context.Context, payment domain.Payment) error {
	payload := cachePayload{
		ID:             payment.ID.String(),
		OrderID:        payment.OrderID.String(),
		AmountKopecks:  payment.AmountKopecks,
		Currency:       payment.Currency,
		State:          string(payment.State),
		BankAccountID:  payment.BankAccountID,
		IdempotencyKey: payment.IdempotencyKey,
		RequestHash:    payment.RequestHash,
		CreatedAt:      payment.CreatedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAt:      payment.UpdatedAt.UTC().Format(time.RFC3339Nano),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return c.client.Set(ctx, cacheKey(payment.IdempotencyKey), raw, c.ttl).Err()
}

func cacheKey(idempotencyKey string) string {
	return fmt.Sprintf("payments:idempotency:%s", idempotencyKey)
}

func (p cachePayload) toDomain() (domain.Payment, error) {
	id, err := uuid.Parse(p.ID)
	if err != nil {
		return domain.Payment{}, err
	}
	orderID, err := uuid.Parse(p.OrderID)
	if err != nil {
		return domain.Payment{}, err
	}
	created, err := time.Parse(time.RFC3339Nano, p.CreatedAt)
	if err != nil {
		return domain.Payment{}, err
	}
	updated, err := time.Parse(time.RFC3339Nano, p.UpdatedAt)
	if err != nil {
		return domain.Payment{}, err
	}
	return domain.Payment{
		ID:             id,
		OrderID:        orderID,
		AmountKopecks:  p.AmountKopecks,
		Currency:       p.Currency,
		State:          domain.State(p.State),
		BankAccountID:  p.BankAccountID,
		IdempotencyKey: p.IdempotencyKey,
		RequestHash:    p.RequestHash,
		CreatedAt:      created.UTC(),
		UpdatedAt:      updated.UTC(),
	}, nil
}

func NewClient(redisURL string) (*goredis.Client, error) {
	opts, err := goredis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("parse redis url: %w", err)
	}
	return goredis.NewClient(opts), nil
}
