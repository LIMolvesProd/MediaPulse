package bank

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"
)

// ErrNotFound is a status-API miss. It is not a transport failure.
var ErrNotFound = errors.New("bank operation not found")

// StatusError is a definitive non-2xx answer from the bank. It lets callers
// separate an unavailable bank (5xx/408/429) from a rejected request (4xx).
type StatusError struct {
	Operation string
	Status    int
	Code      string
	Message   string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("bank %s: status=%d code=%s message=%s", e.Operation, e.Status, e.Code, e.Message)
}

type Client struct {
	baseURL    string
	httpClient *http.Client
}

func NewClient(baseURL string, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &Client{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}
}

type Operation struct {
	OperationID string `json:"operation_id"`
	Status      string `json:"status"`
	Type        string `json:"type"`
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (c *Client) Authorize(ctx context.Context, key, accountID string, amountKopecks int64, currency string) (Operation, error) {
	body := map[string]any{
		"account_id":     accountID,
		"amount_kopecks": amountKopecks,
		"currency":       currency,
	}
	return c.postOperation(ctx, "/bank/authorize", key, body)
}

func (c *Client) Capture(ctx context.Context, key string, authorizeOperationID uuid.UUID) (Operation, error) {
	body := map[string]any{
		"authorize_operation_id": authorizeOperationID.String(),
	}
	return c.postOperation(ctx, "/bank/capture", key, body)
}

func (c *Client) Void(ctx context.Context, key string, authorizeOperationID uuid.UUID) (Operation, error) {
	body := map[string]any{
		"authorize_operation_id": authorizeOperationID.String(),
	}
	return c.postOperation(ctx, "/bank/void", key, body)
}

func (c *Client) Refund(ctx context.Context, key string, captureOperationID uuid.UUID) (Operation, error) {
	body := map[string]any{
		"capture_operation_id": captureOperationID.String(),
	}
	return c.postOperation(ctx, "/bank/refund", key, body)
}

func (c *Client) GetOperation(ctx context.Context, operationID uuid.UUID) (Operation, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/bank/operations/"+operationID.String(), nil)
	if err != nil {
		return Operation{}, err
	}
	res, err := c.httpClient.Do(req)
	if err != nil {
		return Operation{}, fmt.Errorf("bank request: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	payload, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode == http.StatusNotFound {
		return Operation{}, ErrNotFound
	}
	if res.StatusCode != http.StatusOK {
		var apiErr apiError
		_ = json.Unmarshal(payload, &apiErr)
		return Operation{}, &StatusError{Operation: "get operation", Status: res.StatusCode, Code: apiErr.Code, Message: apiErr.Message}
	}
	var op Operation
	if err := json.Unmarshal(payload, &op); err != nil {
		return Operation{}, fmt.Errorf("bank decode: %w", err)
	}
	if op.OperationID == "" || op.Status == "" {
		return Operation{}, fmt.Errorf("bank response missing fields")
	}
	return op, nil
}

func (c *Client) FindByIdempotencyKey(ctx context.Context, key string) (Operation, error) {
	endpoint := c.baseURL + "/bank/operations?idempotency_key=" + url.QueryEscape(key)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Operation{}, err
	}
	res, err := c.httpClient.Do(req)
	if err != nil {
		return Operation{}, fmt.Errorf("bank request: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	payload, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode == http.StatusNotFound {
		return Operation{}, ErrNotFound
	}
	if res.StatusCode != http.StatusOK {
		var apiErr apiError
		_ = json.Unmarshal(payload, &apiErr)
		return Operation{}, &StatusError{Operation: "find operation", Status: res.StatusCode, Code: apiErr.Code, Message: apiErr.Message}
	}
	var op Operation
	if err := json.Unmarshal(payload, &op); err != nil {
		return Operation{}, fmt.Errorf("bank decode: %w", err)
	}
	if op.OperationID == "" || op.Status == "" {
		return Operation{}, fmt.Errorf("bank response missing fields")
	}
	return op, nil
}

func (c *Client) postOperation(ctx context.Context, path, key string, body any) (Operation, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return Operation{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(raw))
	if err != nil {
		return Operation{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", key)

	res, err := c.httpClient.Do(req)
	if err != nil {
		return Operation{}, fmt.Errorf("bank request: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	payload, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))

	if res.StatusCode != http.StatusOK {
		var apiErr apiError
		_ = json.Unmarshal(payload, &apiErr)
		return Operation{}, &StatusError{Operation: path, Status: res.StatusCode, Code: apiErr.Code, Message: apiErr.Message}
	}

	var op Operation
	if err := json.Unmarshal(payload, &op); err != nil {
		return Operation{}, fmt.Errorf("bank decode: %w", err)
	}
	if op.OperationID == "" || op.Status == "" {
		return Operation{}, fmt.Errorf("bank response missing fields")
	}
	return op, nil
}
