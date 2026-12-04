package domain

import (
	"time"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/google/uuid"
)

type Group struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	BranchID     uuid.UUID
	DepartmentID *uuid.UUID
	Name         string
	CreatedAt    time.Time
}

func ValidateGroup(g *Group) error {
	if g.TenantID == uuid.Nil {
		return apperror.New(apperror.CodeValidation, "tenant_id required")
	}
	if g.BranchID == uuid.Nil {
		return apperror.New(apperror.CodeValidation, "branch_id required")
	}
	if len(g.Name) < 2 || len(g.Name) > 200 {
		return apperror.New(apperror.CodeValidation, "group name must be 2-200 characters")
	}
	return nil
}

type GroupRepository interface {
	FindByID(id uuid.UUID) (*Group, error)
	ListByBranch(tenantID, branchID uuid.UUID) ([]Group, error)
	Create(g *Group) error
	Update(g *Group) error
}

type GroupMembership struct {
	TenantID  uuid.UUID
	GroupID   uuid.UUID
	UserID    uuid.UUID
	CreatedAt time.Time
}

type GroupMembershipRepository interface {
	Add(m GroupMembership) error
	Remove(groupID, userID uuid.UUID) error
	ListMembers(groupID uuid.UUID) ([]uuid.UUID, error)
	ListGroupsByUser(tenantID, userID uuid.UUID) ([]Group, error)
}
