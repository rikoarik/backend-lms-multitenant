package domain

import (
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
)

// LifecycleTransition is the information a use case must persist with the
// tenant update for an auditable transition.
type LifecycleTransition struct {
	TenantID uuid.UUID
	From     Lifecycle
	To       Lifecycle
	ActorID  uuid.UUID
	Reason   string
	At       time.Time
}

// TransitionLifecycle validates the normal lifecycle and security suspension.
// Callers must authorize the actor and persist the transition atomically with
// the changed tenant. Reactivation requires a separate approved policy.
func (t *Tenant) TransitionLifecycle(to Lifecycle, actor uuid.UUID, reason string, at time.Time) (LifecycleTransition, error) {
	var result LifecycleTransition
	if t == nil || t.ID == uuid.Nil || actor == uuid.Nil || at.IsZero() {
		return result, apperror.New(apperror.CodeValidation, "tenant, actor and transition time required")
	}
	allowed := false
	switch t.Lifecycle {
	case LifecycleProvisioning:
		allowed = to == LifecycleTrial
	case LifecycleTrial:
		allowed = to == LifecycleActive || to == LifecycleSuspended
	case LifecycleActive:
		allowed = to == LifecyclePastDue || to == LifecycleSuspended
	case LifecyclePastDue:
		allowed = to == LifecycleRestricted || to == LifecycleSuspended
	case LifecycleRestricted:
		allowed = to == LifecycleSuspended
	case LifecycleSuspended:
		allowed = to == LifecycleArchived
	case LifecycleArchived:
		allowed = to == LifecycleDeletionPending
	case LifecycleDeletionPending:
		allowed = to == LifecycleDeleted
	}
	if !allowed {
		return result, apperror.New(apperror.CodeConflict, "invalid tenant lifecycle transition")
	}
	reason = strings.TrimSpace(reason)
	if to == LifecycleSuspended && reason == "" {
		return result, apperror.New(apperror.CodeValidation, "suspension reason required")
	}
	result = LifecycleTransition{TenantID: t.ID, From: t.Lifecycle, To: to, ActorID: actor, Reason: reason, At: at.UTC()}
	t.Lifecycle = to
	t.UpdatedAt = result.At
	return result, nil
}
