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
	"github.com/dexotic/dexotic-lms/internal/tenancy/application"
	"github.com/dexotic/dexotic-lms/internal/tenancy/domain"
)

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

func (p *Provisioner) WithinTransaction(ctx context.Context, fn func(application.ProvisioningTransaction) error) error {
	if p.pool == nil || p.organization == nil {
		return apperror.New(apperror.CodeUnavailable, "organization bootstrap unavailable")
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := fn(&provisioningTransaction{tx: tx, organization: p.organization}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type provisioningTransaction struct {
	tx           pgx.Tx
	organization InitialOrganizationBootstrapper
}

func (p *provisioningTransaction) VerifyOwner(ctx context.Context, userID uuid.UUID, email string) error {
	var verified bool
	if err := p.tx.QueryRow(ctx, "SELECT public.lock_verified_provisioning_owner($1,$2)", userID, email).Scan(&verified); err != nil {
		return err
	}
	if !verified {
		return apperror.New(apperror.CodeDenied, "verified identity required")
	}
	return nil
}

func (p *provisioningTransaction) CreateTenant(ctx context.Context, tenant *domain.Tenant) error {
	_, err := p.tx.Exec(ctx, `INSERT INTO tenants(id,slug,name,preset,lifecycle,plan_name,created_at,updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, tenant.ID, tenant.Slug, tenant.Name, tenant.Preset, tenant.Lifecycle, tenant.PlanName, tenant.CreatedAt, tenant.UpdatedAt)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "idx_tenants_slug" {
		return apperror.New(apperror.CodeConflict, "slug already taken")
	}
	return err
}

func (p *provisioningTransaction) SetTenantScope(ctx context.Context, tenantID uuid.UUID) error {
	_, err := p.tx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true)", tenantID.String())
	return err
}

func (p *provisioningTransaction) CreateMembership(ctx context.Context, owner *domain.Membership) error {
	_, err := p.tx.Exec(ctx, `INSERT INTO memberships(id,tenant_id,user_id,status,created_at) VALUES ($1,$2,$3,$4,$5)`, owner.ID, owner.TenantID, owner.UserID, owner.Status, owner.CreatedAt)
	return err
}

func (p *provisioningTransaction) InitializeOrganization(ctx context.Context, tenant *domain.Tenant, owner *domain.Membership, branchName string) error {
	return p.organization.Initialize(ctx, p.tx, orgapp.BootstrapInput{TenantID: tenant.ID, OwnerMembershipID: owner.ID, OwnerUserID: owner.UserID, Preset: string(tenant.Preset), BranchName: branchName, CreatedAt: tenant.CreatedAt})
}

func (p *provisioningTransaction) AppendProvisioned(ctx context.Context, tenant *domain.Tenant, actorRef, correlationID string) error {
	event := outbox.New("tenant.provisioned", 1, &tenant.ID, tenant.ID.String(), 1, actorRef, correlationID, map[string]any{"slug": tenant.Slug})
	return outbox.Append(ctx, p.tx, event)
}
