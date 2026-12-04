package domain

import "testing"

func TestTenantAcceptsContractPresetsAndExistingValues(t *testing.T) {
	for _, preset := range []Preset{PresetSchool, PresetHigherEd, PresetLegacyHigherEd, PresetCorporate, PresetTrainingCenter, PresetCreator, PresetCommunity} {
		tenant := Tenant{Slug: "example", Name: "Example", Preset: preset, Lifecycle: LifecycleTrial}
		if err := ValidateTenant(&tenant); err != nil {
			t.Errorf("preset %q: %v", preset, err)
		}
	}
}

func TestTenantAcceptsLifecycleStates(t *testing.T) {
	for _, state := range []Lifecycle{LifecycleProvisioning, LifecycleTrial, LifecycleActive, LifecyclePastDue, LifecycleRestricted, LifecycleSuspended, LifecycleArchived, LifecycleDeletionPending, LifecycleDeleted, LifecycleClosed} {
		tenant := Tenant{Slug: "example", Name: "Example", Preset: PresetSchool, Lifecycle: state}
		if err := ValidateTenant(&tenant); err != nil {
			t.Errorf("state %q: %v", state, err)
		}
		if (state == LifecycleDeleted || state == LifecycleDeletionPending || state == LifecycleArchived) && (tenant.CanActivate() || tenant.IsMutable()) {
			t.Errorf("state %q must not be active or mutable", state)
		}
	}
}
