package sources

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

type WebhookPusher struct {
	url    string
	client *http.Client
	store  *Store
	logger *slog.Logger
}

func NewWebhookPusher(url string, store *Store, logger *slog.Logger) *WebhookPusher {
	return &WebhookPusher{
		url:    url,
		client: &http.Client{Timeout: 10 * time.Second},
		store:  store,
		logger: logger,
	}
}

func (p *WebhookPusher) PushAll(ctx context.Context) error {
	if p.url == "" {
		return fmt.Errorf("PLATFORM_WEBHOOK_URL is empty")
	}
	for _, pub := range p.store.WebhookPublications() {
		if err := p.pushOne(ctx, pub); err != nil {
			return err
		}
	}
	return nil
}

func (p *WebhookPusher) pushOne(ctx context.Context, pub Publication) error {
	body, err := json.Marshal(pub)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusOK:
		p.logger.Info("webhook delivered", "external_id", pub.ExternalID, "status", resp.StatusCode)
		return nil
	case resp.StatusCode == http.StatusServiceUnavailable:
		return fmt.Errorf("platform unavailable (503)")
	case resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusConflict:
		return fmt.Errorf("terminal response %d for %s", resp.StatusCode, pub.ExternalID)
	default:
		return fmt.Errorf("unexpected status %d", resp.StatusCode)
	}
}

func (p *WebhookPusher) RunPeriodic(ctx context.Context, every time.Duration) {
	if every <= 0 || p.url == "" {
		return
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := p.PushAll(ctx); err != nil {
				p.logger.Warn("periodic webhook push failed", "error", err)
			}
		}
	}
}
