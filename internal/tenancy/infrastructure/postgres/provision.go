package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	orgapp "github.com/dexotic/dexotic-lms/internal/organization/application"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/outbox"
	"github.com/dexotic/dexotic-lms/internal/tenancy/domain"
)

// Provisioner persists the tenant, owner membership and event atomically.
type Provisioner struct {
	pool         *pgxpool.Pool
	organization InitialOrganizationBootstrapper
}

type InitialOrganizationBootstrapper interface {
	Initialize(context.Context, pgx.Tx, orgapp.BootstrapInput) error
}

func NewProvisioner(pool *pgxpool.Pool, organization InitialOrganizationBootstrapper) *Provisioner {
	return &Provisioner{pool: pool, organization: organization}
}

func (p *Provisioner) Provision(ctx context.Context, tenant *domain.Tenant, owner *domain.Membership, branchName, actorRef, correlationID string) error {
	if tenant == nil || owner == nil || tenant.ID == uuid.Nil || owner.TenantID != tenant.ID {
		return apperror.New(apperror.CodeValidation, "tenant and owner membership must match")
	}
	if p.pool == nil || p.organization == nil {
		return apperror.New(apperror.CodeUnavailable, "organization bootstrap unavailable")
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var verified bool
	if err := tx.QueryRow(ctx, "SELECT public.lock_verified_provisioning_actor($1)", owner.UserID).Scan(&verified); err != nil {
		return err
	}
	if !verified {
		return apperror.New(apperror.CodeDenied, "verified identity required")
	}

	_, err = tx.Exec(ctx, `INSERT INTO tenants(id,slug,name,preset,lifecycle,plan_name,created_at,updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		tenant.ID, tenant.Slug, tenant.Name, tenant.Preset, tenant.Lifecycle, tenant.PlanName, tenant.CreatedAt, tenant.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "idx_tenants_slug" {
			return apperror.New(apperror.CodeConflict, "slug already taken")
		}
		return err
	}
	if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true)", tenant.ID.String()); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO memberships(id,tenant_id,user_id,status,created_at) VALUES ($1,$2,$3,$4,$5)`,
		owner.ID, owner.TenantID, owner.UserID, owner.Status, owner.CreatedAt)
	if err != nil {
		return err
	}
	if err := p.organization.Initialize(ctx, tx, orgapp.BootstrapInput{TenantID: tenant.ID, OwnerMembershipID: owner.ID, OwnerUserID: owner.UserID, Preset: string(tenant.Preset), BranchName: branchName, CreatedAt: tenant.CreatedAt}); err != nil {
		return err
	}
	event := outbox.New("tenant.provisioned", 1, &tenant.ID, tenant.ID.String(), 1, actorRef, correlationID, map[string]any{"slug": tenant.Slug})
	if err := outbox.Append(ctx, tx, event); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
