// Package tenantctx carries verified request scope through context.
// Never trust arbitrary client tenant headers; the API composition root
// resolves tenant from verified membership/resource context and injects it here.
// DB adapters set app.tenant_id transaction-locally from this value and fail
// closed when absent.
package tenantctx

import (
	"context"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/google/uuid"
)

type ctxKey string

const (
	tenantKey      ctxKey = "lms.tenant_id"
	branchKey      ctxKey = "lms.branch_id"
	actorKey       ctxKey = "lms.actor"
	correlationKey ctxKey = "lms.correlation_id"
)

// Scope is verified request scope. TenantID is empty only for explicitly
// global operations (platform console); tenant-scoped code must require it.
type Scope struct {
	TenantID      uuid.UUID
	BranchID      string // "all" or a branch id; empty means unset
	ActorUserID   uuid.UUID
	CorrelationID string
}

// WithScope injects scope into context.
func WithScope(ctx context.Context, s Scope) context.Context {
	ctx = context.WithValue(ctx, tenantKey, s.TenantID)
	ctx = context.WithValue(ctx, branchKey, s.BranchID)
	ctx = context.WithValue(ctx, actorKey, s.ActorUserID)
	ctx = context.WithValue(ctx, correlationKey, s.CorrelationID)
	return ctx
}

// FromContext extracts scope. ok=false when no scope was injected.
func FromContext(ctx context.Context) (Scope, bool) {
	tid, _ := ctx.Value(tenantKey).(uuid.UUID)
	branch, _ := ctx.Value(branchKey).(string)
	actor, _ := ctx.Value(actorKey).(uuid.UUID)
	corr, _ := ctx.Value(correlationKey).(string)
	if tid == uuid.Nil && actor == uuid.Nil && corr == "" {
		return Scope{}, false
	}
	return Scope{TenantID: tid, BranchID: branch, ActorUserID: actor, CorrelationID: corr}, true
}

// RequireTenant returns tenant id or a denied error (fail closed).
func RequireTenant(ctx context.Context) (uuid.UUID, error) {
	s, ok := FromContext(ctx)
	if !ok || s.TenantID == uuid.Nil {
		return uuid.Nil, apperror.New(apperror.CodeDenied, "tenant scope is required")
	}
	return s.TenantID, nil
}

// Correlation returns correlation id or empty string.
func Correlation(ctx context.Context) string {
	s, ok := FromContext(ctx)
	if !ok {
		return ""
	}
	return s.CorrelationID
}
