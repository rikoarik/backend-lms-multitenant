package application

import (
	"context"
	"errors"
	"testing"

	"github.com/dexotic/dexotic-lms/internal/tenancy/domain"
	"github.com/google/uuid"
)

type entitlementStub struct {
	calls int
	err   error
}

func (s *entitlementStub) CheckOperationalEntitlement(context.Context, uuid.UUID) error {
	s.calls++
	return s.err
}

func TestOperationalAccessLifecycleAndEntitlement(t *testing.T) {
	ctx := context.Background()
	tenant := uuid.New()
	for _, status := range []domain.Lifecycle{domain.LifecycleTrial, domain.LifecycleActive, domain.LifecyclePastDue} {
		check := &entitlementStub{}
		policy := NewOperationalAccessPolicy(check)
		if err := policy.CheckTenantAccess(ctx, tenant, status); err != nil || check.calls != 1 {
			t.Fatalf("%s: %v calls=%d", status, err, check.calls)
		}
		check.err = errors.New("not entitled")
		if err := policy.CheckTenantAccess(ctx, tenant, status); !errors.Is(err, check.err) {
			t.Fatalf("%s did not propagate entitlement denial", status)
		}
		if err := NewOperationalAccessPolicy(nil).CheckTenantAccess(ctx, tenant, status); err == nil {
			t.Fatalf("%s accepted missing entitlement checker", status)
		}
	}
	for _, status := range []domain.Lifecycle{domain.LifecycleProvisioning, domain.LifecycleRestricted, domain.LifecycleSuspended, domain.LifecycleArchived, domain.LifecycleDeletionPending, domain.LifecycleDeleted, domain.LifecycleClosed, "unknown"} {
		check := &entitlementStub{}
		if err := NewOperationalAccessPolicy(check).CheckTenantAccess(ctx, tenant, status); err == nil || check.calls != 0 {
			t.Fatalf("%s accepted", status)
		}
	}
	if err := NewOperationalAccessPolicy(&entitlementStub{}).CheckTenantAccess(ctx, uuid.Nil, domain.LifecycleActive); err == nil {
		t.Fatal("empty tenant accepted")
	}
}
