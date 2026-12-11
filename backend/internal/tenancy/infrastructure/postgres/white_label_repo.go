package postgres

import (
	"context"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
	tenancyDomain "github.com/dexotic/dexotic-lms/backend/internal/tenancy/domain"
)

// WhiteLabelRepo is the pgx implementation of the tenant white-label request
// port. Reads join the submitter so the API can render a label without exposing
// a raw user id; RLS limits both tables to the caller's tenant.
type WhiteLabelRepo struct{ exec db.Executor }

const whiteLabelCols = `r.id,r.tenant_id,r.status,r.package_name,r.app_name,r.bundle_id,r.domain,
	r.theme_accent,r.icon_ref,r.note,r.submitted_by,COALESCE(u.display_name,''),COALESCE(u.email,''),
	r.submitted_at,r.decided_at,r.decision_note,r.created_at,r.updated_at`

func scanWhiteLabel(row interface{ Scan(...any) error }) (*tenancyDomain.WhiteLabelRequest, error) {
	var r tenancyDomain.WhiteLabelRequest
	err := row.Scan(
		&r.ID, &r.TenantID, &r.Status, &r.PackageName, &r.AppName, &r.BundleID, &r.Domain,
		&r.ThemeAccent, &r.IconRef, &r.Note, &r.SubmittedBy, &r.SubmittedByName, &r.SubmittedByEmail,
		&r.SubmittedAt, &r.DecidedAt, &r.DecisionNote, &r.CreatedAt, &r.UpdatedAt,
	)
	if err != nil {
		return nil, db.MapError(err, "white-label request not found")
	}
	return &r, nil
}

func (r *WhiteLabelRepo) FindLatestByTenant(ctx context.Context, tenantID uuid.UUID) (*tenancyDomain.WhiteLabelRequest, error) {
	const q = `SELECT ` + whiteLabelCols + `
		FROM tenant_white_label_requests r
		LEFT JOIN users u ON u.id = r.submitted_by
		WHERE r.tenant_id=$1
		ORDER BY r.created_at DESC
		LIMIT 1`
	return scanWhiteLabel(r.exec.QueryRow(ctx, q, tenantID))
}

func (r *WhiteLabelRepo) Create(ctx context.Context, req *tenancyDomain.WhiteLabelRequest) error {
	const q = `INSERT INTO tenant_white_label_requests(
			id,tenant_id,status,package_name,app_name,bundle_id,domain,theme_accent,icon_ref,note,
			submitted_by,submitted_at,decided_at,decision_note,created_at,updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`
	_, err := r.exec.Exec(ctx, q,
		req.ID, req.TenantID, req.Status, req.PackageName, req.AppName, req.BundleID, req.Domain,
		req.ThemeAccent, req.IconRef, req.Note, req.SubmittedBy, req.SubmittedAt, req.DecidedAt,
		req.DecisionNote, req.CreatedAt, req.UpdatedAt,
	)
	if err != nil {
		return db.MapError(err, "failed to record white-label request")
	}
	return nil
}
