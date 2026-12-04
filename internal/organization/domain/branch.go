package domain

import (
	"regexp"
	"time"
	"unicode/utf8"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/google/uuid"
)

var branchCodeRe = regexp.MustCompile(`^[A-Z0-9-]{2,16}$`)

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
		return apperror.New(apperror.CodeValidation, "branch code must be 2-16 uppercase letters, digits or hyphens")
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
	if length := utf8.RuneCountInString(b.Name); length < 2 || length > 80 {
		return apperror.New(apperror.CodeValidation, "branch name must be 2-80 characters")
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
