// Package postgres provides pgx implementations for the platform-console
// module. Build rows and audit entries are written inside an explicit
// platform-scope transaction; RLS policies make the table platform-only.
package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	platformApp "github.com/dexotic/dexotic-lms/backend/internal/platformconsole/application"
	platformDomain "github.com/dexotic/dexotic-lms/backend/internal/platformconsole/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// Factory binds repositories to a scoped executor.
type Factory struct{}

// NewFactory builds the postgres repository factory.
func NewFactory() *Factory { return &Factory{} }

// For returns repositories bound to exec.
func (f *Factory) For(exec db.Executor) platformApp.Repos { return &repos{exec: exec} }

type repos struct{ exec db.Executor }

func (r *repos) Builds() platformApp.BuildRepo { return &BuildRepo{exec: r.exec} }
func (r *repos) Audit() platformApp.AuditRepo  { return &AuditRepo{exec: r.exec} }

// ---------------------------------------------------------------------------
// White-label build queue (PL-08)
// ---------------------------------------------------------------------------

// BuildRepo persists white-label build requests.
type BuildRepo struct{ exec db.Executor }

// buildViewCols joins the tenant name/slug for display. tenants is a
// platform-scoped read projection, not another module's business rows.
const buildViewCols = `b.id, b.tenant_id, t.name, t.slug::text, b.package_name,
	b.platform, b.status, b.note, b.created_at, b.updated_at`

const buildViewFrom = ` FROM white_label_builds b JOIN tenants t ON t.id = b.tenant_id`

func scanBuildView(row pgx.Row) (*platformDomain.BuildView, error) {
	var v platformDomain.BuildView
	if err := row.Scan(&v.ID, &v.TenantID, &v.TenantName, &v.TenantSlug, &v.PackageName,
		&v.Platform, &v.Status, &v.Note, &v.CreatedAt, &v.UpdatedAt); err != nil {
		return nil, err
	}
	return &v, nil
}

// Create inserts one request row.
func (r *BuildRepo) Create(ctx context.Context, b *platformDomain.WhiteLabelBuild) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO white_label_builds
		(id, tenant_id, package_name, platform, status, note, requested_by, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		b.ID, b.TenantID, b.PackageName, b.Platform, b.Status, b.Note, b.RequestedBy, b.CreatedAt, b.UpdatedAt)
	return db.MapError(err, "white-label build not found")
}

// Get returns one row with its tenant label.
func (r *BuildRepo) Get(ctx context.Context, id uuid.UUID) (*platformDomain.BuildView, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+buildViewCols+buildViewFrom+` WHERE b.id=$1`, id)
	view, err := scanBuildView(row)
	if err != nil {
		return nil, db.MapError(err, "white-label build not found")
	}
	return view, nil
}

// List returns every queued row newest first.
func (r *BuildRepo) List(ctx context.Context) ([]platformDomain.BuildView, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+buildViewCols+buildViewFrom+` ORDER BY b.created_at DESC`)
	if err != nil {
		return nil, db.MapError(err, "white-label builds unavailable")
	}
	defer rows.Close()
	out := make([]platformDomain.BuildView, 0)
	for rows.Next() {
		view, err := scanBuildView(rows)
		if err != nil {
			return nil, db.MapError(err, "white-label build row")
		}
		out = append(out, *view)
	}
	return out, db.MapError(rows.Err(), "white-label builds")
}

// HasOpenRequest reports whether an in-flight request already exists for the
// same tenant, package label and platform.
func (r *BuildRepo) HasOpenRequest(ctx context.Context, tenantID uuid.UUID, packageName, platform string) (bool, error) {
	var exists bool
	err := r.exec.QueryRow(ctx, `SELECT EXISTS (
		SELECT 1 FROM white_label_builds
		WHERE tenant_id=$1 AND lower(package_name)=lower($2) AND platform=$3
		  AND status IN ('requested','building','review')
	)`, tenantID, packageName, platform).Scan(&exists)
	if err != nil {
		return false, db.MapError(err, "white-label queue unavailable")
	}
	return exists, nil
}

// ---------------------------------------------------------------------------
// Platform audit (append)
// ---------------------------------------------------------------------------

// AuditRepo appends the shared platform audit trail. The row is written in the
// same transaction as the change it records.
type AuditRepo struct{ exec db.Executor }

const nilUUID = "00000000-0000-0000-0000-000000000000"

// Append records one platform action. reason must already be normalized and
// must never carry a secret.
func (r *AuditRepo) Append(ctx context.Context, actorID uuid.UUID, action, targetType, targetID string, tenantID *uuid.UUID, reason, correlationID string) error {
	_, err := r.exec.Exec(ctx, `
INSERT INTO platform_audit(actor_user_id, action, target_type, target_id, tenant_id, reason, correlation_id)
VALUES (NULLIF($1, '`+nilUUID+`'::uuid), $2, $3, $4, $5, $6, $7)`,
		actorID, action, targetType, targetID, tenantID, reason, correlationID)
	if err != nil {
		return db.MapError(err, "failed to record platform audit")
	}
	return nil
}
