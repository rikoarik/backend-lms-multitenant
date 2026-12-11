//go:build integration

package postgres_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const appTestRole = "dexotic_app"

// seedOffering inserts an offering against whichever schema the scratch
// database has applied; older scratch clones predate the version pin migration.
func seedOffering(
	t *testing.T, ctx context.Context, pool *pgxpool.Pool,
	offeringID, tenantID, courseID, versionID uuid.UUID,
) {
	t.Helper()
	var versionPin bool
	err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns
		WHERE table_name = 'course_offerings'
		AND column_name = 'course_version_id')`).Scan(&versionPin)
	if err != nil {
		t.Fatalf("inspect offering schema: %v", err)
	}
	if versionPin {
		_, err = pool.Exec(ctx, `INSERT INTO course_offerings
			(id,tenant_id,course_id,course_version_id,mode,status)
			VALUES ($1,$2,$3,$4,'self_paced','active')`,
			offeringID, tenantID, courseID, versionID)
	} else {
		_, err = pool.Exec(ctx, `INSERT INTO course_offerings
			(id,tenant_id,course_id,mode,status)
			VALUES ($1,$2,$3,'self_paced','active')`,
			offeringID, tenantID, courseID)
	}
	if err != nil {
		t.Fatalf("seed offering: %v", err)
	}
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
	if _, err := pool.Exec(ctx, `INSERT INTO tenants(id,slug,name,preset) VALUES ($1,$2,$3,'corporate')`, id, slug, slug); err != nil {
		t.Fatalf("create tenant %s: %v", slug, err)
	}
	return id
}

// TestCorporateRLSTenantIsolation proves the WP11 corporate tables and the
// corporate_course_completion projection are tenant-isolated and that
// cross-tenant writes are rejected by WITH CHECK.
func TestCorporateRLSTenantIsolation(t *testing.T) {
	ctx := context.Background()
	guarded := openCorporateTestDB(t, ctx)
	pool := guarded.Inner()

	suffix := uuid.NewString()[:8]
	tenantA := createTenant(t, ctx, pool, "corp-a-"+suffix)
	tenantB := createTenant(t, ctx, pool, "corp-b-"+suffix)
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
	managerB := uuid.New()
	mustExec(`INSERT INTO users(id,email,display_name,password_hash,email_verified) VALUES
		($1,$2,'B Learner','x',true), ($3,$4,'B Manager','x',true)`,
		learnerB, "corp-learner-"+suffix+"@example.com", managerB, "corp-manager-"+suffix+"@example.com")

	groupB := uuid.New()
	mustExec(`INSERT INTO corporate_groups(id,tenant_id,name,state) VALUES ($1,$2,'Ops','active')`, groupB, tenantB)
	mustExec(`INSERT INTO corporate_group_members(tenant_id,group_id,user_id,role) VALUES ($1,$2,$3,'supervisor')`, tenantB, groupB, managerB)

	programB := uuid.New()
	mustExec(`INSERT INTO corporate_programs(id,tenant_id,name,state) VALUES ($1,$2,'Safety','active')`, programB, tenantB)
	competencyB := uuid.New()
	mustExec(`INSERT INTO corporate_competencies(id,tenant_id,code,name,scale_min,scale_max)
		VALUES ($1,$2,'C1','Communication',1,5)`, competencyB, tenantB)
	pathB := uuid.New()
	mustExec(`INSERT INTO corporate_paths(id,tenant_id,program_id,name,validity_days,state)
		VALUES ($1,$2,$3,'Core',30,'active')`, pathB, tenantB, programB)
	courseB := uuid.New()
	mustExec(`INSERT INTO courses(id,tenant_id,title,status) VALUES ($1,$2,'Safety 101','published')`, courseB, tenantB)
	mustExec(`INSERT INTO corporate_path_items(tenant_id,path_id,sequence,title,course_id,required)
		VALUES ($1,$2,1,'Intro',$3,true)`, tenantB, pathB, courseB)
	assignmentB := uuid.New()
	mustExec(`INSERT INTO corporate_assignments(id,tenant_id,path_id,learner_user_id,group_id,due_at,state,assigned_by)
		VALUES ($1,$2,$3,$4,$5,now()+interval '7 days','assigned',$6)`,
		assignmentB, tenantB, pathB, learnerB, groupB, managerB)
	mustExec(`INSERT INTO corporate_competency_evidence(id,tenant_id,competency_id,learner_user_id,score,source,assessed_by)
		VALUES ($1,$2,$3,$4,4,'assessment',$5)`, uuid.New(), tenantB, competencyB, learnerB, managerB)

	// Learning rows that feed the completion projection.
	sectionB := uuid.New()
	mustExec(`INSERT INTO course_sections(id,tenant_id,course_id,position,title) VALUES ($1,$2,$3,0,'Week 1')`, sectionB, tenantB, courseB)
	lessonB := uuid.New()
	mustExec(`INSERT INTO course_lessons(id,tenant_id,course_id,section_id,position,title,required)
		VALUES ($1,$2,$3,$4,0,'Video',true)`, lessonB, tenantB, courseB, sectionB)
	offeringB := uuid.New()
	versionB := uuid.New()
	mustExec(`INSERT INTO course_versions(id,tenant_id,course_id,version,content) VALUES ($1,$2,$3,1,'{"sections":[]}'::jsonb)`, versionB, tenantB, courseB)
	seedOffering(t, ctx, pool, offeringB, tenantB, courseB, versionB)
	enrollmentB := uuid.New()
	mustExec(`INSERT INTO course_enrollments(id,tenant_id,offering_id,learner_user_id,learner_email,state)
		VALUES ($1,$2,$3,$4,$5,'enrolled')`, enrollmentB, tenantB, offeringB, learnerB, "corp-learner-"+suffix+"@example.com")
	mustExec(`INSERT INTO lesson_progress(id,tenant_id,enrollment_id,lesson_id,state,completed_at)
		VALUES ($1,$2,$3,$4,'completed',now())`, uuid.New(), tenantB, enrollmentB, lessonB)

	tables := []string{
		"corporate_groups", "corporate_group_members", "corporate_programs",
		"corporate_competencies", "corporate_paths", "corporate_path_items",
		"corporate_assignments", "corporate_competency_evidence",
	}
	wantB := map[string]int{
		"corporate_groups": 1, "corporate_group_members": 1, "corporate_programs": 1,
		"corporate_competencies": 1, "corporate_paths": 1, "corporate_path_items": 1,
		"corporate_assignments": 1, "corporate_competency_evidence": 1,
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
		var completion int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM corporate_course_completion`).Scan(&completion); err != nil {
			t.Fatalf("completion view: %v", err)
		}
		if completion != 0 {
			t.Fatalf("completion view leaked %d rows", completion)
		}

		if _, err := tx.Exec(ctx, `SAVEPOINT cross_probe`); err != nil {
			t.Fatalf("savepoint: %v", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO corporate_programs(id,tenant_id,name) VALUES ($1,$2,'Cross')`,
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
		var percent, lessons, done int
		if err := tx.QueryRow(ctx, `SELECT completion_percent, required_lessons, completed_lessons
			FROM corporate_course_completion WHERE course_id = $1 AND learner_user_id = $2`,
			courseB, learnerB).Scan(&percent, &lessons, &done); err != nil {
			t.Fatalf("completion read: %v", err)
		}
		if percent != 100 || lessons != 1 || done != 1 {
			t.Fatalf("completion = %d%% (%d/%d), want 100%% (1/1)", percent, done, lessons)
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
	if err := tx3.QueryRow(ctx, `SELECT count(*) FROM corporate_assignments`).Scan(&empty); err != nil {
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
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM corporate_assignments`).Scan(&n); err != nil {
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
