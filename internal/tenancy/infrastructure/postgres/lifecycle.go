package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/outbox"
	"github.com/dexotic/dexotic-lms/internal/tenancy/application"
	"github.com/dexotic/dexotic-lms/internal/tenancy/domain"
)

// LifecycleAuthorizer must enforce the approved platform policy using the
// supplied transaction. A nil authorizer makes lifecycle changes unavailable.
type LifecycleAuthorizer interface {
	AuthorizeLifecycle(ctx context.Context, tx pgx.Tx, actorID, tenantID uuid.UUID, target domain.Lifecycle) error
}

type LifecycleStore struct {
	pool       *pgxpool.Pool
	authorizer LifecycleAuthorizer
}

func NewLifecycleStore(pool *pgxpool.Pool, authorizer LifecycleAuthorizer) *LifecycleStore {
	return &LifecycleStore{pool: pool, authorizer: authorizer}
}

func (s *LifecycleStore) WithLockedTenant(ctx context.Context, tenantID uuid.UUID, fn func(application.LifecycleTransaction, *domain.Tenant) error) error {
	if s.pool == nil || s.authorizer == nil {
		return apperror.New(apperror.CodeUnavailable, "tenant lifecycle authorization unavailable")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tenant := &domain.Tenant{ID: tenantID}
	err = tx.QueryRow(ctx, "SELECT lifecycle, updated_at FROM tenants WHERE id=$1 FOR UPDATE", tenantID).Scan(&tenant.Lifecycle, &tenant.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.New(apperror.CodeDenied, "tenant lifecycle access denied")
	}
	if err != nil {
		return err
	}
	if err := fn(&lifecycleTransaction{tx: tx, tenantID: tenantID, authorizer: s.authorizer}, tenant); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type lifecycleTransaction struct {
	tx         pgx.Tx
	tenantID   uuid.UUID
	authorizer LifecycleAuthorizer
}

func (t *lifecycleTransaction) Authorize(ctx context.Context, actor uuid.UUID, target domain.Lifecycle) error {
	return t.authorizer.AuthorizeLifecycle(ctx, t.tx, actor, t.tenantID, target)
}

func (t *lifecycleTransaction) Save(ctx context.Context, change domain.LifecycleTransition, correlationID string) error {
	if change.TenantID != t.tenantID {
		return apperror.New(apperror.CodeDenied, "tenant lifecycle access denied")
	}
	var version int64
	err := t.tx.QueryRow(ctx, "UPDATE tenants SET lifecycle=$2, updated_at=$3, aggregate_version=aggregate_version+1 WHERE id=$1 AND lifecycle=$4 RETURNING aggregate_version", change.TenantID, change.To, change.At, change.From).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.New(apperror.CodeConflict, "tenant lifecycle changed")
	}
	if err != nil {
		return err
	}
	_, err = t.tx.Exec(ctx, `INSERT INTO platform_audit (id,actor_user_id,action,target_type,target_id,tenant_id,reason,correlation_id,created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`, uuid.New(), change.ActorID, "tenant.lifecycle_changed", "tenant", change.TenantID.String(), change.TenantID, change.Reason, correlationID, change.At)
	if err != nil {
		return err
	}
	event := outbox.New("tenant.lifecycle_changed", 1, &change.TenantID, change.TenantID.String(), version, change.ActorID.String(), correlationID, map[string]any{"from": change.From, "to": change.To})
	event.OccurredAt = change.At
	return outbox.Append(ctx, t.tx, event)
}
