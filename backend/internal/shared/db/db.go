// Package db wraps pgx pooling with tenant-safe transaction helpers.
//
// The pool connects as the migration/bootstrap role. Every request transaction
// first switches to the unprivileged runtime role (dexotic_app: NOLOGIN,
// NOSUPERUSER, NOBYPASSRLS) and then publishes the verified scope as
// transaction-local GUCs. PostgreSQL row level security therefore applies to
// request traffic: the runtime role is not the table owner and cannot bypass
// RLS. Table owners keep using the raw pool only for migrations.
package db

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

// defaultRuntimeRole is the unprivileged role used for request transactions.
const defaultRuntimeRole = "dexotic_app"

// defaultMaxConns is the pool size the project shipped with before it was
// configurable. Raising the production value is a measured operator decision.
const (
	defaultMaxConns = 10
	maxAllowedConns = 100
)

var roleNameRe = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)

// Executor is satisfied by *pgxpool.Pool and pgx.Tx. Repositories take an
// Executor so the application can bind them to a scoped transaction.
type Executor interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Scope is the verified request scope. It is always derived server-side from a
// credential and resource lookup, never from a client-supplied header.
type Scope struct {
	// Platform marks an explicit platform/global operation. Only platform use
	// cases set it; it is never copied from request input.
	Platform   bool
	ActorID    uuid.UUID
	ActorEmail string
	TenantID   uuid.UUID
}

// Pool is a thin wrapper carrying connection defaults and the runtime role.
type Pool struct {
	inner       *pgxpool.Pool
	runtimeRole string
}

// Connect opens a pool. databaseURL comes from typed config/secret store only.
// maxConns caps this process's pool; pass 0 for the historical default of 10.
// Each request runs several short transactions, so this ceiling decides how
// much concurrency the API can actually serve (see NFR-04).
func Connect(ctx context.Context, databaseURL string, maxConns int) (*Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	if maxConns == 0 {
		maxConns = defaultMaxConns
	}
	if maxConns < 1 {
		return nil, fmt.Errorf("max connections must be at least 1, got %d", maxConns)
	}
	if maxConns > maxAllowedConns {
		return nil, fmt.Errorf("max connections must not exceed %d, got %d", maxAllowedConns, maxConns)
	}
	cfg.MaxConns = int32(maxConns)
	cfg.MinConns = 1
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.MaxConnIdleTime = 5 * time.Minute
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open pool: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	role := os.Getenv("LMS_DB_RUNTIME_ROLE")
	if role == "" {
		role = defaultRuntimeRole
	}
	if !roleNameRe.MatchString(role) {
		pool.Close()
		return nil, fmt.Errorf("invalid LMS_DB_RUNTIME_ROLE %q", role)
	}
	return &Pool{inner: pool, runtimeRole: role}, nil
}

// Close releases the pool.
func (p *Pool) Close() {
	if p != nil && p.inner != nil {
		p.inner.Close()
	}
}

// Inner exposes the raw pool for migrations and health checks only. Request
// code must use Do so RLS scope is always set.
func (p *Pool) Inner() *pgxpool.Pool { return p.inner }

// Do runs fn inside a transaction on the unprivileged runtime role with the
// verified scope published as transaction-local settings. Scope values reset
// automatically on commit/rollback.
func (p *Pool) Do(ctx context.Context, scope Scope, fn func(Executor) error) error {
	tx, err := p.inner.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if p.runtimeRole != "" {
		// Role name is validated against roleNameRe at Connect, so interpolation
		// is safe; SET does not accept bind parameters.
		if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+p.runtimeRole); err != nil {
			return fmt.Errorf("set runtime role: %w", err)
		}
	}

	platform := ""
	if scope.Platform {
		platform = "1"
	}
	actorID := ""
	if scope.ActorID != uuid.Nil {
		actorID = scope.ActorID.String()
	}
	tenantID := ""
	if scope.TenantID != uuid.Nil {
		tenantID = scope.TenantID.String()
	}
	if _, err := tx.Exec(ctx, `SELECT
			set_config('app.platform', $1, true),
			set_config('app.actor_id', $2, true),
			set_config('app.actor_email', $3, true),
			set_config('app.tenant_id', $4, true)`,
		platform, actorID, scope.ActorEmail, tenantID); err != nil {
		return fmt.Errorf("set scope: %w", err)
	}

	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

// WithTenant is a convenience wrapper for tenant-scoped transactions.
func (p *Pool) WithTenant(ctx context.Context, tenantID uuid.UUID, fn func(Executor) error) error {
	if tenantID == uuid.Nil {
		return fmt.Errorf("tenant scope is required")
	}
	return p.Do(ctx, Scope{TenantID: tenantID}, fn)
}

// MapError translates driver errors into typed application errors.
// Unknown failures stay internal so infrastructure details never reach clients.
// A nil error maps to nil so callers can pass Exec/Query results unconditionally.
func MapError(err error, notFound string) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return apperror.New(apperror.CodeNotFound, notFound)
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505":
			return apperror.New(apperror.CodeConflict, "record already exists")
		case "23503":
			return apperror.New(apperror.CodeValidation, "referenced record does not exist")
		case "23514":
			return apperror.New(apperror.CodeValidation, "value violates a server constraint")
		case "42501":
			return apperror.New(apperror.CodeDenied, "access denied")
		}
	}
	return apperror.New(apperror.CodeInternal, "database operation failed")
}
