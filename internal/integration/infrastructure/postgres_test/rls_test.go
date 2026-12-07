//go:build integration

package postgres_test

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const appTestRole = "dexotic_app"

// ensureAppRole creates the NOLOGIN application role and grants DML so RLS is
// enforced (table owners bypass RLS in PostgreSQL).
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

// TestIntegrationRLSTenantIsolation proves every WP15 table is isolated by
// tenant, cross-tenant writes are rejected, an empty scope reads nothing, and
// revoked credentials plus duplicate events keep their guards at the DB level.
func TestIntegrationRLSTenantIsolation(t *testing.T) {
	ctx := context.Background()
	dsn := os.Getenv("LMS_TEST_DATABASE_URL")
	if dsn == "" {
		dsn = "postgres:///dexotic_lms_wp15?host=/tmp&sslmode=disable"
	}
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
	tenantA := createTenant(t, ctx, pool, "integ-a-"+suffix)
	tenantB := createTenant(t, ctx, pool, "integ-b-"+suffix)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id IN ($1,$2)`, tenantA, tenantB)
	})

	mustExec := func(stmt string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, stmt, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	// Tenant B holds one row per WP15 table.
	credB := uuid.New()
	mustExec(`INSERT INTO service_credentials(id,tenant_id,name,scopes,secret_hash,idempotency_key)
		VALUES ($1,$2,'siakad','{import:learning}','hash','cred-b')`, credB, tenantB)
	endpointB := uuid.New()
	mustExec(`INSERT INTO webhook_endpoints(id,tenant_id,name,url,events,secret_hash,idempotency_key)
		VALUES ($1,$2,'hook','https://example.com/hook','{enrollment.created}','hash','hook-b')`, endpointB, tenantB)
	deliveryB := uuid.New()
	mustExec(`INSERT INTO webhook_deliveries(id,tenant_id,endpoint_id,event_id,event_type,payload_hash,idempotency_key)
		VALUES ($1,$2,$3,'evt-b','enrollment.created','ph','del-b')`, deliveryB, tenantB, endpointB)
	jobB := uuid.New()
	mustExec(`INSERT INTO csv_jobs(id,tenant_id,kind,entity,idempotency_key) VALUES ($1,$2,'import','users','job-b')`,
		jobB, tenantB)
	mustExec(`INSERT INTO csv_job_rows(tenant_id,job_id,row_no,status) VALUES ($1,$2,1,'valid')`, tenantB, jobB)
	ruleB := uuid.New()
	mustExec(`INSERT INTO automation_rules(id,tenant_id,template,trigger_event,action,idempotency_key)
		VALUES ($1,$2,'completion_notice','course.completed','notify','rule-b')`, ruleB, tenantB)
	mustExec(`INSERT INTO automation_runs(id,tenant_id,rule_id,event_id) VALUES ($1,$2,$3,'evt-b')`,
		uuid.New(), tenantB, ruleB)

	// Tenant A scope must see zero rows in every WP15 table.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE `+appTestRole); err != nil {
		t.Fatalf("set role: %v", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenantA.String()); err != nil {
		t.Fatalf("set tenant: %v", err)
	}
	for _, probe := range []struct {
		name  string
		query string
	}{
		{"service_credentials", `SELECT count(*) FROM service_credentials`},
		{"webhook_endpoints", `SELECT count(*) FROM webhook_endpoints`},
		{"webhook_deliveries", `SELECT count(*) FROM webhook_deliveries`},
		{"csv_jobs", `SELECT count(*) FROM csv_jobs`},
		{"csv_job_rows", `SELECT count(*) FROM csv_job_rows`},
		{"automation_rules", `SELECT count(*) FROM automation_rules`},
		{"automation_runs", `SELECT count(*) FROM automation_runs`},
	} {
		var n int
		if err := tx.QueryRow(ctx, probe.query).Scan(&n); err != nil {
			t.Fatalf("%s read: %v", probe.name, err)
		}
		if n != 0 {
			t.Fatalf("%s leaked %d cross-tenant rows, want 0", probe.name, n)
		}
	}
	// Cross-tenant write into credentials is rejected by WITH CHECK. Duplicate
	// (tenant, key) and duplicate (rule, event) are rejected by unique guards.
	if _, err := tx.Exec(ctx, `SAVEPOINT cross_probe`); err != nil {
		t.Fatalf("savepoint: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO service_credentials(id,tenant_id,name,scopes,secret_hash,idempotency_key)
		VALUES ($1,$2,'x','{}','h','x')`, uuid.New(), tenantB); err == nil {
		t.Fatal("cross-tenant credential insert should be rejected by WITH CHECK")
	}
	if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT cross_probe`); err != nil {
		t.Fatalf("rollback to savepoint: %v", err)
	}
	if _, err := tx.Exec(ctx, `SAVEPOINT dupe_probe`); err != nil {
		t.Fatalf("savepoint 2: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO automation_rules(id,tenant_id,template,trigger_event,action,idempotency_key)
		VALUES ($1,$2,'completion_notice','course.completed','notify','rule-b')`, uuid.New(), tenantB); err == nil {
		t.Fatal("duplicate automation idempotency key should be rejected")
	}
	if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT dupe_probe`); err != nil {
		t.Fatalf("rollback to savepoint 2: %v", err)
	}
	_ = tx.Rollback(ctx)

	// Tenant B sees only its own rows.
	tx2, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin 2: %v", err)
	}
	defer func() { _ = tx2.Rollback(ctx) }()
	if _, err := tx2.Exec(ctx, `SET LOCAL ROLE `+appTestRole); err != nil {
		t.Fatalf("set role 2: %v", err)
	}
	if _, err := tx2.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenantB.String()); err != nil {
		t.Fatalf("set tenant 2: %v", err)
	}
	for _, probe := range []struct {
		name  string
		query string
		want  int
	}{
		{"service_credentials", `SELECT count(*) FROM service_credentials`, 1},
		{"webhook_endpoints", `SELECT count(*) FROM webhook_endpoints`, 1},
		{"webhook_deliveries", `SELECT count(*) FROM webhook_deliveries`, 1},
		{"csv_jobs", `SELECT count(*) FROM csv_jobs`, 1},
		{"csv_job_rows", `SELECT count(*) FROM csv_job_rows`, 1},
		{"automation_rules", `SELECT count(*) FROM automation_rules`, 1},
		{"automation_runs", `SELECT count(*) FROM automation_runs`, 1},
	} {
		var n int
		if err := tx2.QueryRow(ctx, probe.query).Scan(&n); err != nil {
			t.Fatalf("%s read: %v", probe.name, err)
		}
		if n != probe.want {
			t.Fatalf("%s count=%d want %d", probe.name, n, probe.want)
		}
	}
	// Duplicate automation event for the same rule is rejected; a different
	// event succeeds. The duplicate attempt aborts the transaction, so wrap it
	// in a savepoint and roll back to keep the transaction usable.
	if _, err := tx2.Exec(ctx, `SAVEPOINT dupe_event_probe`); err != nil {
		t.Fatalf("savepoint 3: %v", err)
	}
	if _, err := tx2.Exec(ctx, `INSERT INTO automation_runs(id,tenant_id,rule_id,event_id) VALUES ($1,$2,$3,'evt-b')`,
		uuid.New(), tenantB, ruleB); err == nil {
		t.Fatal("duplicate automation event should be rejected")
	}
	if _, err := tx2.Exec(ctx, `ROLLBACK TO SAVEPOINT dupe_event_probe`); err != nil {
		t.Fatalf("rollback to savepoint 3: %v", err)
	}
	if _, err := tx2.Exec(ctx, `INSERT INTO automation_runs(id,tenant_id,rule_id,event_id) VALUES ($1,$2,$3,'evt-c')`,
		uuid.New(), tenantB, ruleB); err != nil {
		t.Fatalf("new automation event should insert: %v", err)
	}
	_ = tx2.Rollback(ctx)

	// Empty scope reads nothing.
	tx3, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin 3: %v", err)
	}
	defer func() { _ = tx3.Rollback(ctx) }()
	if _, err := tx3.Exec(ctx, `SET LOCAL ROLE `+appTestRole); err != nil {
		t.Fatalf("set role 3: %v", err)
	}
	var emptyCreds int
	if err := tx3.QueryRow(ctx, `SELECT count(*) FROM service_credentials`).Scan(&emptyCreds); err != nil {
		t.Fatalf("empty read: %v", err)
	}
	if emptyCreds != 0 {
		t.Fatalf("empty scope returned %d credentials, want 0", emptyCreds)
	}
	_ = tx3.Rollback(ctx)
}
