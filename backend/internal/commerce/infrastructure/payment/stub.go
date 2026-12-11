// Package payment provides the local deterministic payment simulator for WP07.
// It is not a real gateway: no money moves and no vendor is selected. Real
// adapters are a G1 decision; a deployment without one fails closed in the
// application layer instead of falling back to this stub.
package payment

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	commerceApp "github.com/dexotic/dexotic-lms/backend/internal/commerce/application"
	"github.com/dexotic/dexotic-lms/backend/internal/commerce/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

// StubProvider is the provider name recorded on stub payments and events.
const StubProvider = domain.LocalStubProvider

// SignatureHeader is the deterministic local signature header. A real adapter
// replaces it with the provider's own verification scheme.
const SignatureHeader = "x-local-signature"

// Stub is a deterministic in-process payment simulator for tests and local
// demos. It never contacts a network.
type Stub struct{}

// NewStub builds the local simulator.
func NewStub() *Stub { return &Stub{} }

// Sign returns the deterministic signature for a webhook body. It exists so a
// local simulator and its tests can produce a verifiable callback.
func (s *Stub) Sign(body []byte) string {
	sum := sha256.Sum256(append([]byte(StubProvider+"|"), body...))
	return hex.EncodeToString(sum[:])
}

// IntentID returns the stable intent id for an order reference.
func IntentID(reference string) string {
	sum := sha256.Sum256([]byte(StubProvider + "|intent|" + reference))
	return "local-intent-" + hex.EncodeToString(sum[:12])
}

// CreateIntent derives a stable intent from the server reference. The reference
// is the provider-side idempotency key, so a retry returns the same intent.
func (s *Stub) CreateIntent(_ context.Context, in commerceApp.IntentInput) (commerceApp.Intent, error) {
	if in.Reference == "" || in.AmountMinor <= 0 || in.Currency == "" {
		return commerceApp.Intent{}, apperror.New(apperror.CodeValidation, "a stub intent needs a reference, amount and currency")
	}
	id := IntentID(in.Reference)
	return commerceApp.Intent{
		Provider: StubProvider, IntentID: id, Status: "requires_payment",
		RedirectURL: "local-payment://checkout/" + id,
	}, nil
}

type stubWebhook struct {
	EventID     string `json:"eventId"`
	EventType   string `json:"eventType"`
	IntentID    string `json:"intentId"`
	OrderID     string `json:"orderId"`
	AmountMinor int64  `json:"amountMinor"`
	Currency    string `json:"currency"`
}

// VerifyWebhook validates the local signature and decodes the callback. The
// signature is mandatory; an unsigned or altered body is denied.
func (s *Stub) VerifyWebhook(_ context.Context, headers map[string]string, body []byte) (commerceApp.WebhookEvent, error) {
	if headers[SignatureHeader] != s.Sign(body) {
		return commerceApp.WebhookEvent{}, apperror.New(apperror.CodeDenied, "the webhook signature is invalid")
	}
	var in stubWebhook
	if err := json.Unmarshal(body, &in); err != nil {
		return commerceApp.WebhookEvent{}, apperror.New(apperror.CodeValidation, "the webhook body is not valid JSON")
	}
	if in.EventID == "" || in.EventType == "" {
		return commerceApp.WebhookEvent{}, apperror.New(apperror.CodeValidation, "the webhook event is incomplete")
	}
	return commerceApp.WebhookEvent{
		Provider: StubProvider, EventID: in.EventID, EventType: in.EventType,
		IntentID: in.IntentID, OrderID: in.OrderID,
		AmountMinor: in.AmountMinor, Currency: in.Currency, Raw: body,
	}, nil
}

func (*Stub) RefundProvider() (string, bool) { return StubProvider, true }

// Refund derives a stable provider refund id from the server idempotency key.
func (s *Stub) Refund(_ context.Context, in commerceApp.RefundInput) (commerceApp.RefundResult, error) {
	if in.IdempotencyKey == "" || in.AmountMinor <= 0 || in.Currency == "" {
		return commerceApp.RefundResult{}, apperror.New(apperror.CodeValidation, "a stub refund needs a key, amount and currency")
	}
	sum := sha256.Sum256([]byte(StubProvider + "|refund|" + in.IdempotencyKey))
	return commerceApp.RefundResult{
		ProviderRefundID: "local-refund-" + hex.EncodeToString(sum[:12]),
		Status:           "succeeded",
	}, nil
}
