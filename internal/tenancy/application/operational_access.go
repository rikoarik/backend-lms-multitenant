package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/tenancy/domain"
)

// OperationalEntitlement checks authoritative subscription and service access.
// Restricted-status, contractual fulfillment and export routes require their
// own policies and must not use OperationalAccessPolicy.
type OperationalEntitlement interface {
	CheckOperationalEntitlement(ctx context.Context, tenantID uuid.UUID) error
}

type OperationalAccessPolicy struct{ entitlements OperationalEntitlement }

func NewOperationalAccessPolicy(entitlements OperationalEntitlement) *OperationalAccessPolicy {
	return &OperationalAccessPolicy{entitlements: entitlements}
}

func (p *OperationalAccessPolicy) CheckTenantAccess(ctx context.Context, tenantID uuid.UUID, lifecycle domain.Lifecycle) error {
	if tenantID == uuid.Nil {
		return apperror.New(apperror.CodeDenied, "tenant access denied")
	}
	switch lifecycle {
	case domain.LifecycleTrial, domain.LifecycleActive, domain.LifecyclePastDue:
		if p.entitlements == nil {
			return apperror.New(apperror.CodeUnavailable, "tenant entitlement unavailable")
		}
		return p.entitlements.CheckOperationalEntitlement(ctx, tenantID)
	case domain.LifecycleRestricted, domain.LifecycleSuspended:
		return apperror.New(apperror.CodeSuspended, "tenant operations restricted")
	default:
		return apperror.New(apperror.CodeDenied, "tenant access denied")
	}
}
