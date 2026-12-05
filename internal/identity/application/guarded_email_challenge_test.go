package application

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"testing"
	"time"
)

type attemptFixture struct {
	allowed bool
	err     error
	calls   int
}

func (a *attemptFixture) Charge(context.Context, []AttemptBucket) (bool, time.Duration, error) {
	a.calls++
	return a.allowed, time.Minute, a.err
}

type challengeFixture struct{ issued, consumed int }

func (c *challengeFixture) Issue(context.Context, string, string, time.Time) (bool, error) {
	c.issued++
	return false, nil
}
func (c *challengeFixture) Consume(context.Context, string) (bool, error) {
	c.consumed++
	return true, nil
}

type deliveryFixture struct{}

func (deliveryFixture) SendVerification(context.Context, string, string, time.Time) error { return nil }

type guardedClock struct{}

func (guardedClock) Now() time.Time { return time.Now() }

type guardedQueueFixture struct{ enqueued int }

func (q *guardedQueueFixture) Enqueue(context.Context, uuid.UUID, string, []byte, time.Time) error {
	q.enqueued++
	return nil
}
func (q *guardedQueueFixture) Claim(context.Context, time.Duration, int) (*EmailDeliveryJob, error) {
	return nil, nil
}
func (q *guardedQueueFixture) Acknowledge(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return false, nil
}
func (q *guardedQueueFixture) Fail(context.Context, uuid.UUID, uuid.UUID, time.Duration, int) (bool, error) {
	return false, nil
}

func TestGuardedEmailChallengeFailsClosed(t *testing.T) {
	attempts := &attemptFixture{}
	limiter, err := NewAttemptLimiter(attempts, []byte("12345678901234567890123456789012"))
	if err != nil {
		t.Fatal(err)
	}
	store := &challengeFixture{}
	service, err := NewEmailChallengeService(store, deliveryFixture{}, guardedClock{}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	queue := &guardedQueueFixture{}
	cipher, err := NewEmailQueueCipher("test", map[string][]byte{"test": []byte("12345678901234567890123456789012")})
	if err != nil {
		t.Fatal(err)
	}
	queued, err := NewQueuedEmailChallenges(queue, cipher, guardedClock{}, time.Minute, service)
	if err != nil {
		t.Fatal(err)
	}
	policy := AttemptPolicy{Limit: 1, Window: time.Minute}
	guard, err := NewGuardedEmailChallenges(queued, limiter, EmailChallengePolicies{RequestEmail: policy, RequestNetwork: policy, ConfirmNetwork: policy})
	if err != nil {
		t.Fatal(err)
	}
	var limited *AttemptLimitError
	if err := guard.Request(context.Background(), "person@example.test", "trusted-network"); !errors.As(err, &limited) || limited.RetryAfter != time.Minute || queue.enqueued != 0 {
		t.Fatalf("request not limited: %v", err)
	}
	if err := guard.Confirm(context.Background(), "invalid", "trusted-network"); !errors.As(err, &limited) || store.consumed != 0 {
		t.Fatalf("confirmation not limited: %v", err)
	}
	attempts.allowed = true
	if err := guard.Request(context.Background(), "person@example.test", "trusted-network"); err != nil || queue.enqueued != 1 || store.issued != 0 {
		t.Fatalf("allowed request: %v", err)
	}
	before := attempts.calls
	if err := guard.Request(context.Background(), "person@example.test", ""); err == nil || attempts.calls != before || queue.enqueued != 1 {
		t.Fatalf("missing network accepted: %v", err)
	}
	if _, err := NewGuardedEmailChallenges(queued, limiter, EmailChallengePolicies{}); err == nil {
		t.Fatal("empty policy accepted")
	}
}
