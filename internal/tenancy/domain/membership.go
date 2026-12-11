package domain

import (
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
)

// MembershipStatus
type MembershipStatus string

const (
	MembershipActive  MembershipStatus = "active"
	MembershipRevoked MembershipStatus = "revoked"
	MembershipInvited MembershipStatus = "invited"
)

// Tenant-level roles. Platform roles are deliberately not assignable through
// tenant invitations.
const (
	RoleOwner       = "owner"
	RoleAdmin       = "admin"
	RoleBranchAdmin = "branch_admin"
	RoleInstructor  = "instructor"
	RoleEvaluator   = "evaluator"
	RoleLearner     = "learner"
	RoleGuardian    = "guardian"
	RoleFinance     = "finance"
	RoleSupervisor  = "supervisor"
	RoleModerator   = "moderator"
)

var tenantRoles = map[string]bool{
	RoleOwner: true, RoleAdmin: true, RoleBranchAdmin: true, RoleInstructor: true,
	RoleEvaluator: true, RoleLearner: true, RoleGuardian: true, RoleFinance: true,
	RoleSupervisor: true, RoleModerator: true,
}

// InvitableRoles may be granted through an invitation. Ownership transfer is a
// separate, audited flow.
var invitableRoles = map[string]bool{
	RoleAdmin: true, RoleBranchAdmin: true, RoleInstructor: true, RoleEvaluator: true,
	RoleLearner: true, RoleGuardian: true, RoleFinance: true, RoleSupervisor: true,
	RoleModerator: true,
}

// ValidateTenantRole rejects unknown tenant roles.
func ValidateTenantRole(role string) error {
	if !tenantRoles[role] {
		return apperror.New(apperror.CodeValidation, "invalid role")
	}
	return nil
}

// ValidateInvitableRole rejects unknown and non-invitable roles.
func ValidateInvitableRole(role string) error {
	if !invitableRoles[role] {
		return apperror.New(apperror.CodeValidation, "role cannot be granted by invitation")
	}
	return nil
}

// Membership binds a global user to a tenant. BR-T03: unique tenant+user, explicit grant.
type Membership struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	UserID    uuid.UUID
	Role      string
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
	return ValidateTenantRole(m.Role)
}

// CanManage reports whether the membership may administer the tenant.
func (m *Membership) CanManage() bool {
	return m.Status == MembershipActive && (m.Role == RoleOwner || m.Role == RoleAdmin)
}

// ModesForRole is the provisional workspace-mode policy for a tenant role.
// It is the single server-side source for the mode switcher; the frontend never
// derives modes itself. Reversible at G1 when the permission model lands.
func ModesForRole(role string) []string {
	switch role {
	case RoleOwner, RoleAdmin:
		return []string{"manage", "teach", "learn"}
	case RoleBranchAdmin:
		return []string{"manage", "teach"}
	case RoleInstructor, RoleEvaluator, RoleModerator, RoleSupervisor:
		return []string{"teach", "learn"}
	case RoleFinance:
		return []string{"manage"}
	default: // learner, guardian
		return []string{"learn"}
	}
}

// Member is a membership joined with the user profile for member listings.
type Member struct {
	MembershipID uuid.UUID
	UserID       uuid.UUID
	Email        string
	DisplayName  string
	Role         string
	Status       MembershipStatus
	CreatedAt    time.Time
}

// BranchScope is a verified branch access grant for a membership.
type BranchScope struct {
	TenantID     uuid.UUID
	BranchID     uuid.UUID
	BranchCode   string
	BranchName   string
	BranchStatus string
}

type BranchGrant struct {
	BranchScope
	MembershipID uuid.UUID
	UserID       uuid.UUID
	Email        string
	DisplayName  string
	Role         string
	Status       MembershipStatus
}

// MembershipRepository port.
type MembershipRepository interface {
	FindByID(id uuid.UUID) (*Membership, error)
	FindByTenantAndUser(tenantID, userID uuid.UUID) (*Membership, error)
	ListByUser(userID uuid.UUID) ([]Membership, error)
	ListByTenant(tenantID uuid.UUID) ([]Member, error)
	Create(m *Membership) error
	UpdateStatus(id uuid.UUID, status MembershipStatus) error
}
