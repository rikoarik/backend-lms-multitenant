package application

import (
	"context"
	"time"

	"github.com/google/uuid"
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

type BootstrapInput struct {
	TenantID          uuid.UUID
	OwnerMembershipID uuid.UUID
	OwnerUserID       uuid.UUID
	Preset            string
	BranchName        string
	CreatedAt         time.Time
}
