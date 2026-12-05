package application

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/organization/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
)

// BootstrapPolicy supplies reviewed initial organization configuration. It is
// server-owned; the onboarding client cannot select its own owner permissions.
type BootstrapPolicy interface {
	ForPreset(ctx context.Context, preset string) (BootstrapConfiguration, error)
}

type BootstrapConfiguration struct {
	BranchCode          string
	Timezone            string
	OwnerRoleKey        string
	OwnerRoleName       string
	OwnerPermissionKeys []string
}

// ValidateBootstrapConfiguration validates server-owned values before any
// organization records are written.
func ValidateBootstrapConfiguration(config BootstrapConfiguration) error {
	clean := func(value string) bool { return value != "" && value == strings.TrimSpace(value) }
	if !clean(config.OwnerRoleKey) || !clean(config.OwnerRoleName) || len(config.OwnerPermissionKeys) == 0 {
		return apperror.New(apperror.CodeUnavailable, "owner role policy unavailable")
	}
	if err := domain.ValidateBranchCode(config.BranchCode); err != nil {
		return apperror.New(apperror.CodeUnavailable, "bootstrap branch code unavailable")
	}
	if !clean(config.Timezone) || config.Timezone == "Local" {
		return apperror.New(apperror.CodeUnavailable, "bootstrap timezone unavailable")
	}
	if _, err := time.LoadLocation(config.Timezone); err != nil {
		return apperror.New(apperror.CodeUnavailable, "bootstrap timezone unavailable")
	}
	seen := make(map[string]bool, len(config.OwnerPermissionKeys))
	for _, key := range config.OwnerPermissionKeys {
		if !clean(key) || seen[key] {
			return apperror.New(apperror.CodeUnavailable, "invalid owner permission policy")
		}
		seen[key] = true
	}
	return nil
}

type BootstrapInput struct {
	TenantID          uuid.UUID
	OwnerMembershipID uuid.UUID
	OwnerUserID       uuid.UUID
	Preset            string
	BranchName        string
	CreatedAt         time.Time
}
