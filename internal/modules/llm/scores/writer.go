package scores

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ScoreWriter enqueues a human score through the ingest service.
type ScoreWriter interface {
	Write(ctx context.Context, s scorePayload) error
}

type scorePayload struct {
	TenantID    uint32   `json:"tenantId"`
	TraceID     string   `json:"traceId"`
	SpanID      string   `json:"spanId"`
	SessionID   string   `json:"sessionId"`
	UserID      string   `json:"userId"`
	Service     string   `json:"service"`
	Environment string   `json:"environment"`
	Name        string   `json:"name"`
	DataType    string   `json:"dataType"`
	Value       *float64 `json:"value,omitempty"`
	StringValue string   `json:"stringValue"`
	Comment     string   `json:"comment"`
}

// HTTPScoreWriter posts human score records to ingest's /internal/llm/scores endpoint.
type HTTPScoreWriter struct {
	endpoint string
	token    string
	client   *http.Client
}

func NewHTTPScoreWriter(internalURL, internalToken string) *HTTPScoreWriter {
	base := strings.TrimRight(strings.TrimSpace(internalURL), "/")
	endpoint := ""
	if base != "" {
		if u, err := url.Parse(base); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
			endpoint = base + "/internal/llm/scores"
		}
	}
	return &HTTPScoreWriter{
		endpoint: endpoint,
		token:    internalToken,
		client:   &http.Client{Timeout: 10 * time.Second},
	}
}

func (w *HTTPScoreWriter) Write(ctx context.Context, s scorePayload) error {
	if w.endpoint == "" || w.token == "" {
		return errors.New("scores writer: ingestion.internal_url and ingestion.internal_token must be configured")
	}
	body, err := json.Marshal(s)
	if err != nil {
		return fmt.Errorf("scores writer: marshal: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, w.endpoint, bytes.NewReader(body)) //nolint:gosec // G704: endpoint comes from validated admin config ingestion.internal_url
	if err != nil {
		return fmt.Errorf("scores writer: request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Token", w.token)

	resp, err := w.client.Do(req) //nolint:gosec // G704: endpoint comes from validated admin config ingestion.internal_url
	if err != nil {
		return fmt.Errorf("scores writer: post: %w", err)
	}
	defer func() { _ = resp.Body.Close() }() // close-after-read
	if resp.StatusCode != http.StatusAccepted {
		return fmt.Errorf("scores writer: ingest returned %s", resp.Status)
	}
	return nil
}
