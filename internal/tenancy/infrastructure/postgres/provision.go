package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dexotic/dexotic-lms/internal/identity/application/sessionctx"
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
	if p.pool == nil {
		return apperror.New(apperror.CodeUnavailable, "tenant provisioning unavailable")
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
	digest, ok := sessionctx.Digest(ctx)
	if !ok {
		return apperror.New(apperror.CodeDenied, "verified session required")
	}
	var verified bool
	if err := p.tx.QueryRow(ctx, "SELECT public.lock_verified_provisioning_session($1,$2,$3)", userID, email, digest).Scan(&verified); err != nil {
		return err
	}
	if !verified {
		return apperror.New(apperror.CodeDenied, "verified identity required")
	}
	return nil
}

func (p *provisioningTransaction) ClaimRequest(ctx context.Context, actorID uuid.UUID, keyHash, requestHash string) (*application.ProvisionReceipt, error) {
	if _, err := p.tx.Exec(ctx, "SELECT set_config('app.actor_id',$1,true)", actorID.String()); err != nil {
		return nil, err
	}
	var inserted bool
	err := p.tx.QueryRow(ctx, `INSERT INTO tenant_provisioning_requests(actor_id,key_hash,request_hash)
		VALUES ($1,$2,$3) ON CONFLICT DO NOTHING RETURNING true`, actorID, keyHash, requestHash).Scan(&inserted)
	if err == nil {
		return nil, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	var previousHash string
	var tenantID *uuid.UUID
	var slug *string
	if err := p.tx.QueryRow(ctx, `SELECT request_hash,tenant_id,tenant_slug FROM tenant_provisioning_requests
		WHERE actor_id=$1 AND key_hash=$2 FOR UPDATE`, actorID, keyHash).Scan(&previousHash, &tenantID, &slug); err != nil {
		return nil, err
	}
	if previousHash != requestHash {
		return nil, apperror.New(apperror.CodeConflict, "idempotency key reused with different input")
	}
	if tenantID == nil || slug == nil {
		return nil, apperror.New(apperror.CodeUnavailable, "provisioning retry unavailable")
	}
	var authorized bool
	if err := p.tx.QueryRow(ctx, "SELECT public.lock_provisioning_replay($1,$2)", actorID, *tenantID).Scan(&authorized); err != nil {
		return nil, err
	}
	if !authorized {
		return nil, apperror.New(apperror.CodeDenied, "tenant access denied")
	}
	return &application.ProvisionReceipt{TenantID: *tenantID, Slug: *slug}, nil
}

func (p *provisioningTransaction) CompleteRequest(ctx context.Context, actorID uuid.UUID, keyHash string, tenant *domain.Tenant) error {
	result, err := p.tx.Exec(ctx, `UPDATE tenant_provisioning_requests SET tenant_id=$3,tenant_slug=$4
		WHERE actor_id=$1 AND key_hash=$2 AND tenant_id IS NULL`, actorID, keyHash, tenant.ID, tenant.Slug)
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return apperror.New(apperror.CodeConflict, "provisioning request changed")
	}
	_, err = p.tx.Exec(ctx, "SELECT public.end_tenant_provisioning($1,$2)", tenant.ID, actorID)
	return err
}

func (p *provisioningTransaction) CreateTenant(ctx context.Context, tenant *domain.Tenant, actorID uuid.UUID, ownerEmail, keyHash string) error {
	digest, ok := sessionctx.Digest(ctx)
	if !ok {
		return apperror.New(apperror.CodeDenied, "verified session required")
	}
	_, err := p.tx.Exec(ctx, `SELECT public.begin_verified_tenant_provisioning($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, tenant.ID, actorID, keyHash, tenant.Slug, tenant.Name, tenant.Preset, tenant.Lifecycle, tenant.PlanName, tenant.CreatedAt, tenant.UpdatedAt, ownerEmail, digest)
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
	_, err := p.tx.Exec(ctx, `SELECT public.create_provisioning_owner($1,$2,$3,$4)`, owner.TenantID, owner.UserID, owner.ID, owner.CreatedAt)
	return err
}

func (p *provisioningTransaction) InitializeOrganization(ctx context.Context, tenant *domain.Tenant, owner *domain.Membership, branchName string) error {
	if p.organization == nil {
		return apperror.New(apperror.CodeUnavailable, "organization bootstrap unavailable")
	}
	return p.organization.Initialize(ctx, p.tx, orgapp.BootstrapInput{TenantID: tenant.ID, OwnerMembershipID: owner.ID, OwnerUserID: owner.UserID, Preset: string(tenant.Preset), BranchName: branchName, CreatedAt: tenant.CreatedAt})
}

func (p *provisioningTransaction) AppendProvisioned(ctx context.Context, tenant *domain.Tenant, actorRef, correlationID string) error {
	event := outbox.New("tenant.provisioned", 1, &tenant.ID, tenant.ID.String(), 1, actorRef, correlationID, map[string]any{"slug": tenant.Slug})
	return outbox.Append(ctx, p.tx, event)
}
