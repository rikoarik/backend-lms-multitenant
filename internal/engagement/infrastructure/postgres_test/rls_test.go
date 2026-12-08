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

// TestEngagementRLSTenantIsolation proves every WP06 table is isolated by
// tenant, that cross-tenant writes are rejected, that an empty scope reads
// nothing, and that the public certificate verification function only answers
// for an exact token.
func TestEngagementRLSTenantIsolation(t *testing.T) {
	ctx := context.Background()
	dsn := os.Getenv("LMS_TEST_DATABASE_URL")
	if dsn == "" {
		dsn = "postgres:///dexotic_lms_test?host=/tmp&sslmode=disable"
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		if os.Getenv("LMS_TEST_DATABASE_URL") != "" {
			t.Fatalf("invalid configured test database: %v", err)
		}
		t.Skipf("pg pool: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		if os.Getenv("LMS_TEST_DATABASE_URL") != "" {
			t.Fatalf("configured test database unavailable: %v", err)
		}
		t.Skipf("pg ping: %v", err)
	}
	ensureAppRole(ctx, pool, t)

	suffix := uuid.NewString()[:8]
	tenantA := createTenant(t, ctx, pool, "engage-a-"+suffix)
	tenantB := createTenant(t, ctx, pool, "engage-b-"+suffix)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id IN ($1,$2)`, tenantA, tenantB)
	})

	mustExec := func(stmt string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, stmt, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	// Tenant B holds a full engagement graph across all seven tables.
	learnerB := uuid.New()
	mustExec(`INSERT INTO users(id,email,display_name,password_hash,email_verified) VALUES ($1,$2,'B Learner','x',true)`,
		learnerB, "engage-b-"+suffix+"@example.com")
	announcementB := uuid.New()
	mustExec(`INSERT INTO announcements(id,tenant_id,subject,body,audience,status)
		VALUES ($1,$2,'B notice','B body','all_members','published')`, announcementB, tenantB)
	mustExec(`INSERT INTO announcement_recipients(tenant_id,announcement_id,user_id) VALUES ($1,$2,$3)`,
		tenantB, announcementB, learnerB)
	mustExec(`INSERT INTO notifications(id,tenant_id,user_id,category,title,body,dedup_key)
		VALUES ($1,$2,$3,'announcement','B notice','B body','announcement:b')`, uuid.New(), tenantB, learnerB)
	mustExec(`INSERT INTO notification_preferences(tenant_id,user_id,category,in_app,email) VALUES ($1,$2,'announcement',true,true)`,
		tenantB, learnerB)
	templateB := uuid.New()
	mustExec(`INSERT INTO certificate_templates(id,tenant_id,name,issuer) VALUES ($1,$2,'B template','B School')`,
		templateB, tenantB)
	tokenB := "VERIFY-B-" + suffix
	mustExec(`INSERT INTO certificates(id,tenant_id,template_id,learner_user_id,offering_id,course_id,course_title,learner_name,issuer,verification_token)
		VALUES ($1,$2,$3,$4,$5,$6,'B course','B Learner','B School',$7)`,
		uuid.New(), tenantB, templateB, learnerB, uuid.New(), uuid.New(), tokenB)
	mustExec(`INSERT INTO report_exports(id,tenant_id,definition_id,definition_label,format,state)
		VALUES ($1,$2,'rep_completion','Course completion','csv','queued')`, uuid.New(), tenantB)

	// Tenant A scope must see zero rows in every WP06 table.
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
		{"announcements", `SELECT count(*) FROM announcements`},
		{"announcement_recipients", `SELECT count(*) FROM announcement_recipients`},
		{"notifications", `SELECT count(*) FROM notifications`},
		{"notification_preferences", `SELECT count(*) FROM notification_preferences`},
		{"certificate_templates", `SELECT count(*) FROM certificate_templates`},
		{"certificates", `SELECT count(*) FROM certificates`},
		{"report_exports", `SELECT count(*) FROM report_exports`},
	} {
		var n int
		if err := tx.QueryRow(ctx, probe.query).Scan(&n); err != nil {
			t.Fatalf("%s read: %v", probe.name, err)
		}
		if n != 0 {
			t.Fatalf("%s leaked %d cross-tenant rows, want 0", probe.name, n)
		}
	}
	// Cross-tenant write into announcements is rejected by WITH CHECK.
	if _, err := tx.Exec(ctx, `SAVEPOINT cross_probe`); err != nil {
		t.Fatalf("savepoint: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO announcements(id,tenant_id,subject,body,audience)
		VALUES ($1,$2,'x','y','all_members')`, uuid.New(), tenantB); err == nil {
		t.Fatal("cross-tenant announcement insert should be rejected by WITH CHECK")
	}
	if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT cross_probe`); err != nil {
		t.Fatalf("rollback to savepoint: %v", err)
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
		{"announcements", `SELECT count(*) FROM announcements`, 1},
		{"notifications", `SELECT count(*) FROM notifications`, 1},
		{"notification_preferences", `SELECT count(*) FROM notification_preferences`, 1},
		{"certificate_templates", `SELECT count(*) FROM certificate_templates`, 1},
		{"certificates", `SELECT count(*) FROM certificates`, 1},
		{"report_exports", `SELECT count(*) FROM report_exports`, 1},
	} {
		var n int
		if err := tx2.QueryRow(ctx, probe.query).Scan(&n); err != nil {
			t.Fatalf("%s read: %v", probe.name, err)
		}
		if n != probe.want {
			t.Fatalf("%s count=%d want %d", probe.name, n, probe.want)
		}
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
	var emptyAnnouncements int
	if err := tx3.QueryRow(ctx, `SELECT count(*) FROM announcements`).Scan(&emptyAnnouncements); err != nil {
		t.Fatalf("empty read: %v", err)
	}
	if emptyAnnouncements != 0 {
		t.Fatalf("empty scope returned %d announcements, want 0", emptyAnnouncements)
	}
	_ = tx3.Rollback(ctx)

	// Public verification answers only for the exact token, and the anonymous
	// path never needs a tenant scope.
	tx4, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin 4: %v", err)
	}
	defer func() { _ = tx4.Rollback(ctx) }()
	if _, err := tx4.Exec(ctx, `SET LOCAL ROLE `+appTestRole); err != nil {
		t.Fatalf("set role 4: %v", err)
	}
	var state string
	if err := tx4.QueryRow(ctx, `SELECT state FROM certificate_verify($1)`, tokenB).Scan(&state); err != nil {
		t.Fatalf("verify exact token: %v", err)
	}
	if state != "valid" {
		t.Fatalf("verified state=%q want valid", state)
	}
	var unknown int
	if err := tx4.QueryRow(ctx, `SELECT count(*) FROM certificate_verify($1)`, "VERIFY-UNKNOWN-"+suffix).Scan(&unknown); err != nil {
		t.Fatalf("verify unknown token: %v", err)
	}
	if unknown != 0 {
		t.Fatalf("unknown token returned %d rows, want 0", unknown)
	}
	_ = tx4.Rollback(ctx)
}
