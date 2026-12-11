package payment

import (
	"context"

	commerceApp "github.com/dexotic/dexotic-lms/backend/internal/commerce/application"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

// Unavailable is the fail-closed provider used when no merchant adapter is
// approved. It never simulates a successful charge or refund.
type Unavailable struct{}

// NewUnavailable builds the fail-closed provider.
func NewUnavailable() *Unavailable { return &Unavailable{} }

func unavailable() error {
	return apperror.New(apperror.CodeUnavailable, "no payment provider is configured; a merchant sandbox requires G1 approval")
}

// CreateIntent refuses to invent a payment intent.
func (Unavailable) CreateIntent(context.Context, commerceApp.IntentInput) (commerceApp.Intent, error) {
	return commerceApp.Intent{}, unavailable()
}

// VerifyWebhook refuses an unsigned callback when no provider is configured.
func (Unavailable) VerifyWebhook(context.Context, map[string]string, []byte) (commerceApp.WebhookEvent, error) {
	return commerceApp.WebhookEvent{}, unavailable()
}

func (Unavailable) RefundProvider() (string, bool) { return "", false }

// Refund refuses to invent a refund.
func (Unavailable) Refund(context.Context, commerceApp.RefundInput) (commerceApp.RefundResult, error) {
	return commerceApp.RefundResult{}, unavailable()
}
