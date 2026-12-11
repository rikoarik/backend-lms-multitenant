package delivery

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/identity/application"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/clock"
)

type lifecycleQueue struct {
	application.DeliveryQueue
	job     application.DeliveryJob
	retryAt time.Time
	ack     bool
}

func (q *lifecycleQueue) Claim(_ context.Context, now, _ time.Time) (*application.DeliveryJob, error) {
	if q.ack || now.Before(q.retryAt) {
		return nil, nil
	}
	q.job.LeaseID = uuid.New()
	return &q.job, nil
}

func (q *lifecycleQueue) Retry(_ context.Context, id, leaseID uuid.UUID, next time.Time) error {
	if q.job.ID != id || q.job.LeaseID != leaseID {
		return application.ErrIdentityDelivery
	}
	q.retryAt = next
	return nil
}

func (q *lifecycleQueue) Ack(_ context.Context, id, leaseID uuid.UUID, _ time.Time) error {
	if q.job.ID != id || q.job.LeaseID != leaseID {
		return application.ErrIdentityDelivery
	}
	q.ack = true
	return nil
}

func TestSealedDeliveryRetriesWithSameGatewayKey(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	id := uuid.New()
	message := application.IdentityMessage{Recipient: "owner@example.test", Token: "isolated-code", Purpose: "password_reset"}
	sealer, err := NewSealer(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	payload, err := sealer.Seal(id, message)
	if err != nil {
		t.Fatal(err)
	}
	queue := &lifecycleQueue{job: application.DeliveryJob{ID: id, Payload: payload, ExpiresAt: now.Add(time.Hour)}}
	requests := make(chan string, 2)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var got application.IdentityMessage
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil || got != message {
			t.Errorf("unexpected gateway payload: %v", err)
		}
		select {
		case requests <- r.Header.Get("Idempotency-Key"):
		default:
			t.Error("unexpected extra gateway attempt")
		}
		if len(requests) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()
	provider, err := NewHTTPProvider(server.URL, "isolated-key")
	if err != nil {
		t.Fatal(err)
	}
	provider.Client = server.Client()
	worker := application.DeliveryWorker{
		Queue: queue, Opener: sealer, Provider: provider, Clock: clock.FixedClock{T: now},
		Lease: time.Minute, RetryDelay: time.Minute,
	}
	if worked, err := worker.ProcessNext(ctx); !worked || err != application.ErrIdentityDelivery || queue.ack || !queue.retryAt.Equal(now.Add(time.Minute)) {
		t.Fatalf("failed gateway request was not scheduled for retry: worked=%t err=%v", worked, err)
	}
	firstLease := queue.job.LeaseID
	worker.Clock = clock.FixedClock{T: queue.retryAt}
	if worked, err := worker.ProcessNext(ctx); !worked || err != nil || !queue.ack || firstLease == queue.job.LeaseID {
		t.Fatalf("gateway acceptance with a new lease was not acknowledged: worked=%t err=%v", worked, err)
	}
	if len(requests) != 2 || <-requests != id.String() || <-requests != id.String() {
		t.Fatal("retry changed the gateway idempotency key")
	}
	if worked, err := worker.ProcessNext(ctx); worked || err != nil {
		t.Fatalf("worker processed the acknowledged job again: worked=%t err=%v", worked, err)
	}
}
