package application

import (
	"context"
	"errors"
	"testing"
)

type deliveryFunc func(context.Context, IdentityMessage) error

func (f deliveryFunc) Send(ctx context.Context, message IdentityMessage) error {
	return f(ctx, message)
}

type temporaryFailure struct{}

func (temporaryFailure) Error() string   { return "temporary" }
func (temporaryFailure) Temporary() bool { return true }

func TestRetryingDelivery(t *testing.T) {
	t.Run("retries temporary failure", func(t *testing.T) {
		calls := 0
		d := RetryingDelivery{Attempts: 3, Provider: deliveryFunc(func(context.Context, IdentityMessage) error {
			calls++
			if calls < 3 {
				return temporaryFailure{}
			}
			return nil
		})}
		if err := d.Send(context.Background(), IdentityMessage{}); err != nil || calls != 3 {
			t.Fatalf("error=%v calls=%d", err, calls)
		}
	})
	t.Run("does not retry ambiguous failure", func(t *testing.T) {
		calls := 0
		d := RetryingDelivery{Attempts: 3, Provider: deliveryFunc(func(context.Context, IdentityMessage) error {
			calls++
			return errors.New("unknown outcome")
		})}
		if err := d.Send(context.Background(), IdentityMessage{}); err == nil || calls != 1 {
			t.Fatalf("error=%v calls=%d", err, calls)
		}
	})
	t.Run("exhaustion returns redacted error", func(t *testing.T) {
		calls := 0
		d := RetryingDelivery{Attempts: 2, Provider: deliveryFunc(func(context.Context, IdentityMessage) error {
			calls++
			return temporaryFailure{}
		})}
		err := d.Send(context.Background(), IdentityMessage{Recipient: "private@example.com", Token: "secret"})
		if !errors.Is(err, ErrIdentityDelivery) || calls != 2 || err.Error() != "identity message delivery failed" {
			t.Fatalf("error=%v calls=%d", err, calls)
		}
	})
	t.Run("cancelled context prevents sending", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		calls := 0
		d := RetryingDelivery{Attempts: 2, Provider: deliveryFunc(func(context.Context, IdentityMessage) error { calls++; return nil })}
		if err := d.Send(ctx, IdentityMessage{}); !errors.Is(err, context.Canceled) || calls != 0 {
			t.Fatalf("error=%v calls=%d", err, calls)
		}
	})
}
