package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

type relayStoreStub struct {
	claim  *Claim
	ack    bool
	failed bool
	code   string
	delay  time.Duration
}

func (s *relayStoreStub) Claim(context.Context, time.Duration, int) (*Claim, error) {
	return s.claim, nil
}
func (s *relayStoreStub) Acknowledge(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return s.ack, nil
}
func (s *relayStoreStub) Fail(_ context.Context, _, _ uuid.UUID, _ int, delay time.Duration, code string) (bool, error) {
	s.failed = true
	s.delay = delay
	s.code = code
	return true, nil
}

type publisherStub struct {
	calls int
	err   error
	last  Event
}

func (s *publisherStub) Publish(_ context.Context, event Event) error {
	s.calls++
	s.last = event
	return s.err
}

func TestRelayValidatesAndSanitizesFailures(t *testing.T) {
	policy := RelayPolicy{Lease: time.Second, BaseDelay: 10 * time.Millisecond, MaxDelay: time.Second, MaxAttempts: 2}
	event := Event{EventID: uuid.New(), EventType: "test.event", SchemaVersion: 1, AggregateID: uuid.NewString(), AggregateVer: 1, OccurredAt: time.Now()}
	for _, tc := range []struct {
		name       string
		payload    string
		publishErr error
		want       error
		state      RelayState
		code       string
	}{
		{"published", `{}`, nil, nil, RelayPublished, ""},
		{"invalid envelope", `[]`, nil, ErrInvalidEnvelope, RelayRetry, "invalid_envelope"},
		{"delivery failure", `{}`, errors.New("sensitive provider detail"), ErrDeliveryFailed, RelayRetry, "delivery_failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &relayStoreStub{claim: &Claim{Event: event, Payload: []byte(tc.payload), LeaseToken: uuid.New(), Attempt: 1}, ack: true}
			publisher := &publisherStub{err: tc.publishErr}
			relay, err := NewRelay(store, publisher, policy)
			if err != nil {
				t.Fatal(err)
			}
			result, err := relay.RunOne(context.Background())
			if !errors.Is(err, tc.want) || result.State != tc.state || store.code != tc.code {
				t.Fatalf("result=%+v error=%v code=%s", result, err, store.code)
			}
			if tc.want != nil && (!store.failed || store.delay < 5*time.Millisecond || store.delay > 10*time.Millisecond) {
				t.Fatalf("failure not scheduled: %+v", store)
			}
			if tc.code == "invalid_envelope" && publisher.calls != 0 {
				t.Fatal("invalid event published")
			}
		})
	}
}

func TestRelayRejectsInvalidPolicyAndLostLease(t *testing.T) {
	store := &relayStoreStub{claim: &Claim{Event: Event{EventID: uuid.New(), EventType: "test", SchemaVersion: 1, AggregateID: "a", AggregateVer: 1, OccurredAt: time.Now()}, Payload: []byte(`{}`), LeaseToken: uuid.New(), Attempt: 1}}
	policy := RelayPolicy{Lease: time.Second, BaseDelay: time.Millisecond, MaxDelay: time.Second, MaxAttempts: 2}
	if _, err := NewRelay(store, &publisherStub{}, RelayPolicy{}); err == nil {
		t.Fatal("invalid configuration accepted")
	}
	relay, err := NewRelay(store, &publisherStub{}, policy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := relay.RunOne(context.Background()); !errors.Is(err, ErrLeaseLost) {
		t.Fatalf("error=%v", err)
	}
}

func TestRelayPreservesLargeJSONNumbers(t *testing.T) {
	store := &relayStoreStub{claim: &Claim{Event: Event{EventID: uuid.New(), EventType: "test", SchemaVersion: 1, AggregateID: "a", AggregateVer: 1, OccurredAt: time.Now()}, Payload: []byte(`{"value":9007199254740993}`), LeaseToken: uuid.New(), Attempt: 1}, ack: true}
	publisher := &publisherStub{}
	relay, err := NewRelay(store, publisher, RelayPolicy{Lease: time.Second, BaseDelay: time.Millisecond, MaxDelay: time.Second, MaxAttempts: 2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := relay.RunOne(context.Background()); err != nil {
		t.Fatal(err)
	}
	if value, ok := publisher.last.Payload["value"].(json.Number); !ok || value.String() != "9007199254740993" {
		t.Fatalf("number=%v", publisher.last.Payload["value"])
	}
}
