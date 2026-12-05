// Package postgres implements the outbox relay storage adapter.
package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dexotic/dexotic-lms/internal/shared/outbox"
)

type RelayStore struct{ pool *pgxpool.Pool }

func NewRelayStore(pool *pgxpool.Pool) *RelayStore { return &RelayStore{pool: pool} }

func (s *RelayStore) Claim(ctx context.Context, lease time.Duration, maxAttempts int) (*outbox.Claim, error) {
	if s.pool == nil {
		return nil, errors.New("outbox database unavailable")
	}
	claim := &outbox.Claim{}
	var payload string
	var leaseToken *uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT event_id,event_type,schema_version,tenant_id,aggregate_id,aggregate_version,
		occurred_at,actor_ref,correlation_id,payload,lease_token,attempt,exhausted
		FROM public.claim_outbox_event($1,$2)`, lease.Milliseconds(), maxAttempts).Scan(
		&claim.Event.EventID, &claim.Event.EventType, &claim.Event.SchemaVersion, &claim.Event.TenantID,
		&claim.Event.AggregateID, &claim.Event.AggregateVer, &claim.Event.OccurredAt, &claim.Event.ActorRef,
		&claim.Event.CorrelationID, &payload, &leaseToken, &claim.Attempt, &claim.Exhausted)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	claim.Payload = []byte(payload)
	if leaseToken != nil {
		claim.LeaseToken = *leaseToken
	}
	return claim, nil
}

func (s *RelayStore) Acknowledge(ctx context.Context, eventID, leaseToken uuid.UUID) (bool, error) {
	if s.pool == nil {
		return false, errors.New("outbox database unavailable")
	}
	var acknowledged bool
	err := s.pool.QueryRow(ctx, "SELECT public.ack_outbox_event($1,$2)", eventID, leaseToken).Scan(&acknowledged)
	return acknowledged, err
}

func (s *RelayStore) Fail(ctx context.Context, eventID, leaseToken uuid.UUID, maxAttempts int, delay time.Duration, code string) (bool, error) {
	if s.pool == nil {
		return false, errors.New("outbox database unavailable")
	}
	var recorded bool
	err := s.pool.QueryRow(ctx, "SELECT public.fail_outbox_event($1,$2,$3,$4,$5)", eventID, leaseToken, maxAttempts, delay.Milliseconds(), code).Scan(&recorded)
	return recorded, err
}
