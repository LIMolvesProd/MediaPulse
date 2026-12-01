package application

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"mediapulse/services/payments/internal/payment/domain"
	"mediapulse/services/payments/internal/payment/saga"
)

var (
	ErrWebhookNotConfigured = errors.New("bank webhook is not configured")
	ErrInvalidSignature     = errors.New("invalid bank webhook signature")
)

type BankWebhookInbox interface {
	TryInsert(ctx context.Context, note BankWebhookNotification, raw []byte) (inserted bool, err error)
	MarkProcessed(ctx context.Context, notificationID uuid.UUID) error
	BumpDuplicate(ctx context.Context, notificationID uuid.UUID) error
}

type BankWebhookNotification struct {
	NotificationID uuid.UUID
	OccurredAt     time.Time
	OperationID    uuid.UUID
	AccountID      string
	Type           string
	Status         string
	AmountKopecks  int64
	Currency       string
	ParentOpID     *uuid.UUID
	IdempotencyKey string
}

type BankWebhookResult struct {
	Accepted  bool
	Duplicate bool
}

func (s *Service) SetBankWebhook(secret string, inbox BankWebhookInbox, steps saga.StepStore) {
	s.webhookSecret = secret
	s.webhookInbox = inbox
	s.webhookSteps = steps
}

func (s *Service) HandleBankWebhook(ctx context.Context, signature string, raw []byte) (BankWebhookResult, error) {
	if s.webhookSecret == "" || s.webhookInbox == nil {
		return BankWebhookResult{}, ErrWebhookNotConfigured
	}
	if !validBankSignature(s.webhookSecret, signature, raw) {
		return BankWebhookResult{}, ErrInvalidSignature
	}

	note, err := parseBankWebhook(raw)
	if err != nil {
		return BankWebhookResult{}, domain.ErrInvalidRequest
	}

	inserted, err := s.webhookInbox.TryInsert(ctx, note, raw)
	if err != nil {
		return BankWebhookResult{}, err
	}
	if !inserted {
		_ = s.webhookInbox.BumpDuplicate(ctx, note.NotificationID)
		return BankWebhookResult{Accepted: true, Duplicate: true}, nil
	}

	if err := s.applyBankWebhook(ctx, note); err != nil {
		s.log.Warn("bank webhook apply failed", "notification_id", note.NotificationID, "error", err)
		// Still ack: notification is stored; recovery/status sync can continue later.
	}
	_ = s.webhookInbox.MarkProcessed(ctx, note.NotificationID)
	return BankWebhookResult{Accepted: true, Duplicate: false}, nil
}

func (s *Service) applyBankWebhook(ctx context.Context, note BankWebhookNotification) error {
	if s.webhookSteps == nil {
		return nil
	}
	step, err := s.findStep(ctx, note)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		return err
	}
	if step.Status == saga.StatusSucceeded || step.Status == saga.StatusDeclined {
		return nil
	}

	confirmed := step
	confirmed.ExternalRef = note.OperationID.String()
	confirmed.ConfirmedAt = s.now()
	switch note.Status {
	case "succeeded":
		confirmed.Status = saga.StatusSucceeded
		confirmed.Detail = "confirmed by bank webhook"
	case "declined":
		confirmed.Status = saga.StatusDeclined
		confirmed.Detail = "declined by bank webhook"
	default:
		return nil
	}
	if err := s.webhookSteps.Upsert(ctx, confirmed); err != nil {
		return err
	}

	payment, err := s.repo.GetByID(ctx, step.PaymentID)
	if err != nil {
		return err
	}
	switch {
	case note.Type == "authorize" && note.Status == "succeeded" && payment.State == domain.StatePending:
		_, err = s.repo.UpdateState(ctx, payment.ID, domain.StateHeld, strPtr("authorize"))
	case note.Type == "authorize" && note.Status == "declined":
		_, err = s.repo.UpdateState(ctx, payment.ID, domain.StateDeclined, nil)
	case note.Type == "capture" && note.Status == "succeeded" && (payment.State == domain.StateHeld || payment.State == domain.StatePending):
		_, err = s.repo.UpdateState(ctx, payment.ID, domain.StateCaptured, strPtr("capture"))
	case note.Type == "void" && note.Status == "succeeded":
		_, err = s.repo.UpdateState(ctx, payment.ID, domain.StateVoided, strPtr("void"))
	case note.Type == "refund" && note.Status == "succeeded":
		_, err = s.repo.UpdateState(ctx, payment.ID, domain.StateRefunded, strPtr("refund"))
	}
	return err
}

