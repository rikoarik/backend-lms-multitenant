package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

type queueFake struct {
	job    *DeliveryJob
	action string
}

func (q *queueFake) Claim(context.Context, time.Time, time.Time) (*DeliveryJob, error) {
	return q.job, nil
}
func (q *queueFake) Ack(_ context.Context, id, lease uuid.UUID, _ time.Time) error {
	if id != q.job.ID || lease != q.job.LeaseID {
		return errors.New("bad lease")
	}
	q.action = "ack"
	return nil
}
func (q *queueFake) Retry(_ context.Context, id, lease uuid.UUID, _ time.Time) error {
	if id != q.job.ID || lease != q.job.LeaseID {
		return errors.New("bad lease")
	}
	q.action = "retry"
	return nil
}
func (q *queueFake) Discard(_ context.Context, id, lease uuid.UUID, _ time.Time) error {
	if id != q.job.ID || lease != q.job.LeaseID {
		return errors.New("bad lease")
	}
	q.action = "discard"
	return nil
}

type openerFake struct{ err error }

func (o openerFake) Open(uuid.UUID, []byte) (IdentityMessage, error) {
	return IdentityMessage{Token: "secret"}, o.err
}

type onceFake struct {
	calls int
	err   error
	id    uuid.UUID
}

func (p *onceFake) SendOnce(_ context.Context, id uuid.UUID, _ IdentityMessage) error {
	p.calls++
	p.id = id
	return p.err
}

func TestDeliveryWorker(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name    string
		expired bool
		corrupt bool
		sendErr error
		want    string
		calls   int
		wantErr bool
	}{
		{name: "accepted", want: "ack", calls: 1},
		{name: "provider failure", sendErr: errors.New("sensitive provider error"), want: "retry", calls: 1, wantErr: true},
		{name: "expired", expired: true, want: "discard"},
		{name: "corrupt", corrupt: true, want: "retry", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			job := &DeliveryJob{ID: uuid.New(), LeaseID: uuid.New(), ExpiresAt: now.Add(time.Hour)}
			if tc.expired {
				job.ExpiresAt = now
			}
			q := &queueFake{job: job}
			p := &onceFake{err: tc.sendErr}
			o := openerFake{}
			if tc.corrupt {
				o.err = errors.New("bad payload")
			}
			w := DeliveryWorker{Queue: q, Opener: o, Provider: p, Clock: fixedClock{at: now}, Lease: time.Minute, RetryDelay: time.Minute}
			worked, err := w.ProcessNext(context.Background())
			if !worked || (err != nil) != tc.wantErr || q.action != tc.want || p.calls != tc.calls {
				t.Fatalf("worked=%v err=%v action=%s calls=%d", worked, err, q.action, p.calls)
			}
			if p.calls > 0 && p.id != job.ID {
				t.Fatal("provider did not receive idempotency key")
			}
			if tc.wantErr && !errors.Is(err, ErrIdentityDelivery) {
				t.Fatalf("provider error was not redacted: %v", err)
			}
		})
	}
}
