package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/tenantctx"
	"github.com/dexotic/dexotic-lms/internal/tenancy/domain"
)

type ActiveMembershipReader interface {
	ResolveActiveMembership(ctx context.Context, actorID uuid.UUID, slug string) (uuid.UUID, domain.Lifecycle, error)
}

// TenantAccessPolicy applies the authoritative tenant lifecycle and service rules.
type TenantAccessPolicy interface {
	CheckTenantAccess(ctx context.Context, tenantID uuid.UUID, lifecycle domain.Lifecycle) error
}

type ScopeResolver struct {
	memberships ActiveMembershipReader
	policy      TenantAccessPolicy
}

func NewScopeResolver(memberships ActiveMembershipReader, policy TenantAccessPolicy) *ScopeResolver {
	return &ScopeResolver{memberships: memberships, policy: policy}
}

// Resolve returns a scoped context after active membership and policy checks.
func (r *ScopeResolver) Resolve(ctx context.Context, slug string) (context.Context, error) {
	scope, ok := tenantctx.FromContext(ctx)
	if !ok || scope.ActorUserID == uuid.Nil {
		return nil, apperror.New(apperror.CodeDenied, "authenticated user required")
	}
	if r.memberships == nil || r.policy == nil {
		return nil, apperror.New(apperror.CodeUnavailable, "tenant access unavailable")
	}
	slug = domain.NormalizeSlug(slug)
	if err := domain.ValidateSlug(slug); err != nil {
		return nil, apperror.New(apperror.CodeDenied, "tenant access denied")
	}
	tenantID, lifecycle, err := r.memberships.ResolveActiveMembership(ctx, scope.ActorUserID, slug)
	if err != nil {
		return nil, err
	}
	if tenantID == uuid.Nil {
		return nil, apperror.New(apperror.CodeDenied, "tenant access denied")
	}
	if err := r.policy.CheckTenantAccess(ctx, tenantID, lifecycle); err != nil {
		return nil, err
	}
	return tenantctx.WithScope(ctx, tenantctx.Scope{TenantID: tenantID, ActorUserID: scope.ActorUserID, CorrelationID: scope.CorrelationID}), nil
}
