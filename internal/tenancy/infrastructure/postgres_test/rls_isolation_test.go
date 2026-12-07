//go:build integration

package postgres_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const appTestRole = "dexotic_app"

// ensureAppRole creates a NOLOGIN, non-superuser, non-bypassrls role and grants DML on
// public tables so RLS is actually enforced (table owners bypass RLS in PostgreSQL).
func ensureAppRole(ctx context.Context, pool *pgxpool.Pool, t *testing.T) {
	t.Helper()
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname=$1)`, appTestRole).Scan(&exists); err != nil {
		t.Fatalf("check role: %v", err)
	}
	if !exists {
		if _, err := pool.Exec(ctx, `CREATE ROLE `+appTestRole+` NOLOGIN NOSUPERUSER NOBYPASSRLS`); err != nil {
			t.Fatalf("create role: %v", err)
		}
	}
	for _, stmt := range []string{
		`GRANT USAGE ON SCHEMA public TO ` + appTestRole,
		`GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO ` + appTestRole,
	} {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			t.Fatalf("grant: %v", err)
		}
	}
}

// TestRLSTenantIsolation proves that a non-owner runtime role sees only its own tenant's
// rows when app.tenant_id is set, sees nothing when it is unset, and cannot write into
// another tenant.
func TestRLSTenantIsolation(t *testing.T) {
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
	ensureAppRole(ctx, pool, t)

	suffix := uuid.NewString()[:8]
	tenantA, tenantB := uuid.New(), uuid.New()
	slugA, slugB := "rls-a-"+suffix, "rls-b-"+suffix
	for id, slug := range map[uuid.UUID]string{tenantA: slugA, tenantB: slugB} {
		if _, err := pool.Exec(ctx, `INSERT INTO tenants(id,slug,name) VALUES ($1,$2,$3)`, id, slug, "RLS "+slug); err != nil {
			t.Fatalf("insert tenant: %v", err)
		}
	}
	branchA, branchB := uuid.New(), uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO branches(id,tenant_id,code,name) VALUES ($1,$2,$3,$4)`, branchA, tenantA, "A1", "Branch A"); err != nil {
		t.Fatalf("insert branch A: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO branches(id,tenant_id,code,name) VALUES ($1,$2,$3,$4)`, branchB, tenantB, "B1", "Branch B"); err != nil {
		t.Fatalf("insert branch B: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM branches WHERE tenant_id IN ($1,$2)`, tenantA, tenantB)
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id IN ($1,$2)`, tenantA, tenantB)
	})

	// Tenant A context: only A's branch is visible, even though both rows exist.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE `+appTestRole); err != nil {
		tx.Rollback(ctx)
		t.Fatalf("set role: %v", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenantA.String()); err != nil {
		tx.Rollback(ctx)
		t.Fatalf("set tenant: %v", err)
	}
	rows, err := tx.Query(ctx, `SELECT code FROM branches WHERE tenant_id IN ($1,$2) ORDER BY code`, tenantA, tenantB)
	if err != nil {
		tx.Rollback(ctx)
		t.Fatalf("query as app role: %v", err)
	}
	var codes []string
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			rows.Close()
			tx.Rollback(ctx)
			t.Fatalf("scan: %v", err)
		}
		codes = append(codes, code)
	}
	rows.Close()
	if err := tx.Rollback(ctx); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if len(codes) != 1 || codes[0] != "A1" {
		t.Fatalf("tenant A should see only A1, got %v", codes)
	}

	// No tenant context: deny-by-default must win.
	tx2, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin 2: %v", err)
	}
	if _, err := tx2.Exec(ctx, `SET LOCAL ROLE `+appTestRole); err != nil {
		tx2.Rollback(ctx)
		t.Fatalf("set role 2: %v", err)
	}
	var visible int
	if err := tx2.QueryRow(ctx, `SELECT count(*) FROM branches WHERE tenant_id IN ($1,$2)`, tenantA, tenantB).Scan(&visible); err != nil {
		tx2.Rollback(ctx)
		t.Fatalf("count without tenant: %v", err)
	}
	if err := tx2.Rollback(ctx); err != nil {
		t.Fatalf("rollback 2: %v", err)
	}
	if visible != 0 {
		t.Fatalf("without app.tenant_id expected 0 rows, got %d", visible)
	}

	// WITH CHECK: writing into another tenant from tenant A context must be rejected.
	tx3, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin 3: %v", err)
	}
	if _, err := tx3.Exec(ctx, `SET LOCAL ROLE `+appTestRole); err != nil {
		tx3.Rollback(ctx)
		t.Fatalf("set role 3: %v", err)
	}
	if _, err := tx3.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenantA.String()); err != nil {
		tx3.Rollback(ctx)
		t.Fatalf("set tenant 3: %v", err)
	}
	_, err = tx3.Exec(ctx, `INSERT INTO branches(id,tenant_id,code,name) VALUES ($1,$2,$3,$4)`, uuid.New(), tenantB, "B2", "Cross tenant")
	if err == nil {
		tx3.Rollback(ctx)
		t.Fatalf("expected cross-tenant insert to be rejected by WITH CHECK")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "row-level security") && !strings.Contains(strings.ToLower(err.Error()), "policy") {
		tx3.Rollback(ctx)
		t.Fatalf("expected RLS policy violation, got: %v", err)
	}
	if err := tx3.Rollback(ctx); err != nil {
		t.Fatalf("rollback 3: %v", err)
	}
}
