package postgres

import (
	"context"
	"strings"
	"time"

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
	if strings.TrimSpace(config.OwnerRoleKey) == "" || strings.TrimSpace(config.OwnerRoleName) == "" || len(config.OwnerPermissionKeys) == 0 {
		return apperror.New(apperror.CodeUnavailable, "owner role policy unavailable")
	}
	branch := domain.Branch{ID: uuid.New(), TenantID: input.TenantID, Code: config.BranchCode, Name: strings.TrimSpace(input.BranchName), Status: "active", Timezone: config.Timezone, CreatedAt: input.CreatedAt.UTC()}
	if err := domain.ValidateBranch(&branch); err != nil {
		return err
	}
	if _, err := time.LoadLocation(branch.Timezone); err != nil {
		return apperror.New(apperror.CodeUnavailable, "bootstrap timezone unavailable")
	}
	seen := make(map[string]bool, len(config.OwnerPermissionKeys))
	for _, key := range config.OwnerPermissionKeys {
		if strings.TrimSpace(key) == "" || seen[key] {
			return apperror.New(apperror.CodeUnavailable, "invalid owner permission policy")
		}
		seen[key] = true
	}
	if _, err := tx.Exec(ctx, `INSERT INTO branches(id,tenant_id,code,name,status,timezone,address,created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, branch.ID, branch.TenantID, branch.Code, branch.Name, branch.Status, branch.Timezone, branch.Address, branch.CreatedAt); err != nil {
		return err
	}
	roleID := uuid.New()
	if _, err := tx.Exec(ctx, `INSERT INTO roles(id,tenant_id,key,name,system,created_at) VALUES ($1,$2,$3,$4,true,$5)`, roleID, input.TenantID, config.OwnerRoleKey, config.OwnerRoleName, input.CreatedAt.UTC()); err != nil {
		return err
	}
	for _, key := range config.OwnerPermissionKeys {
		result, err := tx.Exec(ctx, `INSERT INTO role_permissions(tenant_id,role_id,permission_id) SELECT $1,$2,id FROM permissions WHERE key=$3`, input.TenantID, roleID, key)
		if err != nil {
			return err
		}
		if result.RowsAffected() != 1 {
			return apperror.New(apperror.CodeUnavailable, "owner permission policy unavailable")
		}
	}
	result, err := tx.Exec(ctx, `INSERT INTO role_grants(id,tenant_id,membership_id,role_id,branch_id,granted_by,created_at)
		SELECT $1,$2,$3,$4,NULL,$5,$6 WHERE EXISTS (
			SELECT 1 FROM memberships WHERE tenant_id=$2 AND id=$3 AND user_id=$5 AND status='active'
		)`, uuid.New(), input.TenantID, input.OwnerMembershipID, roleID, input.OwnerUserID, input.CreatedAt.UTC())
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return apperror.New(apperror.CodeDenied, "owner membership unavailable")
	}
	return nil
}
