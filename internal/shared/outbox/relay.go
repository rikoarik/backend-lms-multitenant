package outbox

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrDeliveryFailed  = errors.New("outbox delivery failed")
	ErrInvalidEnvelope = errors.New("invalid outbox envelope")
	ErrLeaseLost       = errors.New("outbox delivery lease lost")
)

type Claim struct {
	Event      Event
	Payload    []byte
	LeaseToken uuid.UUID
	Attempt    int
	Exhausted  bool
}

type RelayStore interface {
	Claim(ctx context.Context, lease time.Duration, maxAttempts int) (*Claim, error)
	Acknowledge(ctx context.Context, eventID, leaseToken uuid.UUID) (bool, error)
	Fail(ctx context.Context, eventID, leaseToken uuid.UUID, maxAttempts int, delay time.Duration, code string) (bool, error)
}

type EventPublisher interface {
	Publish(ctx context.Context, event Event) error
}

type RelayPolicy struct {
	Lease       time.Duration
	BaseDelay   time.Duration
	MaxDelay    time.Duration
	MaxAttempts int
}

type RelayState string

const (
	RelayIdle      RelayState = "idle"
	RelayPublished RelayState = "published"
	RelayRetry     RelayState = "retry"
	RelayDead      RelayState = "dead"
)

type RelayResult struct {
	EventID uuid.UUID
	State   RelayState
}
type Relay struct {
	store     RelayStore
	publisher EventPublisher
	policy    RelayPolicy
}

func NewRelay(store RelayStore, publisher EventPublisher, policy RelayPolicy) (*Relay, error) {
	validDuration := func(d time.Duration) bool {
		return d >= time.Millisecond && d <= 24*time.Hour && d%time.Millisecond == 0
	}
	if store == nil || publisher == nil || !validDuration(policy.Lease) || !validDuration(policy.BaseDelay) || !validDuration(policy.MaxDelay) || policy.BaseDelay > policy.MaxDelay || policy.MaxAttempts <= 0 || int64(policy.MaxAttempts) > 2147483647 {
		return nil, errors.New("invalid outbox relay configuration")
	}
	return &Relay{store: store, publisher: publisher, policy: policy}, nil
}

// RunOne may deliver an event more than once if publishing succeeds but the
// acknowledgement fails. Consumers must deduplicate by EventID.
func (r *Relay) RunOne(ctx context.Context) (RelayResult, error) {
	claim, err := r.store.Claim(ctx, r.policy.Lease, r.policy.MaxAttempts)
	if err != nil {
		return RelayResult{}, err
	}
	if claim == nil {
		return RelayResult{State: RelayIdle}, nil
	}
	result := RelayResult{EventID: claim.Event.EventID}
	if claim.Exhausted {
		result.State = RelayDead
		return result, nil
	}
	if claim.Event.EventID == uuid.Nil || claim.LeaseToken == uuid.Nil || claim.Attempt <= 0 {
		return result, ErrInvalidEnvelope
	}
	var payload map[string]any
	decoder := json.NewDecoder(bytes.NewReader(claim.Payload))
	decoder.UseNumber()
	if err := decoder.Decode(&payload); err != nil || payload == nil || !validEvent(claim.Event) {
		return r.fail(ctx, claim, "invalid_envelope", ErrInvalidEnvelope)
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return r.fail(ctx, claim, "invalid_envelope", ErrInvalidEnvelope)
	}
	claim.Event.Payload = payload
	publishCtx, cancel := context.WithTimeout(ctx, r.policy.Lease)
	err = r.publisher.Publish(publishCtx, claim.Event)
	cancel()
	if err != nil {
		return r.fail(ctx, claim, "delivery_failed", ErrDeliveryFailed)
	}
	ok, err := r.store.Acknowledge(ctx, claim.Event.EventID, claim.LeaseToken)
	if err != nil {
		return result, err
	}
	if !ok {
		return result, ErrLeaseLost
	}
	result.State = RelayPublished
	return result, nil
}

func validEvent(e Event) bool {
	return e.EventID != uuid.Nil && strings.TrimSpace(e.EventType) != "" && e.SchemaVersion > 0 && strings.TrimSpace(e.AggregateID) != "" && e.AggregateVer > 0 && !e.OccurredAt.IsZero() && (e.TenantID == nil || *e.TenantID != uuid.Nil)
}

func (r *Relay) fail(ctx context.Context, claim *Claim, code string, failure error) (RelayResult, error) {
	result := RelayResult{EventID: claim.Event.EventID, State: RelayRetry}
	delay, err := retryDelay(r.policy, claim.Attempt)
	if err != nil {
		return result, err
	}
	ok, err := r.store.Fail(ctx, claim.Event.EventID, claim.LeaseToken, r.policy.MaxAttempts, delay, code)
	if err != nil {
		return result, err
	}
	if !ok {
		return result, ErrLeaseLost
	}
	if claim.Attempt >= r.policy.MaxAttempts {
		result.State = RelayDead
	}
	return result, failure
}

// Equal jitter avoids synchronized retry storms while respecting the cap.
func retryDelay(policy RelayPolicy, attempt int) (time.Duration, error) {
	cap := policy.BaseDelay
	for i := 1; i < attempt && cap < policy.MaxDelay; i++ {
		if cap > policy.MaxDelay/2 {
			cap = policy.MaxDelay
		} else {
			cap *= 2
		}
	}
	minimum := cap / 2
	if minimum < time.Millisecond {
		minimum = time.Millisecond
	}
	minMS, maxMS := minimum.Milliseconds(), cap.Milliseconds()
	n, err := rand.Int(rand.Reader, big.NewInt(maxMS-minMS+1))
	if err != nil {
		return 0, errors.New("outbox retry jitter unavailable")
	}
	return time.Duration(minMS+n.Int64()) * time.Millisecond, nil
}
