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

// dsn honors LMS_TEST_DATABASE_URL so the DoD can point at a scratch database.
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
	if _, err := pool.Exec(ctx, `INSERT INTO tenants(id,slug,name,preset) VALUES ($1,$2,$3,'school')`, id, slug, slug); err != nil {
		t.Fatalf("create tenant %s: %v", slug, err)
	}
	return id
}

// TestSchoolRLSTenantIsolation proves WP10 tables and the two school
// security-invoker views are isolated by tenant, that cross-tenant writes are
// rejected, and that concurrent scopes cannot leak rows into each other.
func TestSchoolRLSTenantIsolation(t *testing.T) {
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
	tenantA := createTenant(t, ctx, pool, "school-a-"+suffix)
	tenantB := createTenant(t, ctx, pool, "school-b-"+suffix)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id IN ($1,$2)`, tenantA, tenantB)
	})

	mustExec := func(stmt string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, stmt, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	learnerB := uuid.New()
	guardianB := uuid.New()
	mustExec(`INSERT INTO users(id,email,display_name,password_hash,email_verified) VALUES ($1,$2,'B Learner','x',true)`,
		learnerB, "school-learner-"+suffix+"@example.com")
	mustExec(`INSERT INTO users(id,email,display_name,password_hash,email_verified) VALUES ($1,$2,'B Guardian','x',true)`,
		guardianB, "school-guardian-"+suffix+"@example.com")

	yearB := uuid.New()
	mustExec(`INSERT INTO school_academic_years(id,tenant_id,name,starts_at,ends_at,state)
		VALUES ($1,$2,'2026/2027','2026-07-01','2027-06-30','open')`, yearB, tenantB)
	termB := uuid.New()
	mustExec(`INSERT INTO school_terms(id,tenant_id,academic_year_id,name,sequence,starts_at,ends_at,state)
		VALUES ($1,$2,$3,'Semester 1',1,'2026-07-10','2026-12-20','active')`, termB, tenantB, yearB)
	term2B := uuid.New()
	mustExec(`INSERT INTO school_terms(id,tenant_id,academic_year_id,name,sequence,starts_at,ends_at,state)
		VALUES ($1,$2,$3,'Semester 2',2,'2027-01-10','2027-06-20','planned')`, term2B, tenantB, yearB)
	classB := uuid.New()
	mustExec(`INSERT INTO school_classes(id,tenant_id,term_id,name,room,capacity)
		VALUES ($1,$2,$3,'7A','R1',30)`, classB, tenantB, termB)
	courseB := uuid.New()
	mustExec(`INSERT INTO courses(id,tenant_id,title,status) VALUES ($1,$2,'Mathematics','published')`, courseB, tenantB)
	mustExec(`INSERT INTO school_class_subjects(tenant_id,class_id,subject_name,course_id)
		VALUES ($1,$2,'Mathematics',$3)`, tenantB, classB, courseB)
	mustExec(`INSERT INTO school_roster_members(id,tenant_id,class_id,user_id,member_role,state)
		VALUES ($1,$2,$3,$4,'learner','active')`, uuid.New(), tenantB, classB, learnerB)
	mustExec(`INSERT INTO school_guardians(id,tenant_id,guardian_user_id,learner_user_id,relationship,state,consent_state,consent_policy,verified_at,consent_granted_at)
		VALUES ($1,$2,$3,$4,'mother','verified','granted','school_guardian_access',now(),now())`,
		uuid.New(), tenantB, guardianB, learnerB)
	mustExec(`INSERT INTO school_attendance(id,tenant_id,class_id,term_id,learner_user_id,session_date,state,source,minutes)
		VALUES ($1,$2,$3,$4,$5,'2026-08-10','present','manual',90)`, uuid.New(), tenantB, classB, termB, learnerB)
	mustExec(`INSERT INTO school_report_cards(id,tenant_id,term_id,learner_user_id,state,snapshot,revision)
		VALUES ($1,$2,$3,$4,'published','{"average":80}',1)`, uuid.New(), tenantB, termB, learnerB)
	mustExec(`INSERT INTO school_promotions(id,tenant_id,from_term_id,to_term_id,learner_user_id,from_class_id,state)
		VALUES ($1,$2,$3,$4,$5,$6,'promoted')`, uuid.New(), tenantB, termB, term2B, learnerB, classB)

	// Released result projection: a released attempt plus a publication.
	assessmentB := uuid.New()
	mustExec(`INSERT INTO assessments(id,tenant_id,course_id,title,status,total_points)
		VALUES ($1,$2,$3,'Quiz 1','published',100)`, assessmentB, tenantB, courseB)
	mustExec(`INSERT INTO assessment_attempts(id,tenant_id,assessment_id,learner_user_id,attempt_number,state,started_at,submitted_at,total_score,released_at)
		VALUES ($1,$2,$3,$4,1,'released',now(),now(),80,now())`, uuid.New(), tenantB, assessmentB, learnerB)
	mustExec(`INSERT INTO grade_publications(id,tenant_id,assessment_id,learner_user_id,reason)
		VALUES ($1,$2,$3,$4,'term release')`, uuid.New(), tenantB, assessmentB, learnerB)

	tables := []string{
		"school_academic_years", "school_terms", "school_classes",
		"school_class_subjects", "school_roster_members", "school_guardians",
		"school_attendance", "school_report_cards", "school_promotions",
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

	// Tenant A must see nothing in any WP10 table.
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
		var roster, results int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM school_class_roster_view`).Scan(&roster); err != nil {
			t.Fatalf("roster view: %v", err)
		}
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM academic_released_results`).Scan(&results); err != nil {
			t.Fatalf("results view: %v", err)
		}
		if roster != 0 || results != 0 {
			t.Fatalf("views leaked cross-tenant rows: roster=%d results=%d", roster, results)
		}

		// Cross-tenant write is rejected by WITH CHECK.
		if _, err := tx.Exec(ctx, `SAVEPOINT cross_probe`); err != nil {
			t.Fatalf("savepoint: %v", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO school_guardians(id,tenant_id,guardian_user_id,learner_user_id)
			VALUES ($1,$2,$3,$4)`, uuid.New(), tenantB, guardianB, learnerB); err == nil {
			t.Fatal("cross-tenant guardian insert should be rejected by WITH CHECK")
		}
		if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT cross_probe`); err != nil {
			t.Fatalf("rollback to savepoint: %v", err)
		}
	})

	// Tenant B sees only its own rows, and its views resolve.
	wantB := map[string]int{
		"school_academic_years": 1, "school_terms": 2, "school_classes": 1,
		"school_class_subjects": 1, "school_roster_members": 1, "school_guardians": 1,
		"school_attendance": 1, "school_report_cards": 1, "school_promotions": 1,
	}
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
		var roster int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM school_class_roster_view`).Scan(&roster); err != nil {
			t.Fatalf("roster view: %v", err)
		}
		if roster != 1 {
			t.Fatalf("roster view count=%d want 1", roster)
		}
		var score int
		if err := tx.QueryRow(ctx, `SELECT score_percent FROM academic_released_results
			WHERE learner_user_id = $1 AND course_id = $2`, learnerB, courseB).Scan(&score); err != nil {
			t.Fatalf("released result read: %v", err)
		}
		if score != 80 {
			t.Fatalf("released score=%d want 80", score)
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
	if err := tx3.QueryRow(ctx, `SELECT count(*) FROM school_academic_years`).Scan(&empty); err != nil {
		t.Fatalf("empty read: %v", err)
	}
	if empty != 0 {
		t.Fatalf("empty scope returned %d rows, want 0", empty)
	}
	_ = tx3.Rollback(ctx)

	// Concurrent scopes must not leak the transaction-local tenant setting.
	done := make(chan error, 8)
	for i := 0; i < 8; i++ {
		tenant := tenantA
		want := 0
		if i%2 == 1 {
			tenant, want = tenantB, 1
		}
		go func(tenant uuid.UUID, want int) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				done <- err
				return
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if _, err := tx.Exec(ctx, `SET LOCAL ROLE `+appTestRole); err != nil {
				done <- err
				return
			}
			if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenant.String()); err != nil {
				done <- err
				return
			}
			var n int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM school_guardians`).Scan(&n); err != nil {
				done <- err
				return
			}
			if n != want {
				done <- &countError{got: n, want: want}
				return
			}
			done <- nil
		}(tenant, want)
	}
	for i := 0; i < 8; i++ {
		if err := <-done; err != nil {
			t.Fatalf("concurrent scope: %v", err)
		}
	}
}

type countError struct{ got, want int }

func (e *countError) Error() string { return "concurrent scope count mismatch" }
