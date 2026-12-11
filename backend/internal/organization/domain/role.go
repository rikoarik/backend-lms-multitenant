package domain

import (
	"regexp"
	"time"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/google/uuid"
)

var roleKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_:.-]{1,63}$`)

type Role struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	Key       string
	Name      string
	System    bool
	CreatedAt time.Time
}

func ValidateRole(r *Role) error {
	if r.TenantID == uuid.Nil {
		return apperror.New(apperror.CodeValidation, "tenant_id required")
	}
	if !roleKeyRe.MatchString(r.Key) {
		return apperror.New(apperror.CodeValidation, "role key must be lowercase alphanumeric + _:.--, starting with letter")
	}
	if len(r.Name) < 2 || len(r.Name) > 200 {
		return apperror.New(apperror.CodeValidation, "role name must be 2-200 characters")
	}
	return nil
}

type RoleRepository interface {
	FindByID(id uuid.UUID) (*Role, error)
	FindByTenantAndKey(tenantID uuid.UUID, key string) (*Role, error)
	ListByTenant(tenantID uuid.UUID) ([]Role, error)
	Create(r *Role) error
	Update(r *Role) error
}

type RoleGrant struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	MembershipID uuid.UUID
	RoleID       uuid.UUID
	BranchID     *uuid.UUID
	GrantedBy    *uuid.UUID
	CreatedAt    time.Time
}

func ValidateRoleGrant(rg *RoleGrant) error {
	if rg.TenantID == uuid.Nil {
		return apperror.New(apperror.CodeValidation, "tenant_id required")
	}
	if rg.MembershipID == uuid.Nil {
		return apperror.New(apperror.CodeValidation, "membership_id required")
	}
	if rg.RoleID == uuid.Nil {
		return apperror.New(apperror.CodeValidation, "role_id required")
	}
	return nil
}

type RoleGrantRepository interface {
	FindByID(id uuid.UUID) (*RoleGrant, error)
	ListByMembership(membershipID uuid.UUID) ([]RoleGrant, error)
	ListByTenant(tenantID uuid.UUID) ([]RoleGrant, error)
	Create(rg *RoleGrant) error
	Delete(id uuid.UUID) error
}

type GuardianLink struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	GuardianUserID uuid.UUID
	LearnerUserID  uuid.UUID
	Relationship   string
	Verified       bool
	CreatedAt      time.Time
}

func ValidateGuardianLink(gl *GuardianLink) error {
	if gl.TenantID == uuid.Nil {
		return apperror.New(apperror.CodeValidation, "tenant_id required")
	}
	if gl.GuardianUserID == uuid.Nil || gl.LearnerUserID == uuid.Nil {
		return apperror.New(apperror.CodeValidation, "guardian and learner user required")
	}
	if gl.GuardianUserID == gl.LearnerUserID {
		return apperror.New(apperror.CodeValidation, "guardian and learner must differ")
	}
	return nil
}

type GuardianLinkRepository interface {
	FindByTenantAndGuardian(tenantID, guardianID uuid.UUID) ([]GuardianLink, error)
	FindByTenantAndLearner(tenantID, learnerID uuid.UUID) ([]GuardianLink, error)
	Create(gl *GuardianLink) error
	Delete(id uuid.UUID) error
}
