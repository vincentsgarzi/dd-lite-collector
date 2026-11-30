// Package forwarder sends accepted series to the upstream intake.
package forwarder

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/example-org/dd-lite-collector/internal/metrics"
)

type Forwarder struct {
	URL    string
	APIKey string
	Client *http.Client
}

func New(url, apiKey string, timeout time.Duration) *Forwarder {
	return &Forwarder{URL: url, APIKey: apiKey, Client: &http.Client{Timeout: timeout}}
}

// Submit posts series to the upstream URL as one payload.
func (f *Forwarder) Submit(ctx context.Context, series []metrics.Series) error {
	body, err := json.Marshal(metrics.Payload{Series: series})
	if err != nil {
		return fmt.Errorf("forwarder: encode: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.URL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("forwarder: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if f.APIKey != "" {
		req.Header.Set("DD-API-KEY", f.APIKey)
	}
	resp, err := f.Client.Do(req)
	if err != nil {
		return fmt.Errorf("forwarder: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("forwarder: upstream returned %s", resp.Status)
	}
	return nil
}
