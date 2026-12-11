package application

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// DeliveryJob is a leased queue record. Payload is encrypted and never logged.
type DeliveryJob struct {
	ID        uuid.UUID
	LeaseID   uuid.UUID
	Payload   []byte
	ExpiresAt time.Time
	Attempts  int
}

// DeliveryQueue implementations must fence Ack and Retry by lease ID and
// persist leases before returning. A lost lease must never acknowledge a job.
type DeliveryQueue interface {
	Claim(ctx context.Context, now time.Time, leaseUntil time.Time) (*DeliveryJob, error)
	Ack(ctx context.Context, id, leaseID uuid.UUID, at time.Time) error
	Retry(ctx context.Context, id, leaseID uuid.UUID, next time.Time) error
	Discard(ctx context.Context, id, leaseID uuid.UUID, at time.Time) error
}

type DeliveryOpener interface {
	Open(id uuid.UUID, payload []byte) (IdentityMessage, error)
}

// DeliveryWorker sends one leased message at a time. Queue retries are at-least
// once: adapters must use the job ID as a provider idempotency key before this
// worker can guarantee duplicate-safe provider acceptance. Provider acceptance
// does not prove inbox delivery. The provider timeout
// must be shorter than the lease; delivery after an ambiguous failure can be
// repeated with the same idempotency key.
type DeliveryWorker struct {
	Queue      DeliveryQueue
	Opener     DeliveryOpener
	Provider   IdempotentIdentityDelivery
	Clock      Clock
	Lease      time.Duration
	RetryDelay time.Duration
}

// IdempotentIdentityDelivery must use id as the provider's idempotency key.
type IdempotentIdentityDelivery interface {
	SendOnce(ctx context.Context, id uuid.UUID, message IdentityMessage) error
}

func (w DeliveryWorker) ProcessNext(ctx context.Context) (bool, error) {
	if w.Queue == nil || w.Opener == nil || w.Provider == nil || w.Clock == nil || w.Lease <= 0 || w.RetryDelay <= 0 {
		return false, errors.New("invalid identity delivery worker configuration")
	}
	now := w.Clock.Now()
	job, err := w.Queue.Claim(ctx, now, now.Add(w.Lease))
	if err != nil || job == nil {
		return false, err
	}
	if !w.Clock.Now().Before(job.ExpiresAt) {
		return true, w.Queue.Discard(ctx, job.ID, job.LeaseID, w.Clock.Now())
	}
	message, err := w.Opener.Open(job.ID, job.Payload)
	if err != nil {
		// A wrong or rotated key is indistinguishable from corruption here.
		// Preserve the payload for operator recovery rather than destroying it.
		if retryErr := w.Queue.Retry(ctx, job.ID, job.LeaseID, w.Clock.Now().Add(w.RetryDelay)); retryErr != nil {
			return true, retryErr
		}
		return true, ErrIdentityDelivery
	}
	// Avoid knowingly starting delivery after the token has expired while the
	// payload was being opened. A provider can still accept near the deadline.
	if !w.Clock.Now().Before(job.ExpiresAt) {
		return true, w.Queue.Discard(ctx, job.ID, job.LeaseID, w.Clock.Now())
	}
	if err = w.Provider.SendOnce(ctx, job.ID, message); err != nil {
		if ctx.Err() != nil {
			return true, ctx.Err()
		}
		if retryErr := w.Queue.Retry(ctx, job.ID, job.LeaseID, w.Clock.Now().Add(w.RetryDelay)); retryErr != nil {
			return true, retryErr
		}
		return true, ErrIdentityDelivery
	}
	return true, w.Queue.Ack(ctx, job.ID, job.LeaseID, w.Clock.Now())
}
