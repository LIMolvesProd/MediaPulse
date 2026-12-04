package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
)

type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

func NewClient(baseURL, token string, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &Client{
		baseURL: baseURL,
		token:   token,
		httpClient: &http.Client{
			Timeout: timeout,
		},
	}
}

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (c *Client) Reserve(ctx context.Context, key string, orderID, paymentID uuid.UUID) error {
	body := map[string]string{
		"payment_id":    paymentID.String(),
		"payment_state": "held",
	}
	return c.post(ctx, fmt.Sprintf("/internal/orders/%s/reserve", orderID), key, body)
}

func (c *Client) Activate(ctx context.Context, key string, orderID, paymentID uuid.UUID) error {
	body := map[string]string{
		"payment_id":    paymentID.String(),
		"payment_state": "captured",
	}
	return c.post(ctx, fmt.Sprintf("/internal/orders/%s/activate", orderID), key, body)
}

func (c *Client) Cancel(ctx context.Context, key string, orderID, paymentID uuid.UUID) error {
	body := map[string]string{
		"payment_id": paymentID.String(),
	}
	return c.post(ctx, fmt.Sprintf("/internal/orders/%s/cancel", orderID), key, body)
}

func (c *Client) post(ctx context.Context, path, key string, body any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", key)
	req.Header.Set("Authorization", "Bearer "+c.token)

	res, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("platform request: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	payload, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))

	if res.StatusCode == http.StatusOK {
		return nil
	}
	var apiErr apiError
	_ = json.Unmarshal(payload, &apiErr)
	return fmt.Errorf("platform %s: status=%d code=%s message=%s", path, res.StatusCode, apiErr.Code, apiErr.Message)
}