func (s *Service) findStep(ctx context.Context, note BankWebhookNotification) (saga.Step, error) {
	if note.IdempotencyKey != "" {
		if step, err := s.webhookSteps.GetByIdempotencyKey(ctx, note.IdempotencyKey); err == nil {
			return step, nil
		} else if !errors.Is(err, domain.ErrNotFound) {
			return saga.Step{}, err
		}
	}
	return s.webhookSteps.GetByExternalRef(ctx, note.OperationID.String())
}

func parseBankWebhook(raw []byte) (BankWebhookNotification, error) {
	var body struct {
		NotificationID string `json:"notification_id"`
		OccurredAt     string `json:"occurred_at"`
		Operation      struct {
			OperationID       string  `json:"operation_id"`
			AccountID         string  `json:"account_id"`
			Type              string  `json:"type"`
			Status            string  `json:"status"`
			AmountKopecks     int64   `json:"amount_kopecks"`
			Currency          string  `json:"currency"`
			ParentOperationID *string `json:"parent_operation_id"`
			IdempotencyKey    string  `json:"idempotency_key"`
		} `json:"operation"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return BankWebhookNotification{}, err
	}
	notificationID, err := uuid.Parse(body.NotificationID)
	if err != nil {
		return BankWebhookNotification{}, err
	}
	operationID, err := uuid.Parse(body.Operation.OperationID)
	if err != nil {
		return BankWebhookNotification{}, err
	}
	occurredAt, err := time.Parse(time.RFC3339, body.OccurredAt)
	if err != nil {
		return BankWebhookNotification{}, err
	}
	switch body.Operation.Type {
	case "authorize", "capture", "void", "refund":
	default:
		return BankWebhookNotification{}, fmt.Errorf("invalid type")
	}
	switch body.Operation.Status {
	case "succeeded", "declined":
	default:
		return BankWebhookNotification{}, fmt.Errorf("invalid status")
	}
	if body.Operation.AccountID == "" || body.Operation.AmountKopecks < 1 || body.Operation.Currency != domain.CurrencyRUB || body.Operation.IdempotencyKey == "" {
		return BankWebhookNotification{}, fmt.Errorf("invalid operation")
	}
	var parent *uuid.UUID
	if body.Operation.ParentOperationID != nil && *body.Operation.ParentOperationID != "" {
		id, err := uuid.Parse(*body.Operation.ParentOperationID)
		if err != nil {
			return BankWebhookNotification{}, err
		}
		parent = &id
	}
	return BankWebhookNotification{
		NotificationID: notificationID,
		OccurredAt:     occurredAt.UTC(),
		OperationID:    operationID,
		AccountID:      body.Operation.AccountID,
		Type:           body.Operation.Type,
		Status:         body.Operation.Status,
		AmountKopecks:  body.Operation.AmountKopecks,
		Currency:       body.Operation.Currency,
		ParentOpID:     parent,
		IdempotencyKey: body.Operation.IdempotencyKey,
	}, nil
}

func validBankSignature(secret, header string, raw []byte) bool {
	header = strings.TrimSpace(header)
	const prefix = "sha256="
	if !strings.HasPrefix(header, prefix) {
		return false
	}
	got, err := hex.DecodeString(strings.TrimPrefix(header, prefix))
	if err != nil || len(got) != sha256.Size {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(raw)
	want := mac.Sum(nil)
	return hmac.Equal(got, want)
}

func SignBankWebhook(secret string, raw []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(raw)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func strPtr(v string) *string { return &v }
