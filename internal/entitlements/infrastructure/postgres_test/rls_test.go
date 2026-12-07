//go:build integration

package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const appTestRole = "dexotic_app"

// ensureAppRole creates the NOLOGIN application role used by the API and grants
// DML so RLS is actually enforced (table owners bypass RLS in PostgreSQL).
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

func createTenant(t *testing.T, ctx context.Context, pool *pgxpool.Pool, slug string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO tenants(id,slug,name) VALUES ($1,$2,$3)`, id, slug, slug); err != nil {
		t.Fatalf("create tenant %s: %v", slug, err)
	}
	return id
}

// TestEntitlementRLSTenantIsolation proves that tenant branding/modules are
// invisible outside their tenant context and not writable across tenants, while
// the catalog is readable by any authenticated actor and published plans are
// visible without exposing drafts.
func TestEntitlementRLSTenantIsolation(t *testing.T) {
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
	tenantA := createTenant(t, ctx, pool, "ent-a-"+suffix)
	tenantB := createTenant(t, ctx, pool, "ent-b-"+suffix)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id IN ($1,$2)`, tenantA, tenantB)
	})

	moduleKey := "rls-mod-" + suffix
	publishedPlan := "rls-pub-" + suffix
	draftPlan := "rls-draft-" + suffix
	if _, err := pool.Exec(ctx,
		`INSERT INTO module_definitions(key,name,category,status) VALUES ($1,$2,'test','available')`,
		moduleKey, "RLS module"); err != nil {
		t.Fatalf("insert module: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM module_definitions WHERE key=$1`, moduleKey)
	})
	for _, brand := range []struct {
		tenant uuid.UUID
		accent string
	}{{tenantA, "#1767c5"}, {tenantB, "#c51767"}} {
		if _, err := pool.Exec(ctx,
			`INSERT INTO tenant_branding(tenant_id,accent,on_accent,product_name) VALUES ($1,$2,'#ffffff','Tenant')`,
			brand.tenant, brand.accent); err != nil {
			t.Fatalf("insert branding: %v", err)
		}
		if _, err := pool.Exec(ctx,
			`INSERT INTO tenant_modules(tenant_id,module_key,state,source) VALUES ($1,$2,'enabled','addon')`,
			brand.tenant, moduleKey); err != nil {
			t.Fatalf("insert tenant module: %v", err)
		}
	}

	// Published + draft snapshots to prove the authenticated catalog read is
	// limited to published versions.
	for _, plan := range []struct {
		key     string
		version int
		status  string
	}{{publishedPlan, 1, "published"}, {draftPlan, 1, "draft"}} {
		id := uuid.New()
		// Child rows must exist before the version freezes, so create it as a
		// draft and publish it with a single update afterwards.
		if _, err := pool.Exec(ctx,
			`INSERT INTO plan_versions(id,plan_key,plan_name,version,status,currency,effective_at)
			 VALUES ($1,$2,'RLS plan',$3,'draft','IDR',now())`,
			id, plan.key, plan.version); err != nil {
			t.Fatalf("insert plan: %v", err)
		}
		if _, err := pool.Exec(ctx,
			`INSERT INTO plan_version_modules(plan_version_id,module_key) VALUES ($1,$2)`, id, moduleKey); err != nil {
			t.Fatalf("insert plan module: %v", err)
		}
		if plan.status == "published" {
			if _, err := pool.Exec(ctx,
				`UPDATE plan_versions SET status='published', published_at=now() WHERE id=$1`, id); err != nil {
				t.Fatalf("publish plan: %v", err)
			}
		}
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE `+appTestRole); err != nil {
		t.Fatalf("set role: %v", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.actor_id', $1, true)`, uuid.NewString()); err != nil {
		t.Fatalf("set actor: %v", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenantA.String()); err != nil {
		t.Fatalf("set tenant: %v", err)
	}

	var brandTenant uuid.UUID
	var brandCount int
	if err := tx.QueryRow(ctx, `SELECT tenant_id, count(*) OVER () FROM tenant_branding`).Scan(&brandTenant, &brandCount); err != nil {
		t.Fatalf("tenant branding read: %v", err)
	}
	if brandCount != 1 || brandTenant != tenantA {
		t.Fatalf("branding isolation failed: count=%d tenant=%s want %s", brandCount, brandTenant, tenantA)
	}
	var moduleCount int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM tenant_modules`).Scan(&moduleCount); err != nil {
		t.Fatalf("tenant modules read: %v", err)
	}
	if moduleCount != 1 {
		t.Fatalf("tenant module isolation failed: count=%d want 1", moduleCount)
	}
	// A rejected WITH CHECK aborts the transaction, so probe inside a savepoint
	// and roll back to it to keep the rest of the assertions runnable.
	if _, err := tx.Exec(ctx, `SAVEPOINT cross_probe`); err != nil {
		t.Fatalf("savepoint: %v", err)
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO tenant_branding(tenant_id,accent,on_accent,product_name) VALUES ($1,'#000000','#ffffff','Cross')`,
		tenantB); err == nil {
		t.Fatal("cross-tenant branding insert should be rejected by WITH CHECK")
	}
	if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT cross_probe`); err != nil {
		t.Fatalf("rollback to savepoint: %v", err)
	}

	// Catalog: authenticated actors read modules and only published plans.
	var catalogCount int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM module_definitions WHERE key=$1`, moduleKey).Scan(&catalogCount); err != nil {
		t.Fatalf("catalog read: %v", err)
	}
	if catalogCount != 1 {
		t.Fatalf("authenticated catalog read failed: count=%d want 1", catalogCount)
	}
	var visiblePublished, visibleDraft int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FILTER (WHERE status='published'), count(*) FILTER (WHERE status='draft')
		 FROM plan_versions WHERE plan_key IN ($1,$2)`, publishedPlan, draftPlan).Scan(&visiblePublished, &visibleDraft); err != nil {
		t.Fatalf("plan read: %v", err)
	}
	if visiblePublished != 1 || visibleDraft != 0 {
		t.Fatalf("plan visibility failed: published=%d draft=%d want 1/0", visiblePublished, visibleDraft)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatalf("rollback: %v", err)
	}

	// No tenant context: tenant rows are invisible.
	tx2, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin 2: %v", err)
	}
	defer func() { _ = tx2.Rollback(ctx) }()
	if _, err := tx2.Exec(ctx, `SET LOCAL ROLE `+appTestRole); err != nil {
		t.Fatalf("set role 2: %v", err)
	}
	if _, err := tx2.Exec(ctx, `SELECT set_config('app.actor_id', $1, true)`, uuid.NewString()); err != nil {
		t.Fatalf("set actor 2: %v", err)
	}
	var noTenantCount int
	if err := tx2.QueryRow(ctx, `SELECT count(*) FROM tenant_branding`).Scan(&noTenantCount); err != nil {
		t.Fatalf("unset tenant read: %v", err)
	}
	if noTenantCount != 0 {
		t.Fatalf("unset tenant context returned %d branding rows, want 0", noTenantCount)
	}

	// No actor: catalog reads are closed too.
	tx3, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin 3: %v", err)
	}
	defer func() { _ = tx3.Rollback(ctx) }()
	if _, err := tx3.Exec(ctx, `SET LOCAL ROLE `+appTestRole); err != nil {
		t.Fatalf("set role 3: %v", err)
	}
	var unauthenticatedCount int
	if err := tx3.QueryRow(ctx, `SELECT count(*) FROM module_definitions`).Scan(&unauthenticatedCount); err != nil {
		t.Fatalf("unauthenticated catalog read: %v", err)
	}
	if unauthenticatedCount != 0 {
		t.Fatalf("unauthenticated catalog returned %d rows, want 0", unauthenticatedCount)
	}

	_ = time.Now()
}
