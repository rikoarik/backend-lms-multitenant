//go:build integration

package postgres_test

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const appTestRole = "dexotic_app"

func dsn() string {
	if v := os.Getenv("LMS_TEST_DATABASE_URL"); v != "" {
		return v
	}
	return "postgres:///dexotic_lms_test?host=/tmp&sslmode=disable"
}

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
	// Test packages run concurrently, so another package may be granting at the
	// same moment. Use one dedicated connection so the advisory lock is acquired
	// and released by the same session, then grant under it.
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire conn: %v", err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock(918273645)`); err != nil {
		t.Fatalf("advisory lock: %v", err)
	}
	defer func() { _, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock(918273645)`) }()
	// Mirror the production grant contract: DML on base tables, SELECT only on
	// the read-only projections (default privileges also cover views).
	grants := `DO $$
DECLARE r record;
BEGIN
  FOR r IN SELECT c.oid::regclass AS rel FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p') LOOP
    EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON %s TO ` + appTestRole + `', r.rel);
  END LOOP;
  FOR r IN SELECT c.oid::regclass AS rel FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'public' AND c.relkind IN ('v', 'm') LOOP
    EXECUTE format('REVOKE INSERT, UPDATE, DELETE ON %s FROM ` + appTestRole + `', r.rel);
    EXECUTE format('GRANT SELECT ON %s TO ` + appTestRole + `', r.rel);
  END LOOP;
END $$`
	if _, err := conn.Exec(ctx, `GRANT USAGE ON SCHEMA public TO `+appTestRole); err != nil {
		t.Fatalf("grant schema: %v", err)
	}
	if _, err := conn.Exec(ctx, grants); err != nil {
		t.Fatalf("grant tables: %v", err)
	}
}

func createTenant(t *testing.T, ctx context.Context, pool *pgxpool.Pool, slug string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO tenants(id,slug,name,preset) VALUES ($1,$2,$3,'community')`, id, slug, slug); err != nil {
		t.Fatalf("create tenant %s: %v", slug, err)
	}
	return id
}

