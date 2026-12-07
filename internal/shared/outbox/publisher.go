// Package outbox extended publisher port implementations.
package outbox

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Publisher is the shared outbox publisher port — thin wrapper around Append.
// This in-memory implementation is for skeleton wiring; postgres implementation
// uses Append inside the same Tx as mutation.
type NoopPublisher struct{}

func (NoopPublisher) PublishTenantProvisioned(_ context.Context, tenantID uuid.UUID, slug string, actorRef, correlationID string) error {
	_ = tenantID
	_ = slug
	_ = actorRef
	_ = correlationID
	_ = time.Now
	return nil
}
func (NoopPublisher) PublishMemberInvited(_ context.Context, tenantID uuid.UUID, invitationID uuid.UUID, email string, actorRef, correlationID string) error {
	return nil
}
func (NoopPublisher) PublishMemberJoined(_ context.Context, tenantID, userID uuid.UUID, actorRef, correlationID string) error {
	return nil
}
