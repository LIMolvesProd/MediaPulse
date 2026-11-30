package application

import (
	"context"
	"sync"

	"github.com/google/uuid"

	"mediapulse/services/payments/internal/payment/domain"
)

type memoryRepo struct {
	mu      sync.Mutex
	byID    map[uuid.UUID]domain.Payment
	byKey   map[string]domain.Payment
	byOrder map[uuid.UUID]uuid.UUID
}

func newMemoryRepo() *memoryRepo {
	return &memoryRepo{
		byID:    map[uuid.UUID]domain.Payment{},
		byKey:   map[string]domain.Payment{},
		byOrder: map[uuid.UUID]uuid.UUID{},
	}
}

func (r *memoryRepo) Insert(_ context.Context, payment domain.Payment) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.byKey[payment.IdempotencyKey]; ok {
		return ErrUniqueViolation
	}
	if _, ok := r.byOrder[payment.OrderID]; ok {
		return ErrUniqueViolation
	}
	r.byID[payment.ID] = payment
	r.byKey[payment.IdempotencyKey] = payment
	r.byOrder[payment.OrderID] = payment.ID
	return nil
}

func (r *memoryRepo) GetByID(_ context.Context, id uuid.UUID) (domain.Payment, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.byID[id]
	if !ok {
		return domain.Payment{}, domain.ErrNotFound
	}
	return p, nil
}

func (r *memoryRepo) GetByIdempotencyKey(_ context.Context, key string) (domain.Payment, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.byKey[key]
	if !ok {
		return domain.Payment{}, domain.ErrNotFound
	}
	return p, nil
}

func (r *memoryRepo) UpdateState(_ context.Context, id uuid.UUID, state domain.State, lastStep *string) (domain.Payment, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.byID[id]
	if !ok {
		return domain.Payment{}, domain.ErrNotFound
	}
	p.State = state
	if lastStep != nil {
		p.LastConfirmedStep = lastStep
	}
	r.byID[id] = p
	r.byKey[p.IdempotencyKey] = p
	return p, nil
}

type memoryCache struct {
	mu   sync.Mutex
	data map[string]domain.Payment
	fail bool
}

func newMemoryCache() *memoryCache {
	return &memoryCache{data: map[string]domain.Payment{}}
}

func (c *memoryCache) Get(_ context.Context, key string) (domain.Payment, bool, error) {
	if c.fail {
		return domain.Payment{}, false, ErrUniqueViolation // any error; service ignores via warn path on Set only
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	p, ok := c.data[key]
	return p, ok, nil
}

func (c *memoryCache) Set(_ context.Context, payment domain.Payment) error {
	if c.fail {
		return ErrUniqueViolation
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.data[payment.IdempotencyKey] = payment
	return nil
}
