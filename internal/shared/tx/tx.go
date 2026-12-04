// Package tx defines transaction boundary ports (no concrete import).
package tx

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// TxStarter starts a transactional unit of work. Implementations are in infrastructure.
// Application controls transaction boundaries; preserve atomicity of enrollment/assessment/payment invariants.
type TxStarter interface {
	// Begin returns a pgx.Tx; caller commits/rollbacks.
	Begin(ctx context.Context) (pgx.Tx, error)
}

// OutboxAppender is a port for appending outbox events within the same Tx as source mutation.
type OutboxAppender interface {
	// AppendOutbox appends an event inside an existing Tx.
	AppendOutbox(ctx context.Context, tx pgx.Tx, eventType string, tenantID *string, aggregateID string, version int64, actorRef, correlationID string, payload map[string]any) error
}