// TestCommunityRLSTenantIsolation proves the WP11 community tables and the
// community_member_roles projection are tenant-isolated and that cross-tenant
// writes are rejected by WITH CHECK.
func TestCommunityRLSTenantIsolation(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn())
	if err != nil {
		t.Skipf("pg pool: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("pg ping: %v", err)
	}
	ensureAppRole(ctx, pool, t)

	suffix := uuid.NewString()[:8]
	tenantA := createTenant(t, ctx, pool, "com-a-"+suffix)
	tenantB := createTenant(t, ctx, pool, "com-b-"+suffix)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id IN ($1,$2)`, tenantA, tenantB)
	})

	mustExec := func(stmt string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, stmt, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	memberB := uuid.New()
	guardianB := uuid.New()
	mustExec(`INSERT INTO users(id,email,display_name,password_hash,email_verified) VALUES
		($1,$2,'B Member','x',true), ($3,$4,'B Guardian','x',true)`,
		memberB, "com-member-"+suffix+"@example.com", guardianB, "com-guardian-"+suffix+"@example.com")
	mustExec(`INSERT INTO memberships(id,tenant_id,user_id,role,status) VALUES ($1,$2,$3,'learner','active')`,
		uuid.New(), tenantB, memberB)

	mustExec(`INSERT INTO community_settings(tenant_id,leaderboard_opt_in_enabled,require_guardian_consent)
		VALUES ($1,false,true)`, tenantB)
	groupB := uuid.New()
	mustExec(`INSERT INTO community_groups(id,tenant_id,name,join_policy,visibility,state)
		VALUES ($1,$2,'Parents','request','members','active')`, groupB, tenantB)
	mustExec(`INSERT INTO community_group_members(tenant_id,group_id,user_id,role,state)
		VALUES ($1,$2,$3,'member','active')`, tenantB, groupB, memberB)
	postB := uuid.New()
	mustExec(`INSERT INTO community_posts(id,tenant_id,group_id,author_user_id,body,state)
		VALUES ($1,$2,$3,$4,'hello','visible')`, postB, tenantB, groupB, memberB)
	eventB := uuid.New()
	mustExec(`INSERT INTO community_events(id,tenant_id,group_id,title,starts_at,ends_at,state)
		VALUES ($1,$2,$3,'Meetup',now()+interval '1 day',now()+interval '2 day','scheduled')`,
		eventB, tenantB, groupB)
	mustExec(`INSERT INTO community_event_rsvps(tenant_id,event_id,user_id,state) VALUES ($1,$2,$3,'going')`,
		tenantB, eventB, memberB)
	reportB := uuid.New()
	mustExec(`INSERT INTO community_reports(id,tenant_id,target_type,target_id,reporter_user_id,reason_code,state)
		VALUES ($1,$2,'post',$3,$4,'spam','open')`, reportB, tenantB, postB, memberB)
	actionB := uuid.New()
	mustExec(`INSERT INTO community_moderation_actions(id,tenant_id,report_id,target_type,target_id,action,reason,actor_user_id)
		VALUES ($1,$2,$3,'post',$4,'hide','spam',$5)`, actionB, tenantB, reportB, postB, memberB)
	mustExec(`INSERT INTO community_consents(id,tenant_id,user_id,policy,granted,granted_by)
		VALUES ($1,$2,$3,'community_participation',true,$4)`, uuid.New(), tenantB, memberB, guardianB)
	mustExec(`INSERT INTO community_points(id,tenant_id,user_id,event_key,points,source)
		VALUES ($1,$2,$3,'lesson-1',10,'lesson')`, uuid.New(), tenantB, memberB)
	badgeB := uuid.New()
	mustExec(`INSERT INTO community_badges(id,tenant_id,key,name,threshold_points) VALUES ($1,$2,'starter','Starter',10)`,
		badgeB, tenantB)
	mustExec(`INSERT INTO community_user_badges(tenant_id,badge_id,user_id) VALUES ($1,$2,$3)`, tenantB, badgeB, memberB)
	mustExec(`INSERT INTO community_leaderboard_optins(tenant_id,user_id,opted_in) VALUES ($1,$2,false)`, tenantB, memberB)

	tables := []string{
		"community_settings", "community_groups", "community_group_members",
		"community_posts", "community_events", "community_event_rsvps",
		"community_reports", "community_moderation_actions", "community_consents",
		"community_points", "community_badges", "community_user_badges",
		"community_leaderboard_optins",
	}
	wantB := map[string]int{
		"community_settings": 1, "community_groups": 1, "community_group_members": 1,
		"community_posts": 1, "community_events": 1, "community_event_rsvps": 1,
		"community_reports": 1, "community_moderation_actions": 1, "community_consents": 1,
		"community_points": 1, "community_badges": 1, "community_user_badges": 1,
		"community_leaderboard_optins": 1,
	}

	scoped := func(t *testing.T, tenant uuid.UUID, fn func(tx pgx.Tx)) {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatalf("begin: %v", err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, `SET LOCAL ROLE `+appTestRole); err != nil {
			t.Fatalf("set role: %v", err)
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenant.String()); err != nil {
			t.Fatalf("set tenant: %v", err)
		}
		fn(tx)
	}

	scoped(t, tenantA, func(tx pgx.Tx) {
		for _, table := range tables {
			var n int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&n); err != nil {
				t.Fatalf("%s read: %v", table, err)
			}
			if n != 0 {
				t.Fatalf("%s leaked %d cross-tenant rows", table, n)
			}
		}
		var roles int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM community_member_roles`).Scan(&roles); err != nil {
			t.Fatalf("roles view: %v", err)
		}
		if roles != 0 {
			t.Fatalf("roles view leaked %d rows", roles)
		}

		if _, err := tx.Exec(ctx, `SAVEPOINT cross_probe`); err != nil {
			t.Fatalf("savepoint: %v", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO community_groups(id,tenant_id,name) VALUES ($1,$2,'Cross')`,
			uuid.New(), tenantB); err == nil {
			t.Fatal("cross-tenant group insert should be rejected by WITH CHECK")
		}
		if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT cross_probe`); err != nil {
			t.Fatalf("rollback to savepoint: %v", err)
		}
	})

	scoped(t, tenantB, func(tx pgx.Tx) {
		for _, table := range tables {
			var n int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&n); err != nil {
				t.Fatalf("%s read: %v", table, err)
			}
			if n != wantB[table] {
				t.Fatalf("%s count=%d want %d", table, n, wantB[table])
			}
		}
		var consent bool
		if err := tx.QueryRow(ctx, `SELECT granted FROM community_consents WHERE user_id = $1`, memberB).Scan(&consent); err != nil {
			t.Fatalf("consent read: %v", err)
		}
		if !consent {
			t.Fatal("consent row not granted")
		}
		var role string
		if err := tx.QueryRow(ctx, `SELECT role FROM community_member_roles WHERE user_id = $1`, memberB).Scan(&role); err != nil {
			t.Fatalf("roles read: %v", err)
		}
		if role != "learner" {
			t.Fatalf("role = %q, want learner", role)
		}
	})

	// Empty scope reads nothing.
	tx3, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin empty: %v", err)
	}
	defer func() { _ = tx3.Rollback(ctx) }()
	if _, err := tx3.Exec(ctx, `SET LOCAL ROLE `+appTestRole); err != nil {
		t.Fatalf("set role empty: %v", err)
	}
	var empty int
	if err := tx3.QueryRow(ctx, `SELECT count(*) FROM community_posts`).Scan(&empty); err != nil {
		t.Fatalf("empty read: %v", err)
	}
	if empty != 0 {
		t.Fatalf("empty scope returned %d rows, want 0", empty)
	}
	_ = tx3.Rollback(ctx)

	// Concurrent scopes must not leak the transaction-local tenant setting.
	type result struct {
		ok  bool
		err error
	}
	doneCh := make(chan result, 8)
	for i := 0; i < 8; i++ {
		tenant := tenantA
		want := 0
		if i%2 == 1 {
			tenant, want = tenantB, 1
		}
		go func(tenant uuid.UUID, want int) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				doneCh <- result{err: err}
				return
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if _, err := tx.Exec(ctx, `SET LOCAL ROLE `+appTestRole); err != nil {
				doneCh <- result{err: err}
				return
			}
			if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenant.String()); err != nil {
				doneCh <- result{err: err}
				return
			}
			var n int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM community_posts`).Scan(&n); err != nil {
				doneCh <- result{err: err}
				return
			}
			doneCh <- result{ok: n == want}
		}(tenant, want)
	}
	for i := 0; i < 8; i++ {
		res := <-doneCh
		if res.err != nil {
			t.Fatalf("concurrent scope: %v", res.err)
		}
		if !res.ok {
			t.Fatal("concurrent scope count mismatch")
		}
	}
}
