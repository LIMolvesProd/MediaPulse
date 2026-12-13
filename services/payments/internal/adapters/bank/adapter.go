package bank

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"mediapulse/services/payments/internal/payment/saga"
)

// SagaClient adapts HTTP bank client to the saga.BankClient port.
type SagaClient struct {
	Client *Client
}

func (a SagaClient) Authorize(ctx context.Context, key, accountID string, amountKopecks int64, currency string) (saga.BankOperation, error) {
	op, err := a.Client.Authorize(ctx, key, accountID, amountKopecks, currency)
	if err != nil {
		return saga.BankOperation{}, err
	}
	return saga.BankOperation{OperationID: op.OperationID, Status: op.Status}, nil
}

func (a SagaClient) Capture(ctx context.Context, key string, authorizeOperationID uuid.UUID) (saga.BankOperation, error) {
	op, err := a.Client.Capture(ctx, key, authorizeOperationID)
	if err != nil {
		return saga.BankOperation{}, err
	}
	return saga.BankOperation{OperationID: op.OperationID, Status: op.Status}, nil
}

func (a SagaClient) Void(ctx context.Context, key string, authorizeOperationID uuid.UUID) (saga.BankOperation, error) {
	op, err := a.Client.Void(ctx, key, authorizeOperationID)
	if err != nil {
		return saga.BankOperation{}, err
	}
	return saga.BankOperation{OperationID: op.OperationID, Status: op.Status}, nil
}

func (a SagaClient) Refund(ctx context.Context, key string, captureOperationID uuid.UUID) (saga.BankOperation, error) {
	op, err := a.Client.Refund(ctx, key, captureOperationID)
	if err != nil {
		return saga.BankOperation{}, err
	}
	return saga.BankOperation{OperationID: op.OperationID, Status: op.Status}, nil
}

func (a SagaClient) GetOperation(ctx context.Context, operationID uuid.UUID) (saga.BankOperation, error) {
	op, err := a.Client.GetOperation(ctx, operationID)
	return mapOperation(op, err)
}

func (a SagaClient) FindByIdempotencyKey(ctx context.Context, key string) (saga.BankOperation, error) {
	op, err := a.Client.FindByIdempotencyKey(ctx, key)
	return mapOperation(op, err)
}

func mapOperation(op Operation, err error) (saga.BankOperation, error) {
	if errors.Is(err, ErrNotFound) {
		return saga.BankOperation{}, saga.ErrBankOperationNotFound
	}
	if err != nil {
		return saga.BankOperation{}, err
	}
	return saga.BankOperation{OperationID: op.OperationID, Status: op.Status, Type: op.Type}, nil
}
