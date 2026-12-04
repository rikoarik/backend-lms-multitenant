package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/tenantctx"
	"github.com/dexotic/dexotic-lms/internal/tenancy/domain"
)

// LifecycleTransaction performs authorization and persistence within the same
// transaction that holds the tenant row lock.
type LifecycleTransaction interface {
	Authorize(ctx context.Context, actor uuid.UUID, target domain.Lifecycle) error
	Save(ctx context.Context, change domain.LifecycleTransition, correlationID string) error
}

type LifecycleStore interface {
	WithLockedTenant(ctx context.Context, tenantID uuid.UUID, fn func(LifecycleTransaction, *domain.Tenant) error) error
}

type LifecycleService struct {
	store LifecycleStore
	clock Clock
}

func NewLifecycleService(store LifecycleStore, clock Clock) *LifecycleService {
	return &LifecycleService{store: store, clock: clock}
}

// Transition requires an authenticated actor. The store's authorization must
// recheck the actor's authority inside the transaction, including any MFA or
// reauthentication required by the eventual platform policy.
func (s *LifecycleService) Transition(ctx context.Context, tenantID uuid.UUID, target domain.Lifecycle, reason string) error {
	scope, ok := tenantctx.FromContext(ctx)
	if !ok || scope.ActorUserID == uuid.Nil || tenantID == uuid.Nil {
		return apperror.New(apperror.CodeDenied, "authenticated actor and tenant required")
	}
	if s.store == nil || s.clock == nil {
		return apperror.New(apperror.CodeUnavailable, "tenant lifecycle unavailable")
	}
	return s.store.WithLockedTenant(ctx, tenantID, func(tx LifecycleTransaction, tenant *domain.Tenant) error {
		if tx == nil || tenant == nil || tenant.ID != tenantID {
			return apperror.New(apperror.CodeUnavailable, "tenant lifecycle unavailable")
		}
		if err := tx.Authorize(ctx, scope.ActorUserID, target); err != nil {
			return err
		}
		change, err := tenant.TransitionLifecycle(target, scope.ActorUserID, reason, s.clock.Now())
		if err != nil {
			return err
		}
		return tx.Save(ctx, change, scope.CorrelationID)
	})
}
