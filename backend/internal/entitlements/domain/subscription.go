package domain

import (
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

// SubscriptionStatus is the provisional SaaS lifecycle without a payment
// provider. Provider-driven past_due/dunning state is out of WP02 core scope.
type SubscriptionStatus string

const (
	SubscriptionTrialing SubscriptionStatus = "trialing"
	SubscriptionActive   SubscriptionStatus = "active"
	SubscriptionPastDue  SubscriptionStatus = "past_due"
	SubscriptionCanceled SubscriptionStatus = "canceled"
)

var validSubscriptionStatuses = map[SubscriptionStatus]bool{
	SubscriptionTrialing: true,
	SubscriptionActive:   true,
	SubscriptionPastDue:  true,
	SubscriptionCanceled: true,
}

// Subscription binds a tenant to one published plan snapshot.
type Subscription struct {
	ID                 uuid.UUID
	TenantID           uuid.UUID
	PlanVersionID      uuid.UUID
	Status             SubscriptionStatus
	TrialStartedAt     *time.Time
	TrialEndsAt        *time.Time
	CurrentPeriodStart *time.Time
	CurrentPeriodEnd   *time.Time
	CancelAtPeriodEnd  bool
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// Validate checks the subscription invariants.
func (s Subscription) Validate() error {
	if s.TenantID == uuid.Nil || s.PlanVersionID == uuid.Nil {
		return apperror.New(apperror.CodeValidation, "tenant and plan version are required")
	}
	if !validSubscriptionStatuses[s.Status] {
		return apperror.New(apperror.CodeValidation, "invalid subscription status")
	}
	if s.TrialEndsAt != nil && s.TrialStartedAt == nil {
		return apperror.New(apperror.CodeValidation, "trial end requires a trial start")
	}
	if s.TrialEndsAt != nil && s.TrialStartedAt != nil && s.TrialEndsAt.Before(*s.TrialStartedAt) {
		return apperror.New(apperror.CodeValidation, "trial end cannot precede trial start")
	}
	return nil
}

// TenantModuleState is the persisted activation row state.
type TenantModuleState string

const (
	TenantModuleEnabled  TenantModuleState = "enabled"
	TenantModuleDisabled TenantModuleState = "disabled"
)

// TenantModule is an explicit add-on activation. A disabled row is retained;
// deactivation never deletes tenant data references.
type TenantModule struct {
	ID            uuid.UUID
	TenantID      uuid.UUID
	ModuleKey     string
	State         TenantModuleState
	Source        string
	ActivatedBy   uuid.UUID
	ActivatedAt   *time.Time
	DeactivatedAt *time.Time
	Reason        string
	UpdatedAt     time.Time
}

// CanManageEntitlements reports whether a tenant role may change modules,
// branding, custom domains or the subscription. The role comes from a verified
// membership row, never from a request claim.
func CanManageEntitlements(role string) bool {
	return role == "owner" || role == "admin"
}

// TenantChange is an append-only audit record for a tenant configuration
// change. It carries no sensitive content.
type TenantChange struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	Area        string
	Action      string
	Target      string
	ActorUserID uuid.UUID
	Reason      string
	Detail      map[string]any
	CreatedAt   time.Time
}
