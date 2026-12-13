package bank

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type Service struct {
	store    Store
	notifier *Notifier
	now      func() time.Time
	newID    func() uuid.UUID
}

func NewService(store Store) *Service {
	return &Service{
		store: store,
		now:   func() time.Time { return time.Now().UTC() },
		newID: uuid.New,
	}
}

func (s *Service) SetNotifier(n *Notifier) {
	s.notifier = n
}

func (s *Service) notify(op Operation) {
	if s.notifier != nil {
		s.notifier.NotifyAsync(op)
	}
}

func (s *Service) DeliverWebhook(ctx context.Context, operationID uuid.UUID) (Operation, error) {
	op, err := s.GetOperation(ctx, operationID)
	if err != nil {
		return Operation{}, err
	}
	if s.notifier == nil || !s.notifier.Enabled() {
		return Operation{}, ErrUnavailable
	}
	if err := s.notifier.Notify(ctx, op); err != nil {
		return Operation{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return op, nil
}

func (s *Service) EnsureSeedAccount(ctx context.Context, accountID string, availableKopecks int64) error {
	if accountID == "" || availableKopecks < 0 {
		return ErrInvalidRequest
	}
	return s.store.EnsureAccount(ctx, accountID, CurrencyRUB, availableKopecks)
}

func (s *Service) GetAccount(ctx context.Context, accountID string) (Account, error) {
	return s.store.GetAccount(ctx, accountID)
}

func (s *Service) GetOperation(ctx context.Context, id uuid.UUID) (Operation, error) {
	op, _, err := s.store.GetOperation(ctx, id)
	return op, err
}

func (s *Service) GetByIdempotencyKey(ctx context.Context, key string) (Operation, error) {
	op, _, err := s.store.GetOperationByIdempotencyKey(ctx, key)
	return op, err
}

func (s *Service) ListOperations(ctx context.Context, accountID string, limit int) ([]Operation, error) {
	if limit < 1 || limit > 100 {
		return nil, ErrInvalidRequest
	}
	return s.store.ListOperations(ctx, accountID, limit)
}

func (s *Service) Ping(ctx context.Context) error {
	return s.store.Ping(ctx)
}

func (s *Service) Authorize(ctx context.Context, key string, req AuthorizeRequest) (Operation, error) {
	if key == "" || req.AccountID == "" || req.AmountKopecks < 1 || req.Currency != CurrencyRUB {
		return Operation{}, ErrInvalidRequest
	}
	hash := hashPayload(fmt.Sprintf("authorize|%s|%d|%s", req.AccountID, req.AmountKopecks, req.Currency))

	var out Operation
	err := s.store.WithTx(ctx, func(tx Tx) error {
		if op, err := s.replay(ctx, tx, key, hash); err == nil {
			out = op
			return nil
		} else if err != ErrNotFound {
			return err
		}

		acc, err := tx.GetAccountForUpdate(ctx, req.AccountID)
		if err != nil {
			return err
		}

		op := Operation{
			OperationID:    s.newID(),
			AccountID:      req.AccountID,
			Type:           TypeAuthorize,
			AmountKopecks:  req.AmountKopecks,
			Currency:       req.Currency,
			IdempotencyKey: key,
			CreatedAt:      s.now(),
		}
		if acc.AvailableKopecks < req.AmountKopecks {
			op.Status = StatusDeclined
			if err := tx.InsertOperation(ctx, op, hash); err != nil {
				return err
			}
			out = op
			return nil
		}

		acc.AvailableKopecks -= req.AmountKopecks
		acc.HeldKopecks += req.AmountKopecks
		if err := tx.UpdateAccount(ctx, acc); err != nil {
			return err
		}
		op.Status = StatusSucceeded
		if err := tx.InsertOperation(ctx, op, hash); err != nil {
			return err
		}
		out = op
		return nil
	})
	if err == nil {
		s.notify(out)
	}
	return out, err
}

func (s *Service) Capture(ctx context.Context, key string, req CaptureRequest) (Operation, error) {
	if key == "" || req.AuthorizeOperationID == uuid.Nil {
		return Operation{}, ErrInvalidRequest
	}
	hash := hashPayload(fmt.Sprintf("capture|%s", req.AuthorizeOperationID.String()))

	var out Operation
	err := s.store.WithTx(ctx, func(tx Tx) error {
		if op, err := s.replay(ctx, tx, key, hash); err == nil {
			out = op
			return nil
		} else if err != ErrNotFound {
			return err
		}

		auth, _, err := tx.GetOperation(ctx, req.AuthorizeOperationID)
		if err != nil {
			return err
		}
		if auth.Type != TypeAuthorize {
			return ErrInvalidRequest
		}
		parent := auth.OperationID
		op := Operation{
			OperationID:       s.newID(),
			AccountID:         auth.AccountID,
			Type:              TypeCapture,
			AmountKopecks:     auth.AmountKopecks,
			Currency:          auth.Currency,
			ParentOperationID: &parent,
			IdempotencyKey:    key,
			CreatedAt:         s.now(),
		}
		if auth.Status != StatusSucceeded {
			op.Status = StatusDeclined
			if err := tx.InsertOperation(ctx, op, hash); err != nil {
				return err
			}
			out = op
			return nil
		}

		captured, err := tx.HasSuccessfulChild(ctx, auth.OperationID, TypeCapture)
		if err != nil {
			return err
		}
		voided, err := tx.HasSuccessfulChild(ctx, auth.OperationID, TypeVoid)
		if err != nil {
			return err
		}
		if captured || voided {
			op.Status = StatusDeclined
			if err := tx.InsertOperation(ctx, op, hash); err != nil {
				return err
			}
			out = op
			return nil
		}

		acc, err := tx.GetAccountForUpdate(ctx, auth.AccountID)
		if err != nil {
			return err
		}
		if acc.HeldKopecks < auth.AmountKopecks {
			return fmt.Errorf("%w: held balance inconsistent", ErrConflict)
		}
		acc.HeldKopecks -= auth.AmountKopecks
		if err := tx.UpdateAccount(ctx, acc); err != nil {
			return err
		}
		op.Status = StatusSucceeded
		if err := tx.InsertOperation(ctx, op, hash); err != nil {
			return err
		}
		out = op
		return nil
	})
	if err == nil {
		s.notify(out)
	}
	return out, err
}

func (s *Service) Void(ctx context.Context, key string, req VoidRequest) (Operation, error) {
	if key == "" || req.AuthorizeOperationID == uuid.Nil {
		return Operation{}, ErrInvalidRequest
	}
	hash := hashPayload(fmt.Sprintf("void|%s", req.AuthorizeOperationID.String()))

	var out Operation
	err := s.store.WithTx(ctx, func(tx Tx) error {
		if op, err := s.replay(ctx, tx, key, hash); err == nil {
			out = op
			return nil
		} else if err != ErrNotFound {
			return err
		}

		auth, _, err := tx.GetOperation(ctx, req.AuthorizeOperationID)
		if err != nil {
			return err
		}
		if auth.Type != TypeAuthorize {
			return ErrInvalidRequest
		}
		parent := auth.OperationID
		op := Operation{
			OperationID:       s.newID(),
			AccountID:         auth.AccountID,
			Type:              TypeVoid,
			AmountKopecks:     auth.AmountKopecks,
			Currency:          auth.Currency,
			ParentOperationID: &parent,
			IdempotencyKey:    key,
			CreatedAt:         s.now(),
		}
		if auth.Status != StatusSucceeded {
			op.Status = StatusDeclined
			if err := tx.InsertOperation(ctx, op, hash); err != nil {
				return err
			}
			out = op
			return nil
		}

		captured, err := tx.HasSuccessfulChild(ctx, auth.OperationID, TypeCapture)
		if err != nil {
			return err
		}
		voided, err := tx.HasSuccessfulChild(ctx, auth.OperationID, TypeVoid)
		if err != nil {
			return err
		}
		if captured || voided {
			op.Status = StatusDeclined
			if err := tx.InsertOperation(ctx, op, hash); err != nil {
				return err
			}
			out = op
			return nil
		}

		acc, err := tx.GetAccountForUpdate(ctx, auth.AccountID)
		if err != nil {
			return err
		}
		if acc.HeldKopecks < auth.AmountKopecks {
			return fmt.Errorf("%w: held balance inconsistent", ErrConflict)
		}
		acc.HeldKopecks -= auth.AmountKopecks
		acc.AvailableKopecks += auth.AmountKopecks
		if err := tx.UpdateAccount(ctx, acc); err != nil {
			return err
		}
		op.Status = StatusSucceeded
		if err := tx.InsertOperation(ctx, op, hash); err != nil {
			return err
		}
		out = op
		return nil
	})
	if err == nil {
		s.notify(out)
	}
	return out, err
}

func (s *Service) Refund(ctx context.Context, key string, req RefundRequest) (Operation, error) {
	if key == "" || req.CaptureOperationID == uuid.Nil {
		return Operation{}, ErrInvalidRequest
	}
	hash := hashPayload(fmt.Sprintf("refund|%s", req.CaptureOperationID.String()))

	var out Operation
	err := s.store.WithTx(ctx, func(tx Tx) error {
		if op, err := s.replay(ctx, tx, key, hash); err == nil {
			out = op
			return nil
		} else if err != ErrNotFound {
			return err
		}

		capture, _, err := tx.GetOperation(ctx, req.CaptureOperationID)
		if err != nil {
			return err
		}
		if capture.Type != TypeCapture {
			return ErrInvalidRequest
		}
		parent := capture.OperationID
		op := Operation{
			OperationID:       s.newID(),
			AccountID:         capture.AccountID,
			Type:              TypeRefund,
			AmountKopecks:     capture.AmountKopecks,
			Currency:          capture.Currency,
			ParentOperationID: &parent,
			IdempotencyKey:    key,
			CreatedAt:         s.now(),
		}
		if capture.Status != StatusSucceeded {
			op.Status = StatusDeclined
			if err := tx.InsertOperation(ctx, op, hash); err != nil {
				return err
			}
			out = op
			return nil
		}

		refunded, err := tx.HasSuccessfulChild(ctx, capture.OperationID, TypeRefund)
		if err != nil {
			return err
		}
		if refunded {
			op.Status = StatusDeclined
			if err := tx.InsertOperation(ctx, op, hash); err != nil {
				return err
			}
			out = op
			return nil
		}

		acc, err := tx.GetAccountForUpdate(ctx, capture.AccountID)
		if err != nil {
			return err
		}
		acc.AvailableKopecks += capture.AmountKopecks
		if err := tx.UpdateAccount(ctx, acc); err != nil {
			return err
		}
		op.Status = StatusSucceeded
		if err := tx.InsertOperation(ctx, op, hash); err != nil {
			return err
		}
		out = op
		return nil
	})
	if err == nil {
		s.notify(out)
	}
	return out, err
}

func (s *Service) replay(ctx context.Context, tx Tx, key, hash string) (Operation, error) {
	op, existingHash, err := tx.GetOperationByIdempotencyKey(ctx, key)
	if err != nil {
		return Operation{}, err
	}
	if existingHash != hash {
		return Operation{}, ErrIdempotencyConflict
	}
	return op, nil
}

func hashPayload(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
