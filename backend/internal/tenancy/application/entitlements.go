package application

import (
	"context"

	"github.com/google/uuid"
)

// WorkspaceEntitlement is the read-only projection tenancy needs to render a
// workspace's plan and navigation modules. It is implemented by the
// entitlements module adapter and wired in the composition root, so tenancy
// keeps no compile-time dependency on entitlement internals.
type WorkspaceEntitlement struct {
	PlanName string
	Modules  []string
}

// WorkspaceEntitlements resolves the effective entitlement summary for an
// already-authorized actor and tenant.
type WorkspaceEntitlements interface {
	ResolveWorkspace(ctx context.Context, actorID, tenantID uuid.UUID) (WorkspaceEntitlement, error)
}
