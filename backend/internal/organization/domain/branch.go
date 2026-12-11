package domain

import (
	"regexp"
	"time"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/google/uuid"
)

var branchCodeRe = regexp.MustCompile(`^[A-Z0-9]{2,6}$`)

// Branch is tenant-scoped.
type Branch struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	Code      string
	Name      string
	Status    string // active|archived
	Timezone  string
	Address   string
	CreatedAt time.Time
}

func ValidateBranchCode(code string) error {
	if !branchCodeRe.MatchString(code) {
		return apperror.New(apperror.CodeValidation, "branch code must be 2-6 uppercase alphanumeric characters")
	}
	return nil
}

func ValidateBranch(b *Branch) error {
	if b.TenantID == uuid.Nil {
		return apperror.New(apperror.CodeValidation, "tenant_id required")
	}
	if err := ValidateBranchCode(b.Code); err != nil {
		return err
	}
	if len(b.Name) < 2 || len(b.Name) > 200 {
		return apperror.New(apperror.CodeValidation, "branch name must be 2-200 characters")
	}
	if b.Timezone == "" {
		return apperror.New(apperror.CodeValidation, "timezone required")
	}
	return nil
}

// BranchRepository port.
type BranchRepository interface {
	FindByID(id uuid.UUID) (*Branch, error)
	FindByTenantAndCode(tenantID uuid.UUID, code string) (*Branch, error)
	ListByTenant(tenantID uuid.UUID) ([]Branch, error)
	Create(b *Branch) error
	Update(b *Branch) error
}
