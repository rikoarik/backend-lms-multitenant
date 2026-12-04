package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/dexotic/dexotic-lms/internal/organization/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
)

type BranchReader struct {
	pool *db.Pool
}

func NewBranchReader(pool *db.Pool) *BranchReader {
	return &BranchReader{pool: pool}
}

func (r *BranchReader) ListAuthorized(ctx context.Context, actorID, tenantID uuid.UUID, limit int, after *uuid.UUID) ([]domain.Branch, error) {
	branches := make([]domain.Branch, 0)
	err := r.pool.WithTenant(ctx, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT b.id, b.tenant_id, b.code, b.name, b.status, b.timezone, b.address, b.created_at
			FROM branches b WHERE b.tenant_id=$1 AND ($4::uuid IS NULL OR b.id > $4) AND EXISTS (
				SELECT 1 FROM memberships m
				JOIN role_grants rg ON rg.tenant_id=m.tenant_id AND rg.membership_id=m.id
				JOIN role_permissions rp ON rp.tenant_id=rg.tenant_id AND rp.role_id=rg.role_id
				JOIN permissions p ON p.id=rp.permission_id
				WHERE m.tenant_id=$1 AND m.user_id=$2 AND m.status='active'
				  AND p.key='org:read' AND (rg.branch_id IS NULL OR rg.branch_id=b.id)
			) ORDER BY b.id LIMIT $3`, tenantID, actorID, limit, after)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var branch domain.Branch
			if err := rows.Scan(&branch.ID, &branch.TenantID, &branch.Code, &branch.Name,
				&branch.Status, &branch.Timezone, &branch.Address, &branch.CreatedAt); err != nil {
				return err
			}
			branches = append(branches, branch)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return branches, nil
}
