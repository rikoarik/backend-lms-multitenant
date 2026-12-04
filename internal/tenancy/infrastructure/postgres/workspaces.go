package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dexotic/dexotic-lms/internal/tenancy/application"
)

type WorkspaceReader struct{ pool *pgxpool.Pool }

func NewWorkspaceReader(pool *pgxpool.Pool) *WorkspaceReader { return &WorkspaceReader{pool: pool} }

func (r *WorkspaceReader) ListActiveWorkspaces(ctx context.Context, actorID uuid.UUID) ([]application.Workspace, error) {
	rows, err := r.pool.Query(ctx, "SELECT tenant_id,tenant_name,slug,preset FROM public.list_active_workspaces($1)", actorID)
	if err != nil {
		return nil, err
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
		return nil, err
	}
	return workspaces, nil
}
