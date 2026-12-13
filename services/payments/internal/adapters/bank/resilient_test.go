package bank

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"mediapulse/services/payments/internal/payment/saga"
)

type stubBank struct {
	calls atomic.Int32
	err   error
}

func (s *stubBank) Authorize(context.Context, string, string, int64, string) (saga.BankOperation, error) {
	s.calls.Add(1)
	if s.err != nil {
		return saga.BankOperation{}, s.err
	}
	return saga.BankOperation{OperationID: uuid.NewString(), Status: "succeeded"}, nil
}
func (s *stubBank) Capture(context.Context, string, uuid.UUID) (saga.BankOperation, error) {
	return saga.BankOperation{}, nil
}
func (s *stubBank) Void(context.Context, string, uuid.UUID) (saga.BankOperation, error) {
	return saga.BankOperation{}, nil
}
func (s *stubBank) Refund(context.Context, string, uuid.UUID) (saga.BankOperation, error) {
	return saga.BankOperation{}, nil
}
func (s *stubBank) GetOperation(context.Context, uuid.UUID) (saga.BankOperation, error) {
	return saga.BankOperation{}, nil
}
func (s *stubBank) FindByIdempotencyKey(context.Context, string) (saga.BankOperation, error) {
	return saga.BankOperation{}, saga.ErrBankOperationNotFound
}

func TestResilientClientOpensCircuit(t *testing.T) {
	stub := &stubBank{err: errors.New("status=503 unavailable")}
	client := NewResilientClient(stub, ResilienceConfig{
		Timeout:          time.Second,
		MaxConcurrent:    2,
		FailureThreshold: 2,
		SuccessThreshold: 1,
		OpenTimeout:      time.Minute,
	})

	_, err := client.Authorize(context.Background(), "k1", "acct", 1, "RUB")
	if !errors.Is(err, saga.ErrTemporary) {
		t.Fatalf("err=%v", err)
	}
	_, err = client.Authorize(context.Background(), "k2", "acct", 1, "RUB")
	if !errors.Is(err, saga.ErrTemporary) {
		t.Fatalf("err=%v", err)
	}
	_, err = client.Authorize(context.Background(), "k3", "acct", 1, "RUB")
	if !errors.Is(err, ErrCircuitOpen) && !errors.Is(err, saga.ErrTemporary) {
		t.Fatalf("want circuit open, got %v", err)
	}
	if stub.calls.Load() != 2 {
		t.Fatalf("calls=%d want 2", stub.calls.Load())
	}
}

func TestResilientClientTreatsServerErrorAsTemporary(t *testing.T) {
	stub := &stubBank{err: &StatusError{Operation: "authorize", Status: 500, Code: "internal_error"}}
	client := NewResilientClient(stub, ResilienceConfig{
		Timeout:          time.Second,
		MaxConcurrent:    2,
		FailureThreshold: 1,
		SuccessThreshold: 1,
		OpenTimeout:      time.Minute,
	})

	_, err := client.Authorize(context.Background(), "k1", "acct", 1, "RUB")
	if !errors.Is(err, saga.ErrTemporary) {
		t.Fatalf("err=%v", err)
	}
	var statusErr *StatusError
	if !errors.As(err, &statusErr) || statusErr.Status != 500 {
		t.Fatalf("status error not preserved: %v", err)
	}

	_, err = client.Authorize(context.Background(), "k2", "acct", 1, "RUB")
	if !errors.Is(err, ErrCircuitOpen) && !errors.Is(err, saga.ErrTemporary) {
		t.Fatalf("want open circuit, got %v", err)
	}
	if stub.calls.Load() != 1 {
		t.Fatalf("calls=%d want 1", stub.calls.Load())
	}
}

func TestResilientClientKeepsCircuitClosedOnPermanentError(t *testing.T) {
	stub := &stubBank{err: &StatusError{Operation: "authorize", Status: 400, Code: "invalid_request"}}
	client := NewResilientClient(stub, ResilienceConfig{
		Timeout:          time.Second,
		MaxConcurrent:    2,
		FailureThreshold: 1,
		SuccessThreshold: 1,
		OpenTimeout:      time.Minute,
	})

	for _, key := range []string{"k1", "k2", "k3"} {
		_, err := client.Authorize(context.Background(), key, "acct", 1, "RUB")
		if err == nil || errors.Is(err, saga.ErrTemporary) {
			t.Fatalf("key=%s err=%v", key, err)
		}
	}
	if stub.calls.Load() != 3 {
		t.Fatalf("calls=%d want 3", stub.calls.Load())
	}
}

func TestResilientClientPassesNotFoundWithoutTrippingBreaker(t *testing.T) {
	stub := &stubBank{err: saga.ErrBankOperationNotFound}
	client := NewResilientClient(stub, ResilienceConfig{
		Timeout:          time.Second,
		MaxConcurrent:    2,
		FailureThreshold: 1,
		SuccessThreshold: 1,
		OpenTimeout:      time.Minute,
	})

	for _, key := range []string{"k1", "k2"} {
		_, err := client.Authorize(context.Background(), key, "acct", 1, "RUB")
		if !errors.Is(err, saga.ErrBankOperationNotFound) {
			t.Fatalf("key=%s err=%v", key, err)
		}
	}
	if stub.calls.Load() != 2 {
		t.Fatalf("calls=%d want 2", stub.calls.Load())
	}
}
