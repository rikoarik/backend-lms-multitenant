package domain

import (
	"time"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/google/uuid"
)

// Lifecycle models the tenant states in BR-T02.
type Lifecycle string

const (
	LifecycleProvisioning    Lifecycle = "provisioning"
	LifecycleTrial           Lifecycle = "trial"
	LifecycleActive          Lifecycle = "active"
	LifecyclePastDue         Lifecycle = "past_due"
	LifecycleRestricted      Lifecycle = "restricted"
	LifecycleSuspended       Lifecycle = "suspended"
	LifecycleArchived        Lifecycle = "archived"
	LifecycleDeletionPending Lifecycle = "deletion_pending"
	LifecycleDeleted         Lifecycle = "deleted"
	LifecycleClosed          Lifecycle = "closed"
)

// Preset enumerates valid LMS presets for tenant provisioning.
type Preset string

const (
	PresetSchool         Preset = "school"
	PresetHigherEd       Preset = "higher_ed"
	PresetLegacyHigherEd Preset = "highered"
	PresetTrainingCenter Preset = "training_center"
	PresetCreator        Preset = "creator"
	PresetCorporate      Preset = "corporate"
	PresetCommunity      Preset = "community"
)

var validPresets = map[Preset]bool{
	PresetSchool: true, PresetHigherEd: true, PresetLegacyHigherEd: true,
	PresetTrainingCenter: true, PresetCreator: true, PresetCorporate: true, PresetCommunity: true,
}
var validLifecycles = map[Lifecycle]bool{
	LifecycleProvisioning: true, LifecycleTrial: true, LifecycleActive: true,
	LifecyclePastDue: true, LifecycleRestricted: true, LifecycleSuspended: true,
	LifecycleArchived: true, LifecycleDeletionPending: true, LifecycleDeleted: true, LifecycleClosed: true,
}

func ValidatePreset(preset Preset) error {
	if !validPresets[preset] {
		return apperror.New(apperror.CodeValidation, "invalid preset")
	}
	return nil
}

// Tenant is the top-level isolation boundary.
type Tenant struct {
	ID        uuid.UUID
	Slug      string
	Name      string
	Preset    Preset
	Lifecycle Lifecycle
	PlanName  string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ValidateTenant performs domain invariants.
func ValidateTenant(t *Tenant) error {
	if err := ValidateSlug(t.Slug); err != nil {
		return err
	}
	if len(t.Name) < 2 || len(t.Name) > 200 {
		return apperror.New(apperror.CodeValidation, "tenant name must be 2-200 characters")
	}
	if err := ValidatePreset(t.Preset); err != nil {
		return err
	}
	if !validLifecycles[t.Lifecycle] {
		return apperror.New(apperror.CodeValidation, "invalid lifecycle")
	}
	return nil
}

// CanActivate reports whether the normal lifecycle permits activation.
// Reactivation from suspension requires a separate authorized policy.
func (t *Tenant) CanActivate() bool {
	return t.Lifecycle == LifecycleTrial
}

// IsMutable returns whether the tenant can have members/resources mutated.
func (t *Tenant) IsMutable() bool {
	return t.Lifecycle == LifecycleTrial || t.Lifecycle == LifecycleActive
}

// TenantRepository port.
type TenantRepository interface {
	FindByID(id uuid.UUID) (*Tenant, error)
	FindBySlug(slug string) (*Tenant, error)
	Create(t *Tenant) error
	Update(t *Tenant) error
}
