// Package db wraps pgx pooling with tenant-safe helpers.
// Runtime role must not be owner/BYPASSRLS; RLS policies enforce isolation.
// Every tenant-scoped transaction sets app.tenant_id transaction-locally and
// fails closed when scope is absent.
package db

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Pool is a thin wrapper carrying connection defaults.
type Pool struct {
	inner *pgxpool.Pool
}

// Connect opens a pool. databaseURL comes from typed config/secret store only.
func Connect(ctx context.Context, databaseURL string) (*Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.MaxConns = 10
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
	return &Pool{inner: pool}, nil
}

// Close releases the pool.
func (p *Pool) Close() {
	if p != nil && p.inner != nil {
		p.inner.Close()
	}
}

// Inner exposes the raw pool for migrations/health only. Domain code must use
// transaction helpers below, never raw queries without tenant scope.
func (p *Pool) Inner() *pgxpool.Pool { return p.inner }

// WithTenant runs fn inside a transaction with app.tenant_id set locally.
// It fails closed when tenantID is nil and always resets on rollback/commit
// via transaction-local SET LOCAL.
func (p *Pool) WithTenant(ctx context.Context, tenantID uuid.UUID, fn func(tx pgx.Tx) error) error {
	if tenantID == uuid.Nil {
		return fmt.Errorf("tenant scope is required")
	}
	tx, err := p.inner.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()
	if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id', $1, true)", tenantID.String()); err != nil {
		return fmt.Errorf("set tenant context: %w", err)
	}
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

// ClearTenant resets app.tenant_id for a pooled connection. Pool connections
// are reused across tenants, so every checkout must set or clear scope.
func ClearTenant(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, "RESET app.tenant_id")
	return err
}
