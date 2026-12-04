package domain

import (
	"time"

	"github.com/google/uuid"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
)

// MembershipStatus
type MembershipStatus string

const (
	MembershipActive   MembershipStatus = "active"
	MembershipRevoked  MembershipStatus = "revoked"
	MembershipInvited  MembershipStatus = "invited"
)

// Membership binds a global user to a tenant. BR-T03: unique tenant+user, explicit grant.
type Membership struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	UserID    uuid.UUID
	Status    MembershipStatus
	CreatedAt time.Time
}

var validMembershipStatus = map[MembershipStatus]bool{
	MembershipActive: true, MembershipRevoked: true, MembershipInvited: true,
}

func ValidateMembership(m *Membership) error {
	if m.TenantID == uuid.Nil {
		return apperror.New(apperror.CodeValidation, "tenant_id required")
	}
	if m.UserID == uuid.Nil {
		return apperror.New(apperror.CodeValidation, "user_id required")
	}
	if !validMembershipStatus[m.Status] {
		return apperror.New(apperror.CodeValidation, "invalid membership status")
	}
	return nil
}

// MembershipRepository port.
type MembershipRepository interface {
	FindByID(id uuid.UUID) (*Membership, error)
	FindByTenantAndUser(tenantID, userID uuid.UUID) (*Membership, error)
	ListByUser(userID uuid.UUID) ([]Membership, error)
	ListByTenant(tenantID uuid.UUID) ([]Membership, error)
	Create(m *Membership) error
	UpdateStatus(id uuid.UUID, status MembershipStatus) error
}
