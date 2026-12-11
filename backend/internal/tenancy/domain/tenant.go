package domain

import (
	"time"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/google/uuid"
)

// Lifecycle models BR-T01 tenant lifecycle.
type Lifecycle string

const (
	LifecycleTrial     Lifecycle = "trial"
	LifecycleActive    Lifecycle = "active"
	LifecycleSuspended Lifecycle = "suspended"
	LifecycleClosed    Lifecycle = "closed"
)

// Preset enumerates valid LMS presets for tenant provisioning. Values match the
// reviewed FE contract (lib/api/types.ts PresetKey) so the live adapter can pass
// them through unchanged.
type Preset string

const (
	PresetSchool         Preset = "school"
	PresetHigherEd       Preset = "higher_ed"
	PresetCorporate      Preset = "corporate"
	PresetTrainingCenter Preset = "training_center"
	PresetCreator        Preset = "creator"
	PresetCommunity      Preset = "community"
)

var validPresets = map[Preset]bool{
	PresetSchool: true, PresetHigherEd: true, PresetCorporate: true,
	PresetTrainingCenter: true, PresetCreator: true, PresetCommunity: true,
}
var validLifecycles = map[Lifecycle]bool{
	LifecycleTrial: true, LifecycleActive: true, LifecycleSuspended: true, LifecycleClosed: true,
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

// ValidatePreset rejects a preset the product does not implement.
func ValidatePreset(preset Preset) error {
	if !validPresets[preset] {
		return apperror.New(apperror.CodeValidation, "invalid preset")
	}
	return nil
}

// ValidateTenant performs domain invariants.
func ValidateTenant(t *Tenant) error {
	if err := ValidateSlug(t.Slug); err != nil {
		return err
	}
	if len(t.Name) < 2 || len(t.Name) > 200 {
		return apperror.New(apperror.CodeValidation, "tenant name must be 2-200 characters")
	}
	if !validPresets[t.Preset] {
		return apperror.New(apperror.CodeValidation, "invalid preset")
	}
	if !validLifecycles[t.Lifecycle] {
		return apperror.New(apperror.CodeValidation, "invalid lifecycle")
	}
	return nil
}

// CanActivate enforces BR-T03 lifecycle transition rules.
func (t *Tenant) CanActivate() bool {
	return t.Lifecycle == LifecycleTrial || t.Lifecycle == LifecycleSuspended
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
