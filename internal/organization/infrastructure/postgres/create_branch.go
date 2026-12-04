package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/dexotic/dexotic-lms/internal/organization/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
	"github.com/dexotic/dexotic-lms/internal/shared/outbox"
)

type BranchCreator struct{ pool *db.Pool }

func NewBranchCreator(pool *db.Pool) *BranchCreator { return &BranchCreator{pool: pool} }

func (c *BranchCreator) CreateAuthorized(ctx context.Context, actorID uuid.UUID, branch domain.Branch, keyHash, requestHash, correlationID string) (domain.Branch, error) {
	var saved domain.Branch
	if c.pool == nil || actorID == uuid.Nil || branch.TenantID == uuid.Nil || branch.ID == uuid.Nil {
		return saved, apperror.New(apperror.CodeUnavailable, "branch creation unavailable")
	}
	err := c.pool.WithTenant(ctx, branch.TenantID, func(tx pgx.Tx) error {
		var authorized bool
		if err := tx.QueryRow(ctx, "SELECT public.lock_branch_creation_authorization($1)", actorID).Scan(&authorized); err != nil {
			return err
		}
		if !authorized {
			return apperror.New(apperror.CodeDenied, "branch creation denied")
		}
		var inserted bool
		err := tx.QueryRow(ctx, `INSERT INTO branch_creation_requests(tenant_id,actor_id,key_hash,request_hash)
			VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING RETURNING true`, branch.TenantID, actorID, keyHash, requestHash).Scan(&inserted)
		if errors.Is(err, pgx.ErrNoRows) {
			var storedHash string
			var response []byte
			if err := tx.QueryRow(ctx, `SELECT request_hash,response FROM branch_creation_requests
				WHERE tenant_id=$1 AND actor_id=$2 AND key_hash=$3 FOR UPDATE`, branch.TenantID, actorID, keyHash).Scan(&storedHash, &response); err != nil {
				return err
			}
			if storedHash != requestHash {
				return apperror.New(apperror.CodeConflict, "idempotency key reused with different input")
			}
			if len(response) == 0 {
				return apperror.New(apperror.CodeUnavailable, "branch creation retry unavailable")
			}
			return json.Unmarshal(response, &saved)
		}
		if err != nil {
			return err
		}
		var id uuid.UUID
		err = tx.QueryRow(ctx, `INSERT INTO branches(id,tenant_id,code,name,status,timezone,address,created_at)
			SELECT $1,$2,$3,$4,$5,$6,$7,$8 WHERE EXISTS (
				SELECT 1 FROM memberships m
				JOIN role_grants rg ON rg.tenant_id=m.tenant_id AND rg.membership_id=m.id
				JOIN role_permissions rp ON rp.tenant_id=rg.tenant_id AND rp.role_id=rg.role_id
				JOIN permissions p ON p.id=rp.permission_id
				WHERE m.tenant_id=$2 AND m.user_id=$9 AND m.status='active'
				  AND rg.branch_id IS NULL AND p.key='org:write'
			) RETURNING id`, branch.ID, branch.TenantID, branch.Code, branch.Name, branch.Status, branch.Timezone, branch.Address, branch.CreatedAt, actorID).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperror.New(apperror.CodeDenied, "branch creation denied")
		}
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "branches_tenant_id_code_key" {
				return apperror.New(apperror.CodeConflict, "branch code already exists")
			}
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO organization_audit(id,tenant_id,actor_id,action,branch_id,correlation_id,occurred_at)
			VALUES ($1,$2,$3,'branch.created',$4,$5,$6)`, uuid.New(), branch.TenantID, actorID, branch.ID, correlationID, branch.CreatedAt); err != nil {
			return err
		}
		event := outbox.New("organization.branch_created", 1, &branch.TenantID, branch.ID.String(), 1, actorID.String(), correlationID, map[string]any{})
		event.OccurredAt = branch.CreatedAt
		if err := outbox.Append(ctx, tx, event); err != nil {
			return err
		}
		response, err := json.Marshal(branch)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "UPDATE branch_creation_requests SET response=$4 WHERE tenant_id=$1 AND actor_id=$2 AND key_hash=$3", branch.TenantID, actorID, keyHash, response); err != nil {
			return err
		}
		saved = branch
		return nil
	})
	if err != nil {
		return domain.Branch{}, err
	}
	return saved, nil
}
