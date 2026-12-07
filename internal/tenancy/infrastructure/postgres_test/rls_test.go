//go:build integration

package postgres_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestRLSDenyByDefault proves deny-by-default for a real non-owner runtime role.
// The previous version of this test connected as the database owner, which bypasses
// RLS entirely and could pass only while the table happened to be empty — a false
// positive. This version sets ROLE to the NOLOGIN app test role first.
func TestRLSDenyByDefault(t *testing.T) {
	ctx := context.Background()
	dsn := "postgres:///dexotic_lms_test?host=/tmp&sslmode=disable"
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skipf("pg pool: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("pg ping: %v", err)
	}
	ensureAppRole(ctx, pool, t)

	suffix := uuid.NewString()[:8]
	tenantID := uuid.New()
	slug := "deny-" + suffix
	if _, err := pool.Exec(ctx, `INSERT INTO tenants(id,slug,name) VALUES ($1,$2,$3)`, tenantID, slug, "Deny"); err != nil {
		t.Fatalf("insert tenant: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO branches(id,tenant_id,code,name) VALUES ($1,$2,$3,$4)`, uuid.New(), tenantID, "D1", "Deny Branch"); err != nil {
		t.Fatalf("insert branch: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM branches WHERE tenant_id=$1`, tenantID)
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id=$1`, tenantID)
	})

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE `+appTestRole); err != nil {
		tx.Rollback(ctx)
		t.Fatalf("set role: %v", err)
	}
	var tenants, branches int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM tenants`).Scan(&tenants); err != nil {
		tx.Rollback(ctx)
		t.Fatalf("count tenants: %v", err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM branches`).Scan(&branches); err != nil {
		tx.Rollback(ctx)
		t.Fatalf("count branches: %v", err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if tenants != 0 {
		t.Fatalf("without app.tenant_id expected 0 visible tenants for app role, got %d", tenants)
	}
	if branches != 0 {
		t.Fatalf("without app.tenant_id expected 0 visible branches for app role, got %d", branches)
	}
}

func TestTenantSlugUnique(t *testing.T) {
	ctx := context.Background()
	dsn := "postgres:///dexotic_lms_test?host=/tmp&sslmode=disable"
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skipf("pool: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("ping: %v", err)
	}
	// Clean slate for this test tenant slug
	slug := "test-unique-" + uuid.NewString()[:8]
	_, err = pool.Exec(ctx, `INSERT INTO tenants(id, slug, name) VALUES (gen_random_uuid(), $1, $2)`, slug, "Test")
	if err != nil {
		t.Fatalf("first insert: %v", err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO tenants(id, slug, name) VALUES (gen_random_uuid(), $1, $2)`, slug, "Duplicate")
	if err == nil {
		t.Fatalf("expected duplicate slug to fail unique constraint, but it succeeded")
	}
	// Cleanup
	_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE slug = $1`, slug)
}
