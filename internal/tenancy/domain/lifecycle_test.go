package domain

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestNormalLifecycleTransitions(t *testing.T) {
	states := []Lifecycle{LifecycleProvisioning, LifecycleTrial, LifecycleActive, LifecyclePastDue, LifecycleRestricted, LifecycleSuspended, LifecycleArchived, LifecycleDeletionPending, LifecycleDeleted}
	tenant := &Tenant{ID: uuid.New(), Lifecycle: states[0]}
	actor := uuid.New()
	at := time.Date(2026, 12, 5, 12, 0, 0, 0, time.FixedZone("local", 7*60*60))
	for i := 1; i < len(states); i++ {
		previous := tenant.Lifecycle
		transition, err := tenant.TransitionLifecycle(states[i], actor, "reason", at)
		if err != nil || transition.From != previous || transition.To != states[i] || transition.ActorID != actor || transition.TenantID != tenant.ID || !transition.At.Equal(at) || tenant.Lifecycle != states[i] || tenant.UpdatedAt.Location() != time.UTC {
			t.Fatalf("transition %s -> %s: %#v, %v", previous, states[i], transition, err)
		}
	}
}

func TestLifecycleRejectsInvalidTransitionsWithoutMutation(t *testing.T) {
	for _, tc := range []struct{ from, to Lifecycle }{
		{LifecycleTrial, LifecycleTrial},
		{LifecycleActive, LifecycleTrial},
		{LifecycleSuspended, LifecycleActive},
		{LifecycleDeleted, LifecycleActive},
		{LifecycleDeletionPending, LifecycleTrial},
		{LifecycleActive, LifecycleDeleted},
		{"unknown", LifecycleTrial},
	} {
		tenant := &Tenant{ID: uuid.New(), Lifecycle: tc.from}
		if _, err := tenant.TransitionLifecycle(tc.to, uuid.New(), "reason", time.Now()); err == nil || tenant.Lifecycle != tc.from || !tenant.UpdatedAt.IsZero() {
			t.Errorf("transition %s -> %s did not fail safely: %v", tc.from, tc.to, err)
		}
	}
}

func TestSecuritySuspensionRequiresActorAndReason(t *testing.T) {
	for _, state := range []Lifecycle{LifecycleTrial, LifecycleActive, LifecyclePastDue, LifecycleRestricted} {
		tenant := &Tenant{ID: uuid.New(), Lifecycle: state}
		if _, err := tenant.TransitionLifecycle(LifecycleSuspended, uuid.New(), "  ", time.Now()); err == nil || tenant.Lifecycle != state {
			t.Fatalf("suspension without reason accepted from %s", state)
		}
		if _, err := tenant.TransitionLifecycle(LifecycleSuspended, uuid.Nil, "security", time.Now()); err == nil || tenant.Lifecycle != state {
			t.Fatalf("suspension without actor accepted from %s", state)
		}
		transition, err := tenant.TransitionLifecycle(LifecycleSuspended, uuid.New(), " security ", time.Now())
		if err != nil || transition.Reason != "security" {
			t.Fatalf("suspension from %s: %#v, %v", state, transition, err)
		}
	}
}
