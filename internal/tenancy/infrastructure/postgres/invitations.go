package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dexotic/dexotic-lms/internal/tenancy/application"
)

type PendingInvitationReader struct{ pool *pgxpool.Pool }

func NewPendingInvitationReader(pool *pgxpool.Pool) *PendingInvitationReader {
	return &PendingInvitationReader{pool: pool}
}

func (r *PendingInvitationReader) ListPending(ctx context.Context, actorID uuid.UUID) ([]application.PendingInvitation, error) {
	rows, err := r.pool.Query(ctx, "SELECT invitation_id,tenant_id,tenant_name,tenant_slug,role_key,expires_at FROM public.list_pending_invitations($1)", actorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	invitations := make([]application.PendingInvitation, 0)
	for rows.Next() {
		var item application.PendingInvitation
		if err := rows.Scan(&item.ID, &item.TenantID, &item.TenantName, &item.TenantSlug, &item.Role, &item.ExpiresAt); err != nil {
			return nil, err
		}
		invitations = append(invitations, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return invitations, nil
}
