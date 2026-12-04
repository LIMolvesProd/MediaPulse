package bank

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"
)

type Notifier struct {
	url        string
	secret     string
	delay      time.Duration
	httpClient *http.Client
	log        *slog.Logger
}

func NewNotifier(url, secret string, log *slog.Logger) *Notifier {
	return NewNotifierWithDelay(url, secret, 0, log)
}

func NewNotifierWithDelay(url, secret string, delay time.Duration, log *slog.Logger) *Notifier {
	if log == nil {
		log = slog.Default()
	}
	return &Notifier{
		url:    url,
		secret: secret,
		delay:  delay,
		httpClient: &http.Client{
			Timeout: 5 * time.Second,
		},
		log: log,
	}
}

func (n *Notifier) Enabled() bool {
	return n != nil && n.url != "" && n.secret != ""
}

func (n *Notifier) Notify(ctx context.Context, op Operation) error {
	if !n.Enabled() {
		return fmt.Errorf("bank webhook notifier is not configured")
	}
	if n.delay > 0 {
		timer := time.NewTimer(n.delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}
	payload, err := buildWebhookPayload(op)
	if err != nil {
		return err
	}
	sig := signBody(n.secret, payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.url, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Bank-Signature", sig)

	res, err := n.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("bank webhook delivery: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("bank webhook delivery: status=%d", res.StatusCode)
	}
	n.log.Info("bank webhook delivered",
		"operation_id", op.OperationID,
		"type", op.Type,
		"status", op.Status,
	)
	return nil
}

func (n *Notifier) NotifyAsync(op Operation) {
	if !n.Enabled() {
		return
	}
	go func() {
		timeout := 5*time.Second + n.delay
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		if err := n.Notify(ctx, op); err != nil {
			n.log.Warn("bank webhook delivery failed", "operation_id", op.OperationID, "error", err)
		}
	}()
}

func buildWebhookPayload(op Operation) ([]byte, error) {
	var parent any
	if op.ParentOperationID != nil {
		parent = op.ParentOperationID.String()
	} else {
		parent = nil
	}
	body := map[string]any{
		// Stable id so redelivery is an exact replay for Payments inbox dedup.
		"notification_id": op.OperationID.String(),
		"occurred_at":     op.CreatedAt.UTC().Format(time.RFC3339),
		"operation": map[string]any{
			"operation_id":        op.OperationID.String(),
			"account_id":          op.AccountID,
			"type":                op.Type,
			"status":              op.Status,
			"amount_kopecks":      op.AmountKopecks,
			"currency":            op.Currency,
			"parent_operation_id": parent,
			"idempotency_key":     op.IdempotencyKey,
		},
	}
	return json.Marshal(body)
}

func signBody(secret string, raw []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(raw)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}
