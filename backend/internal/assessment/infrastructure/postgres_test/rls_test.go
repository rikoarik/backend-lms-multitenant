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

// TestAssessmentRLSTenantIsolation proves that every WP05 evaluation table is
// isolated by tenant, that cross-tenant writes are rejected, that an empty scope
// reads nothing, and that published assessment rules plus grade/incident history
// are append-only at the database level.
func TestAssessmentRLSTenantIsolation(t *testing.T) {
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
	tenantA := createTenant(t, ctx, pool, "assess-a-"+suffix)
	tenantB := createTenant(t, ctx, pool, "assess-b-"+suffix)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id IN ($1,$2)`, tenantA, tenantB)
	})

	mustExec := func(stmt string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, stmt, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	// Tenant A: a course so assessments/assignments/exams have a parent.
	courseA := uuid.New()
	mustExec(`INSERT INTO courses(id,tenant_id,title,visibility,status) VALUES ($1,$2,'A course','private','draft')`, courseA, tenantA)

	// Tenant B: full evaluation graph across all fourteen tables.
	courseB := uuid.New()
	mustExec(`INSERT INTO courses(id,tenant_id,title,visibility,status) VALUES ($1,$2,'B course','private','draft')`, courseB, tenantB)
	poolB := uuid.New()
	mustExec(`INSERT INTO question_pools(id,tenant_id,course_id,title) VALUES ($1,$2,$3,'B pool')`, poolB, tenantB, courseB)
	questionB := uuid.New()
	mustExec(`INSERT INTO question_bank_questions(id,tenant_id,course_id,kind,prompt,points,status)
		VALUES ($1,$2,$3,'single_choice','B question',5,'approved')`, questionB, tenantB, courseB)
	mustExec(`INSERT INTO question_pool_members(tenant_id,pool_id,question_id) VALUES ($1,$2,$3)`, tenantB, poolB, questionB)
	assessmentB := uuid.New()
	mustExec(`INSERT INTO assessments(id,tenant_id,course_id,pool_id,title,status,attempts_allowed,time_limit_minutes,question_count,pass_score,total_points)
		VALUES ($1,$2,$3,$4,'B assessment','draft',1,30,1,80,5)`, assessmentB, tenantB, courseB, poolB)
	learnerB := uuid.New()
	mustExec(`INSERT INTO users(id,email,display_name,password_hash,email_verified) VALUES ($1,$2,'B Learner','x',true)`,
		learnerB, "assess-b-"+suffix+"@example.com")
	attemptB := uuid.New()
	mustExec(`INSERT INTO assessment_attempts(id,tenant_id,assessment_id,learner_user_id,attempt_number,state,started_at)
		VALUES ($1,$2,$3,$4,1,'in_progress',now())`, attemptB, tenantB, assessmentB, learnerB)
	mustExec(`INSERT INTO attempt_answers(id,tenant_id,attempt_id,question_id,prompt_snapshot,kind_snapshot,max_points,position)
		VALUES ($1,$2,$3,$4,'B question','single_choice',5,0)`, uuid.New(), tenantB, attemptB, questionB)
	assignmentB := uuid.New()
	mustExec(`INSERT INTO assignments(id,tenant_id,course_id,title) VALUES ($1,$2,$3,'B assignment')`, assignmentB, tenantB, courseB)
	submissionB := uuid.New()
	mustExec(`INSERT INTO assignment_submissions(id,tenant_id,assignment_id,learner_user_id,state,text_content)
		VALUES ($1,$2,$3,$4,'submitted','B answer')`, submissionB, tenantB, assignmentB, learnerB)
	mustExec(`INSERT INTO grade_publications(id,tenant_id,assessment_id,learner_user_id,reason) VALUES ($1,$2,$3,$4,'release')`,
		uuid.New(), tenantB, assessmentB, learnerB)
	mustExec(`INSERT INTO grade_revisions(id,tenant_id,assessment_id,learner_user_id,previous_score,new_score,reason)
		VALUES ($1,$2,$3,$4,10,12,'correction')`, uuid.New(), tenantB, assessmentB, learnerB)
	sessionB := uuid.New()
	mustExec(`INSERT INTO exam_sessions(id,tenant_id,course_id,pool_id,title,question_count,capacity,window_start,window_end)
		VALUES ($1,$2,$3,$4,'B exam',1,10,now(),now()+interval '1 hour')`, sessionB, tenantB, courseB, poolB)
	mustExec(`INSERT INTO exam_registrations(id,tenant_id,session_id,learner_user_id) VALUES ($1,$2,$3,$4)`,
		uuid.New(), tenantB, sessionB, learnerB)
	incidentB := uuid.New()
	mustExec(`INSERT INTO exam_incidents(id,tenant_id,session_id,learner_user_id,signal,occurred_at)
		VALUES ($1,$2,$3,$4,'focus_change',now())`, incidentB, tenantB, sessionB, learnerB)
	mustExec(`INSERT INTO exam_incident_events(id,tenant_id,incident_id,action,detail) VALUES ($1,$2,$3,'reported','focus_change')`,
		uuid.New(), tenantB, incidentB)

	// Tenant A scope must see zero rows in every evaluation table.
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
		{"question_pools", `SELECT count(*) FROM question_pools`},
		{"question_bank_questions", `SELECT count(*) FROM question_bank_questions`},
		{"question_pool_members", `SELECT count(*) FROM question_pool_members`},
		{"assessments", `SELECT count(*) FROM assessments`},
		{"assessment_attempts", `SELECT count(*) FROM assessment_attempts`},
		{"attempt_answers", `SELECT count(*) FROM attempt_answers`},
		{"assignments", `SELECT count(*) FROM assignments`},
		{"assignment_submissions", `SELECT count(*) FROM assignment_submissions`},
		{"grade_publications", `SELECT count(*) FROM grade_publications`},
		{"grade_revisions", `SELECT count(*) FROM grade_revisions`},
		{"exam_sessions", `SELECT count(*) FROM exam_sessions`},
		{"exam_registrations", `SELECT count(*) FROM exam_registrations`},
		{"exam_incidents", `SELECT count(*) FROM exam_incidents`},
		{"exam_incident_events", `SELECT count(*) FROM exam_incident_events`},
	} {
		var n int
		if err := tx.QueryRow(ctx, probe.query).Scan(&n); err != nil {
			t.Fatalf("%s read: %v", probe.name, err)
		}
		if n != 0 {
			t.Fatalf("%s leaked %d cross-tenant rows, want 0", probe.name, n)
		}
	}
	// Cross-tenant write into the question bank is rejected by WITH CHECK.
	if _, err := tx.Exec(ctx, `SAVEPOINT cross_probe`); err != nil {
		t.Fatalf("savepoint: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO question_bank_questions(id,tenant_id,kind,prompt)
		VALUES ($1,$2,'short_answer','x')`, uuid.New(), tenantB); err == nil {
		t.Fatal("cross-tenant question insert should be rejected by WITH CHECK")
	}
	if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT cross_probe`); err != nil {
		t.Fatalf("rollback to savepoint: %v", err)
	}
	_ = tx.Rollback(ctx)

	// Tenant B scope sees only its own rows.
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
		{"question_pools", `SELECT count(*) FROM question_pools`, 1},
		{"assessments", `SELECT count(*) FROM assessments`, 1},
		{"attempt_answers", `SELECT count(*) FROM attempt_answers`, 1},
		{"grade_revisions", `SELECT count(*) FROM grade_revisions`, 1},
		{"exam_incidents", `SELECT count(*) FROM exam_incidents`, 1},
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
	var emptyAssessments int
	if err := tx3.QueryRow(ctx, `SELECT count(*) FROM assessments`).Scan(&emptyAssessments); err != nil {
		t.Fatalf("empty read: %v", err)
	}
	if emptyAssessments != 0 {
		t.Fatalf("empty scope returned %d assessments, want 0", emptyAssessments)
	}
	_ = tx3.Rollback(ctx)

	// Published rules are immutable; grade revisions and incident events are
	// append-only.
	tx4, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin 4: %v", err)
	}
	defer func() { _ = tx4.Rollback(ctx) }()
	if _, err := tx4.Exec(ctx, `SET LOCAL ROLE `+appTestRole); err != nil {
		t.Fatalf("set role 4: %v", err)
	}
	if _, err := tx4.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenantB.String()); err != nil {
		t.Fatalf("set tenant 4: %v", err)
	}
	if _, err := tx4.Exec(ctx, `UPDATE assessments SET status='published', published_at=now() WHERE id=$1`, assessmentB); err != nil {
		t.Fatalf("publish assessment: %v", err)
	}
	if _, err := tx4.Exec(ctx, `SAVEPOINT rules_probe`); err != nil {
		t.Fatalf("savepoint rules: %v", err)
	}
	if _, err := tx4.Exec(ctx, `UPDATE assessments SET pass_score=50 WHERE id=$1`, assessmentB); err == nil {
		t.Fatal("mutating published assessment rules should be rejected")
	}
	if _, err := tx4.Exec(ctx, `ROLLBACK TO SAVEPOINT rules_probe`); err != nil {
		t.Fatalf("rollback rules: %v", err)
	}
	if _, err := tx4.Exec(ctx, `UPDATE assessments SET status='draft' WHERE id=$1`, assessmentB); err == nil {
		t.Fatal("unpublishing an assessment should be rejected")
	}
	if _, err := tx4.Exec(ctx, `ROLLBACK TO SAVEPOINT rules_probe`); err != nil {
		t.Fatalf("rollback unpublish: %v", err)
	}

	revisionID := uuid.New()
	if _, err := tx4.Exec(ctx, `INSERT INTO grade_revisions(id,tenant_id,assessment_id,learner_user_id,new_score,reason)
		VALUES ($1,$2,$3,$4,15,'second correction')`, revisionID, tenantB, assessmentB, learnerB); err != nil {
		t.Fatalf("append revision: %v", err)
	}
	if _, err := tx4.Exec(ctx, `SAVEPOINT revision_probe`); err != nil {
		t.Fatalf("savepoint revision: %v", err)
	}
	if _, err := tx4.Exec(ctx, `UPDATE grade_revisions SET reason='tampered' WHERE id=$1`, revisionID); err == nil {
		t.Fatal("mutating a grade revision should be rejected")
	}
	if _, err := tx4.Exec(ctx, `ROLLBACK TO SAVEPOINT revision_probe`); err != nil {
		t.Fatalf("rollback revision: %v", err)
	}

	eventID := uuid.New()
	if _, err := tx4.Exec(ctx, `INSERT INTO exam_incident_events(id,tenant_id,incident_id,action) VALUES ($1,$2,$3,'reviewed')`,
		eventID, tenantB, incidentB); err != nil {
		t.Fatalf("append incident event: %v", err)
	}
	if _, err := tx4.Exec(ctx, `SAVEPOINT event_probe`); err != nil {
		t.Fatalf("savepoint event: %v", err)
	}
	if _, err := tx4.Exec(ctx, `DELETE FROM exam_incident_events WHERE id=$1`, eventID); err == nil {
		t.Fatal("deleting an incident event should be rejected")
	}
	if _, err := tx4.Exec(ctx, `ROLLBACK TO SAVEPOINT event_probe`); err != nil {
		t.Fatalf("rollback event: %v", err)
	}
	_ = tx4.Rollback(ctx)
}
