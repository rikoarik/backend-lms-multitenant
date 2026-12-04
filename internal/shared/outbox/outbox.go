// Package outbox defines the versioned event envelope and persistence helper.
// Outbox is persisted with source state; a relay publishes at-least-once.
// Consumers are idempotent via consumer_inbox (consumer,event_id).
// Never put raw prompts, child data, tokens, or payment details in payloads.
package outbox

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Event is the canonical envelope (implementation-plan §5).
type Event struct {
	EventID        uuid.UUID      `json:"eventId"`
	EventType      string         `json:"eventType"`
	SchemaVersion  int            `json:"schemaVersion"`
	TenantID       *uuid.UUID     `json:"tenantId,omitempty"`
	AggregateID    string         `json:"aggregateId"`
	AggregateVer   int64          `json:"aggregateVersion"`
	OccurredAt     time.Time      `json:"occurredAt"`
	ActorRef       string         `json:"actorRef"`
	CorrelationID  string         `json:"correlationId"`
	Payload        map[string]any `json:"payload"`
}

// New builds an event with server time.
func New(eventType string, schemaVersion int, tenantID *uuid.UUID, aggregateID string, aggregateVer int64, actorRef, correlationID string, payload map[string]any) Event {
	if payload == nil {
		payload = map[string]any{}
	}
	return Event{
		EventID:       uuid.New(),
		EventType:     eventType,
		SchemaVersion: schemaVersion,
		TenantID:      tenantID,
		AggregateID:   aggregateID,
		AggregateVer:  aggregateVer,
		OccurredAt:    time.Now().UTC(),
		ActorRef:      actorRef,
		CorrelationID: correlationID,
		Payload:       payload,
	}
}

// Append persists the event in the same transaction as source state.
func Append(ctx context.Context, tx pgx.Tx, e Event) error {
	raw, err := json.Marshal(e.Payload)
	if err != nil {
		return err
	}
	var tenant any
	if e.TenantID != nil {
		tenant = *e.TenantID
	}
	_, err = tx.Exec(ctx, `INSERT INTO outbox(event_id, event_type, schema_version, tenant_id, aggregate_id, aggregate_version, occurred_at, actor_ref, correlation_id, payload)
  VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		e.EventID, e.EventType, e.SchemaVersion, tenant, e.AggregateID, e.AggregateVer, e.OccurredAt, e.ActorRef, e.CorrelationID, string(raw))
	return err
}
