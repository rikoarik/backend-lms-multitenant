package domain

import (
	"time"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/google/uuid"
)

type Department struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	BranchID  uuid.UUID
	Name      string
	CreatedAt time.Time
}

func ValidateDepartment(d *Department) error {
	if d.TenantID == uuid.Nil {
		return apperror.New(apperror.CodeValidation, "tenant_id required")
	}
	if d.BranchID == uuid.Nil {
		return apperror.New(apperror.CodeValidation, "branch_id required")
	}
	if len(d.Name) < 2 || len(d.Name) > 200 {
		return apperror.New(apperror.CodeValidation, "department name must be 2-200 characters")
	}
	return nil
}

type DepartmentRepository interface {
	FindByID(id uuid.UUID) (*Department, error)
	ListByBranch(tenantID, branchID uuid.UUID) ([]Department, error)
	Create(d *Department) error
	Update(d *Department) error
}
