package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dexotic/dexotic-lms/internal/identity/application/sessionctx"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/tenancy/application"
)

type WorkspaceReader struct{ pool *pgxpool.Pool }

func NewWorkspaceReader(pool *pgxpool.Pool) *WorkspaceReader { return &WorkspaceReader{pool: pool} }

func (r *WorkspaceReader) ListActiveWorkspaces(ctx context.Context, actorID uuid.UUID) ([]application.Workspace, error) {
	digest, ok := sessionctx.Digest(ctx)
	if !ok {
		return nil, apperror.New(apperror.CodeDenied, "verified session required")
	}
	rows, err := r.pool.Query(ctx, "SELECT tenant_id,tenant_name,slug,preset FROM public.list_active_workspaces($1,$2)", actorID, digest)
	if err != nil {
		return nil, listingError(err)
	}
	defer rows.Close()
	workspaces := make([]application.Workspace, 0)
	for rows.Next() {
		var item application.Workspace
		if err := rows.Scan(&item.TenantID, &item.TenantName, &item.Slug, &item.Preset); err != nil {
			return nil, err
		}
		if item.Preset == "highered" {
			item.Preset = "higher_ed"
		}
		workspaces = append(workspaces, item)
	}
	if err := rows.Err(); err != nil {
		return nil, listingError(err)
	}
	return workspaces, nil
}
