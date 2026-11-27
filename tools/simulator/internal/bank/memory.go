package bank

import (
	"context"
	"sync"

	"github.com/google/uuid"
)

type MemoryStore struct {
	mu         sync.Mutex
	accounts   map[string]Account
	operations map[uuid.UUID]storedOp
	byKey      map[string]uuid.UUID
	order      []uuid.UUID
}

type storedOp struct {
	op   Operation
	hash string
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		accounts:   map[string]Account{},
		operations: map[uuid.UUID]storedOp{},
		byKey:      map[string]uuid.UUID{},
	}
}

func (s *MemoryStore) EnsureAccount(_ context.Context, accountID, currency string, availableKopecks int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.accounts[accountID]; ok {
		return nil
	}
	s.accounts[accountID] = Account{
		AccountID:        accountID,
		Currency:         currency,
		AvailableKopecks: availableKopecks,
		HeldKopecks:      0,
	}
	return nil
}

func (s *MemoryStore) GetAccount(_ context.Context, accountID string) (Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	acc, ok := s.accounts[accountID]
	if !ok {
		return Account{}, ErrNotFound
	}
	return acc, nil
}

func (s *MemoryStore) GetOperation(_ context.Context, id uuid.UUID) (Operation, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	stored, ok := s.operations[id]
	if !ok {
		return Operation{}, "", ErrNotFound
	}
	return stored.op, stored.hash, nil
}

func (s *MemoryStore) GetOperationByIdempotencyKey(_ context.Context, key string) (Operation, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.byKey[key]
	if !ok {
		return Operation{}, "", ErrNotFound
	}
	stored := s.operations[id]
	return stored.op, stored.hash, nil
}

func (s *MemoryStore) ListOperations(_ context.Context, accountID string, limit int) ([]Operation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.accounts[accountID]; !ok {
		return nil, ErrNotFound
	}
	out := make([]Operation, 0, limit)
	for i := len(s.order) - 1; i >= 0 && len(out) < limit; i-- {
		op := s.operations[s.order[i]].op
		if op.AccountID == accountID {
			out = append(out, op)
		}
	}
	return out, nil
}

func (s *MemoryStore) Ping(context.Context) error { return nil }

func (s *MemoryStore) WithTx(ctx context.Context, fn func(tx Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return fn(&memoryTx{s: s})
}

type memoryTx struct {
	s *MemoryStore
}

func (t *memoryTx) GetAccountForUpdate(_ context.Context, accountID string) (Account, error) {
	acc, ok := t.s.accounts[accountID]
	if !ok {
		return Account{}, ErrNotFound
	}
	return acc, nil
}

func (t *memoryTx) UpdateAccount(_ context.Context, account Account) error {
	if _, ok := t.s.accounts[account.AccountID]; !ok {
		return ErrNotFound
	}
	t.s.accounts[account.AccountID] = account
	return nil
}

func (t *memoryTx) GetOperation(_ context.Context, id uuid.UUID) (Operation, string, error) {
	stored, ok := t.s.operations[id]
	if !ok {
		return Operation{}, "", ErrNotFound
	}
	return stored.op, stored.hash, nil
}

func (t *memoryTx) GetOperationByIdempotencyKey(_ context.Context, key string) (Operation, string, error) {
	id, ok := t.s.byKey[key]
	if !ok {
		return Operation{}, "", ErrNotFound
	}
	stored := t.s.operations[id]
	return stored.op, stored.hash, nil
}

func (t *memoryTx) InsertOperation(_ context.Context, op Operation, requestHash string) error {
	if _, ok := t.s.byKey[op.IdempotencyKey]; ok {
		return ErrIdempotencyConflict
	}
	t.s.operations[op.OperationID] = storedOp{op: op, hash: requestHash}
	t.s.byKey[op.IdempotencyKey] = op.OperationID
	t.s.order = append(t.s.order, op.OperationID)
	return nil
}

func (t *memoryTx) HasSuccessfulChild(_ context.Context, parentID uuid.UUID, typ OpType) (bool, error) {
	for _, stored := range t.s.operations {
		op := stored.op
		if op.ParentOperationID != nil && *op.ParentOperationID == parentID &&
			op.Type == typ && op.Status == StatusSucceeded {
			return true, nil
		}
	}
	return false, nil
}
