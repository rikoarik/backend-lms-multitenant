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
	if _, err := pool.Exec(ctx, `INSERT INTO tenants(id,slug,name,preset) VALUES ($1,$2,$3,'higher_ed')`, id, slug, slug); err != nil {
		t.Fatalf("create tenant %s: %v", slug, err)
	}
	return id
}

// TestHigherEdRLSTenantIsolation proves the WP10 higher-education tables and the
// he_semester_results projection are tenant-isolated, that cross-tenant writes
// are rejected, and that concurrent scopes cannot leak rows into each other.
func TestHigherEdRLSTenantIsolation(t *testing.T) {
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
	tenantA := createTenant(t, ctx, pool, "he-a-"+suffix)
	tenantB := createTenant(t, ctx, pool, "he-b-"+suffix)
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
	mustExec(`INSERT INTO users(id,email,display_name,password_hash,email_verified) VALUES ($1,$2,'B Learner','x',true)`,
		learnerB, "he-learner-"+suffix+"@example.com")

	programB := uuid.New()
	mustExec(`INSERT INTO he_programs(id,tenant_id,code,name,semester_count) VALUES ($1,$2,'IF','Informatics',8)`, programB, tenantB)
	curriculumB := uuid.New()
	mustExec(`INSERT INTO he_curriculum_courses(id,tenant_id,program_id,code,title,sks,semester_index)
		VALUES ($1,$2,$3,'IF101','Algorithms',3,1)`, curriculumB, tenantB, programB)
	semesterB := uuid.New()
	mustExec(`INSERT INTO he_semesters(id,tenant_id,program_id,code,name,starts_at,ends_at,max_sks,grading_scale,state)
		VALUES ($1,$2,$3,'2026-1','Semester 1','2026-08-01','2026-12-20',24,'[{"min":85,"label":"A"}]','open')`,
		semesterB, tenantB, programB)
	courseB := uuid.New()
	mustExec(`INSERT INTO courses(id,tenant_id,title,status) VALUES ($1,$2,'Algorithms','published')`, courseB, tenantB)
	offeringB := uuid.New()
	mustExec(`INSERT INTO he_offerings(id,tenant_id,semester_id,program_id,curriculum_course_id,course_id,code,title,sks,capacity)
		VALUES ($1,$2,$3,$4,$5,$6,'IF101','Algorithms',3,40)`,
		offeringB, tenantB, semesterB, programB, curriculumB, courseB)
	krsB := uuid.New()
	mustExec(`INSERT INTO he_krs(id,tenant_id,semester_id,learner_user_id,state,total_sks)
		VALUES ($1,$2,$3,$4,'approved',3)`, krsB, tenantB, semesterB, learnerB)
	mustExec(`INSERT INTO he_krs_items(tenant_id,krs_id,offering_id,sks) VALUES ($1,$2,$3,3)`, tenantB, krsB, offeringB)

	assessmentB := uuid.New()
	mustExec(`INSERT INTO assessments(id,tenant_id,course_id,title,status,total_points)
		VALUES ($1,$2,$3,'Quiz 1','published',100)`, assessmentB, tenantB, courseB)
	mustExec(`INSERT INTO assessment_attempts(id,tenant_id,assessment_id,learner_user_id,attempt_number,state,started_at,submitted_at,total_score,released_at)
		VALUES ($1,$2,$3,$4,1,'released',now(),now(),88,now())`, uuid.New(), tenantB, assessmentB, learnerB)
	mustExec(`INSERT INTO grade_publications(id,tenant_id,assessment_id,learner_user_id,reason)
		VALUES ($1,$2,$3,$4,'semester release')`, uuid.New(), tenantB, assessmentB, learnerB)

	tables := []string{
		"he_programs", "he_curriculum_courses", "he_semesters",
		"he_offerings", "he_krs", "he_krs_items",
	}
	wantB := map[string]int{
		"he_programs": 1, "he_curriculum_courses": 1, "he_semesters": 1,
		"he_offerings": 1, "he_krs": 1, "he_krs_items": 1,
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
		var results int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM he_semester_results`).Scan(&results); err != nil {
			t.Fatalf("results view: %v", err)
		}
		if results != 0 {
			t.Fatalf("results view leaked %d rows", results)
		}

		if _, err := tx.Exec(ctx, `SAVEPOINT cross_probe`); err != nil {
			t.Fatalf("savepoint: %v", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO he_programs(id,tenant_id,code,name) VALUES ($1,$2,'XX','Cross')`,
			uuid.New(), tenantB); err == nil {
			t.Fatal("cross-tenant program insert should be rejected by WITH CHECK")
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
		var score int
		if err := tx.QueryRow(ctx, `SELECT score_percent FROM he_semester_results
			WHERE learner_user_id = $1 AND offering_id = $2`, learnerB, offeringB).Scan(&score); err != nil {
			t.Fatalf("semester result read: %v", err)
		}
		if score != 88 {
			t.Fatalf("released score=%d want 88", score)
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
	if err := tx3.QueryRow(ctx, `SELECT count(*) FROM he_programs`).Scan(&empty); err != nil {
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
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM he_krs`).Scan(&n); err != nil {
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
