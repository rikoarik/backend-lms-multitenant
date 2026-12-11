package delivery

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/identity/application"
)

// HTTPProvider sends messages to an explicitly configured gateway. The gateway
// must enforce Idempotency-Key for at least the lifetime of queued jobs.
type HTTPProvider struct {
	Endpoint string
	APIKey   string
	Client   *http.Client
}

func NewHTTPProvider(endpoint, apiKey string) (*HTTPProvider, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" || apiKey == "" {
		return nil, errors.New("invalid identity delivery gateway configuration")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	return &HTTPProvider{Endpoint: endpoint, APIKey: apiKey, Client: &http.Client{Timeout: 10 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func (p *HTTPProvider) SendOnce(ctx context.Context, id uuid.UUID, message application.IdentityMessage) error {
	payload, err := json.Marshal(message)
	if err != nil {
		return application.ErrIdentityDelivery
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.Endpoint, bytes.NewReader(payload))
	if err != nil {
		return application.ErrIdentityDelivery
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.APIKey)
	req.Header.Set("Idempotency-Key", id.String())
	resp, err := p.Client.Do(req)
	if err != nil {
		return application.ErrIdentityDelivery
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return application.ErrIdentityDelivery
	}
	return nil
}
