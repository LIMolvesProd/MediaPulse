package reconciliation

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

type fakeBank struct {
	byID  map[uuid.UUID]Operation
	byKey map[string]Operation
}

func (f fakeBank) GetOperation(_ context.Context, id uuid.UUID) (Operation, error) {
	op, ok := f.byID[id]
	if !ok {
		return Operation{}, ErrNotFound
	}
	return op, nil
}

func (f fakeBank) FindByIdempotencyKey(_ context.Context, key string) (Operation, error) {
	op, ok := f.byKey[key]
	if !ok {
		return Operation{}, ErrNotFound
	}
	return op, nil
}

func TestLookupUsesOperationIDBeforeKey(t *testing.T) {
	id := uuid.New()
	bank := fakeBank{
		byID:  map[uuid.UUID]Operation{id: {OperationID: id.String(), Status: "succeeded", Type: "authorize"}},
		byKey: map[string]Operation{"k": {OperationID: "other", Status: "declined"}},
	}
	op, err := Lookup(context.Background(), bank, id.String(), "k")
	if err != nil || op.OperationID != id.String() || op.Status != "succeeded" {
		t.Fatalf("op=%+v err=%v", op, err)
	}
}

func TestLookupFallsBackToIdempotencyKey(t *testing.T) {
	bank := fakeBank{byKey: map[string]Operation{
		"pay-auth": {OperationID: "op-1", Status: "succeeded", Type: "authorize"},
	}}
	op, err := Lookup(context.Background(), bank, "", "pay-auth")
	if err != nil || op.OperationID != "op-1" {
		t.Fatalf("op=%+v err=%v", op, err)
	}
}

func TestLookupNotRecorded(t *testing.T) {
	_, err := Lookup(context.Background(), fakeBank{}, "", "missing")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err=%v", err)
	}
}
