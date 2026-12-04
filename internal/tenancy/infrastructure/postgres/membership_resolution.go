package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/tenancy/domain"
)

type ActiveMembershipReader struct{ pool *pgxpool.Pool }

func NewActiveMembershipReader(pool *pgxpool.Pool) *ActiveMembershipReader {
	return &ActiveMembershipReader{pool: pool}
}

func (r *ActiveMembershipReader) ResolveActiveMembership(ctx context.Context, actorID uuid.UUID, slug string) (uuid.UUID, domain.Lifecycle, error) {
	var tenantID uuid.UUID
	var lifecycle domain.Lifecycle
	err := r.pool.QueryRow(ctx, "SELECT tenant_id,lifecycle FROM public.resolve_active_membership($1,$2)", actorID, slug).Scan(&tenantID, &lifecycle)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, "", apperror.New(apperror.CodeDenied, "tenant access denied")
	}
	if err != nil {
		return uuid.Nil, "", err
	}
	return tenantID, lifecycle, nil
}
