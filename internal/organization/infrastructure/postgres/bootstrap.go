package postgres

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/dexotic/dexotic-lms/internal/organization/application"
	"github.com/dexotic/dexotic-lms/internal/organization/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
)

// OrganizationBootstrapper writes organization-owned rows using the caller's
// provisioning transaction; it never commits the transaction itself.
type OrganizationBootstrapper struct{ policy application.BootstrapPolicy }

func NewOrganizationBootstrapper(policy application.BootstrapPolicy) *OrganizationBootstrapper {
	return &OrganizationBootstrapper{policy: policy}
}

func (b *OrganizationBootstrapper) Initialize(ctx context.Context, tx pgx.Tx, input application.BootstrapInput) error {
	if b == nil || b.policy == nil || tx == nil {
		return apperror.New(apperror.CodeUnavailable, "organization bootstrap unavailable")
	}
	if input.TenantID == uuid.Nil || input.OwnerMembershipID == uuid.Nil || input.OwnerUserID == uuid.Nil || input.CreatedAt.IsZero() {
		return apperror.New(apperror.CodeValidation, "invalid organization bootstrap context")
	}
	config, err := b.policy.ForPreset(ctx, input.Preset)
	if err != nil {
		return err
	}
	if err := application.ValidateBootstrapConfiguration(config); err != nil {
		return err
	}
	branch := domain.Branch{ID: uuid.New(), TenantID: input.TenantID, Code: config.BranchCode, Name: strings.TrimSpace(input.BranchName), Status: "active", Timezone: config.Timezone, CreatedAt: input.CreatedAt.UTC()}
	if err := domain.ValidateBranch(&branch); err != nil {
		return err
	}
	roleID := uuid.New()
	_, err = tx.Exec(ctx, `SELECT public.initialize_provisioning_organization($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		input.TenantID, input.OwnerUserID, input.OwnerMembershipID, branch.ID, branch.Code,
		branch.Name, branch.Timezone, roleID, config.OwnerRoleKey, config.OwnerRoleName,
		uuid.New(), config.OwnerPermissionKeys, input.CreatedAt.UTC())
	return err
}
