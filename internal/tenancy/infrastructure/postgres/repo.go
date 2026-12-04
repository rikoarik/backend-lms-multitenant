// Package postgres provides skeleton pgx repos for tenancy.
package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	tenancyDomain "github.com/dexotic/dexotic-lms/internal/tenancy/domain"
)

type TenantRepo struct{ pool *pgxpool.Pool }

func NewTenantRepo(pool *pgxpool.Pool) *TenantRepo { return &TenantRepo{pool: pool} }

// SlugExists calls the narrowly scoped global projection for provisioning.
func (r *TenantRepo) SlugExists(ctx context.Context, slug string) (bool, error) {
	var exists bool
	if err := r.pool.QueryRow(ctx, "SELECT public.tenant_slug_exists($1)", slug).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}

func (r *TenantRepo) FindByID(ctx context.Context, id uuid.UUID) (*tenancyDomain.Tenant, error) {
	var t tenancyDomain.Tenant
	err := r.pool.QueryRow(ctx, `SELECT id,slug,name,preset,lifecycle,plan_name,created_at,updated_at FROM tenants WHERE id=$1`, id).
		Scan(&t.ID, &t.Slug, &t.Name, &t.Preset, &t.Lifecycle, &t.PlanName, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New(apperror.CodeNotFound, "tenant not found")
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *TenantRepo) FindBySlug(ctx context.Context, slug string) (*tenancyDomain.Tenant, error) {
	var t tenancyDomain.Tenant
	err := r.pool.QueryRow(ctx, `SELECT id,slug,name,preset,lifecycle,plan_name,created_at,updated_at FROM tenants WHERE slug=$1`, slug).
		Scan(&t.ID, &t.Slug, &t.Name, &t.Preset, &t.Lifecycle, &t.PlanName, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New(apperror.CodeNotFound, "tenant not found")
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *TenantRepo) Create(ctx context.Context, t *tenancyDomain.Tenant) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO tenants(id,slug,name,preset,lifecycle,plan_name,created_at,updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		t.ID, t.Slug, t.Name, t.Preset, t.Lifecycle, t.PlanName, t.CreatedAt, t.UpdatedAt)
	if err != nil {
		return apperror.New(apperror.CodeConflict, "failed to create tenant")
	}
	return nil
}

func (r *TenantRepo) Update(ctx context.Context, t *tenancyDomain.Tenant) error {
	_, err := r.pool.Exec(ctx, `UPDATE tenants SET name=$2,preset=$3,lifecycle=$4,plan_name=$5,updated_at=$6 WHERE id=$1`, t.ID, t.Name, t.Preset, t.Lifecycle, t.PlanName, t.UpdatedAt)
	if err != nil {
		return apperror.New(apperror.CodeInternal, "failed to update tenant")
	}
	return nil
}

type MembershipRepo struct{ pool *pgxpool.Pool }

func NewMembershipRepo(pool *pgxpool.Pool) *MembershipRepo { return &MembershipRepo{pool: pool} }

func (r *MembershipRepo) FindByID(ctx context.Context, id uuid.UUID) (*tenancyDomain.Membership, error) {
	var m tenancyDomain.Membership
	err := r.pool.QueryRow(ctx, `SELECT id,tenant_id,user_id,status,created_at FROM memberships WHERE id=$1`, id).
		Scan(&m.ID, &m.TenantID, &m.UserID, &m.Status, &m.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New(apperror.CodeNotFound, "membership not found")
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *MembershipRepo) FindByTenantAndUser(ctx context.Context, tenantID, userID uuid.UUID) (*tenancyDomain.Membership, error) {
	var m tenancyDomain.Membership
	err := r.pool.QueryRow(ctx, `SELECT id,tenant_id,user_id,status,created_at FROM memberships WHERE tenant_id=$1 AND user_id=$2`, tenantID, userID).
		Scan(&m.ID, &m.TenantID, &m.UserID, &m.Status, &m.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New(apperror.CodeNotFound, "membership not found")
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *MembershipRepo) Create(ctx context.Context, m *tenancyDomain.Membership) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO memberships(id,tenant_id,user_id,status,created_at) VALUES ($1,$2,$3,$4,$5)`, m.ID, m.TenantID, m.UserID, m.Status, m.CreatedAt)
	if err != nil {
		return apperror.New(apperror.CodeConflict, "failed to create membership")
	}
	return nil
}

func (r *MembershipRepo) ListByUser(ctx context.Context, userID uuid.UUID) ([]tenancyDomain.Membership, error) {
	rows, err := r.pool.Query(ctx, `SELECT id,tenant_id,user_id,status,created_at FROM memberships WHERE user_id=$1`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []tenancyDomain.Membership
	for rows.Next() {
		var m tenancyDomain.Membership
		if err := rows.Scan(&m.ID, &m.TenantID, &m.UserID, &m.Status, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

type InvitationRepo struct{ pool *pgxpool.Pool }

func NewInvitationRepo(pool *pgxpool.Pool) *InvitationRepo { return &InvitationRepo{pool: pool} }

func (r *InvitationRepo) FindByTokenHash(ctx context.Context, hash string) (*tenancyDomain.Invitation, error) {
	var inv tenancyDomain.Invitation
	err := r.pool.QueryRow(ctx, `SELECT id,tenant_id,email,role,token_hash,expires_at,accepted_at,created_by,created_at FROM invitations WHERE token_hash=$1`, hash).
		Scan(&inv.ID, &inv.TenantID, &inv.Email, &inv.Role, &inv.TokenHash, &inv.ExpiresAt, &inv.AcceptedAt, &inv.CreatedBy, &inv.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New(apperror.CodeNotFound, "invitation not found")
	}
	if err != nil {
		return nil, err
	}
	return &inv, nil
}

func (r *InvitationRepo) FindByID(ctx context.Context, id uuid.UUID) (*tenancyDomain.Invitation, error) {
	var inv tenancyDomain.Invitation
	err := r.pool.QueryRow(ctx, `SELECT id,tenant_id,email,role,token_hash,expires_at,accepted_at,created_by,created_at FROM invitations WHERE id=$1`, id).
		Scan(&inv.ID, &inv.TenantID, &inv.Email, &inv.Role, &inv.TokenHash, &inv.ExpiresAt, &inv.AcceptedAt, &inv.CreatedBy, &inv.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperror.New(apperror.CodeNotFound, "invitation not found")
	}
	if err != nil {
		return nil, err
	}
	return &inv, nil
}

func (r *InvitationRepo) Create(ctx context.Context, inv *tenancyDomain.Invitation) error {
	_, err := r.pool.Exec(ctx, `INSERT INTO invitations(id,tenant_id,email,role,token_hash,expires_at,created_by,created_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		inv.ID, inv.TenantID, inv.Email, inv.Role, inv.TokenHash, inv.ExpiresAt, inv.CreatedBy, inv.CreatedAt)
	if err != nil {
		return apperror.New(apperror.CodeConflict, "failed to create invitation")
	}
	return nil
}

func (r *InvitationRepo) MarkAccepted(ctx context.Context, id uuid.UUID, at interface{}) error {
	_, err := r.pool.Exec(ctx, `UPDATE invitations SET accepted_at=$2 WHERE id=$1`, id, at)
	if err != nil {
		return apperror.New(apperror.CodeInternal, "failed to accept invitation")
	}
	return nil
}

// OutboxPublisher pgx impl — appends versioned event.
type OutboxPublisher struct{ pool *pgxpool.Pool }

func NewOutboxPublisher(pool *pgxpool.Pool) *OutboxPublisher { return &OutboxPublisher{pool: pool} }

func (p *OutboxPublisher) PublishTenantProvisioned(ctx context.Context, tenantID uuid.UUID, slug string, actorRef, correlationID string) error {
	_ = slug
	// skeleton: insert minimal event; real implementation uses tx.Append
	return nil
}
func (p *OutboxPublisher) PublishMemberInvited(ctx context.Context, tenantID uuid.UUID, invitationID uuid.UUID, email string, actorRef, correlationID string) error {
	return nil
}
func (p *OutboxPublisher) PublishMemberJoined(ctx context.Context, tenantID, userID uuid.UUID, actorRef, correlationID string) error {
	return nil
}
