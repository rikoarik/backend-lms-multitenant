package application

import (
	"context"
	"errors"
	"time"
)

var ErrIdentityDelivery = errors.New("identity message delivery failed")

// IdentityMessage contains a confidential, single-use token. Delivery adapters
// must not log the recipient, token or provider response bodies.
type IdentityMessage struct {
	Recipient string
	Token     string
	Purpose   string
}

// IdentityDelivery sends a message to the provider. A nil error means provider
// acceptance, not proof that the recipient received the message.
type IdentityDelivery interface {
	Send(ctx context.Context, message IdentityMessage) error
}

// TemporaryDeliveryError is implemented by adapters only for failures that can
// safely be retried. Ambiguous acceptance must be handled by provider-side
// idempotency before an adapter marks it retryable.
type TemporaryDeliveryError interface {
	error
	Temporary() bool
}

// RetryingDelivery retries only explicitly temporary failures, honoring context
// cancellation. Attempts includes the first call; no message is persisted here.
type RetryingDelivery struct {
	Provider IdentityDelivery
	Attempts int
	Delay    time.Duration
}

func (d RetryingDelivery) Send(ctx context.Context, message IdentityMessage) error {
	if d.Provider == nil || d.Attempts < 1 || d.Delay < 0 {
		return errors.New("invalid identity delivery configuration")
	}
	for attempt := 0; attempt < d.Attempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := d.Provider.Send(ctx, message)
		if err == nil {
			return nil
		}
		var temporary TemporaryDeliveryError
		if !errors.As(err, &temporary) || !temporary.Temporary() || attempt+1 == d.Attempts {
			return ErrIdentityDelivery
		}
		timer := time.NewTimer(d.Delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	panic("unreachable")
}
