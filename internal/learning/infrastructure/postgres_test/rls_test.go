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

// TestLearningRLSTenantIsolation proves tenant isolation across the learning
// tables, that cross-tenant writes are rejected, that public discovery only
// exposes published public courses to an authenticated actor, and that an empty
// scope reads nothing.
func TestLearningRLSTenantIsolation(t *testing.T) {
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
	tenantA := createTenant(t, ctx, pool, "learn-a-"+suffix)
	tenantB := createTenant(t, ctx, pool, "learn-b-"+suffix)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id IN ($1,$2)`, tenantA, tenantB)
	})

	// Tenant A: one private draft and one public published course.
	draftID := uuid.New()
	pubID := uuid.New()
	for _, c := range []struct {
		id         uuid.UUID
		tenantID   uuid.UUID
		title      string
		visibility string
		status     string
	}{
		{draftID, tenantA, "A draft", "private", "draft"},
		{pubID, tenantA, "A public", "public", "published"},
	} {
		if _, err := pool.Exec(ctx,
			`INSERT INTO courses(id,tenant_id,title,visibility,status) VALUES ($1,$2,$3,$4,$5)`,
			c.id, c.tenantID, c.title, c.visibility, c.status); err != nil {
			t.Fatalf("seed course: %v", err)
		}
	}
	// Tenant B: one published course with a section, lesson, block, offering and
	// enrollment so every child table has a cross-tenant row to hide.
	otherID := uuid.New()
	if _, err := pool.Exec(ctx,
		`INSERT INTO courses(id,tenant_id,title,visibility,status) VALUES ($1,$2,'B course','public','published')`,
		otherID, tenantB); err != nil {
		t.Fatalf("seed B course: %v", err)
	}
	sectionID := uuid.New()
	if _, err := pool.Exec(ctx,
		`INSERT INTO course_sections(id,tenant_id,course_id,position,title) VALUES ($1,$2,$3,0,'S1')`,
		sectionID, tenantB, otherID); err != nil {
		t.Fatalf("seed section: %v", err)
	}
	lessonID := uuid.New()
	if _, err := pool.Exec(ctx,
		`INSERT INTO course_lessons(id,tenant_id,course_id,section_id,position,title) VALUES ($1,$2,$3,$4,0,'L1')`,
		lessonID, tenantB, otherID, sectionID); err != nil {
		t.Fatalf("seed lesson: %v", err)
	}
	blockID := uuid.New()
	if _, err := pool.Exec(ctx,
		`INSERT INTO lesson_blocks(id,tenant_id,course_id,lesson_id,position,kind) VALUES ($1,$2,$3,$4,0,'paragraph')`,
		blockID, tenantB, otherID, lessonID); err != nil {
		t.Fatalf("seed block: %v", err)
	}
	offeringID := uuid.New()
	offeringVersionID := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO course_versions(id,tenant_id,course_id,version,content) VALUES ($1,$2,$3,1,'{"sections":[]}'::jsonb)`, offeringVersionID, tenantB, otherID); err != nil {
		t.Fatalf("seed offering version: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO course_offerings(id,tenant_id,course_id,course_version_id,mode,access,status) VALUES ($1,$2,$3,$4,'self_paced','open','active')`,
		offeringID, tenantB, otherID, offeringVersionID); err != nil {
		t.Fatalf("seed offering: %v", err)
	}
	enrollmentID := uuid.New()
	if _, err := pool.Exec(ctx,
		`INSERT INTO course_enrollments(id,tenant_id,offering_id,learner_email,state) VALUES ($1,$2,$3,'b@example.com','enrolled')`,
		enrollmentID, tenantB, offeringID); err != nil {
		t.Fatalf("seed enrollment: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`INSERT INTO lesson_progress(id,tenant_id,enrollment_id,lesson_id) VALUES ($1,$2,$3,$4)`,
		uuid.New(), tenantB, enrollmentID, lessonID); err != nil {
		t.Fatalf("seed progress: %v", err)
	}

	// A tenant-scoped actor for tenant A sees only A's courses, and no B rows in
	// any child table.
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
	var courseCount int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM courses`).Scan(&courseCount); err != nil {
		t.Fatalf("course read: %v", err)
	}
	if courseCount != 2 {
		t.Fatalf("course isolation failed: count=%d want 2", courseCount)
	}
	var otherCourses int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM courses WHERE id=$1`, otherID).Scan(&otherCourses); err != nil {
		t.Fatalf("cross-tenant course read: %v", err)
	}
	if otherCourses != 0 {
		t.Fatalf("cross-tenant course visible: %d", otherCourses)
	}
	for _, probe := range []struct {
		name  string
		query string
	}{
		{"sections", `SELECT count(*) FROM course_sections`},
		{"lessons", `SELECT count(*) FROM course_lessons`},
		{"blocks", `SELECT count(*) FROM lesson_blocks`},
		{"offerings", `SELECT count(*) FROM course_offerings`},
		{"enrollments", `SELECT count(*) FROM course_enrollments`},
		{"progress", `SELECT count(*) FROM lesson_progress`},
	} {
		var n int
		if err := tx.QueryRow(ctx, probe.query).Scan(&n); err != nil {
			t.Fatalf("%s read: %v", probe.name, err)
		}
		if n != 0 {
			t.Fatalf("%s leaked %d cross-tenant rows, want 0", probe.name, n)
		}
	}

	// Cross-tenant insert into courses is rejected by WITH CHECK.
	if _, err := tx.Exec(ctx, `SAVEPOINT cross_probe`); err != nil {
		t.Fatalf("savepoint: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO courses(id,tenant_id,title) VALUES ($1,$2,'x')`, uuid.New(), tenantB); err == nil {
		t.Fatal("cross-tenant course insert should be rejected by WITH CHECK")
	}
	if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT cross_probe`); err != nil {
		t.Fatalf("rollback to savepoint: %v", err)
	}
	_ = tx.Rollback(ctx)

	// Public discovery: tenant B's scope plus an actor sees B's published public
	// course via the public policy, even though it is outside the tenant scope.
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
	if _, err := tx2.Exec(ctx, `SELECT set_config('app.actor_id', $1, true)`, uuid.New().String()); err != nil {
		t.Fatalf("set actor: %v", err)
	}
	var publicVisible int
	if err := tx2.QueryRow(ctx, `SELECT count(*) FROM courses WHERE visibility='public' AND status='published' AND id=$1`, otherID).Scan(&publicVisible); err != nil {
		t.Fatalf("public read: %v", err)
	}
	if publicVisible != 1 {
		t.Fatalf("public discovery hid a published public course: %d", publicVisible)
	}
	var draftVisible int
	if err := tx2.QueryRow(ctx, `SELECT count(*) FROM courses WHERE status='draft'`).Scan(&draftVisible); err != nil {
		t.Fatalf("draft read: %v", err)
	}
	if draftVisible != 0 {
		t.Fatalf("public discovery exposed %d drafts, want 0", draftVisible)
	}
	_ = tx2.Rollback(ctx)

	// Empty scope: no tenant rows and no public rows without an actor.
	tx3, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin 3: %v", err)
	}
	defer func() { _ = tx3.Rollback(ctx) }()
	if _, err := tx3.Exec(ctx, `SET LOCAL ROLE `+appTestRole); err != nil {
		t.Fatalf("set role 3: %v", err)
	}
	var emptyCourses int
	if err := tx3.QueryRow(ctx, `SELECT count(*) FROM courses`).Scan(&emptyCourses); err != nil {
		t.Fatalf("empty course read: %v", err)
	}
	if emptyCourses != 0 {
		t.Fatalf("empty scope returned %d courses, want 0", emptyCourses)
	}
	_ = tx3.Rollback(ctx)

	// Published versions are immutable: mutating frozen content is rejected and
	// deleting a version is rejected, while a superseded status change is allowed.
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
	versionID := uuid.New()
	if _, err := tx4.Exec(ctx,
		`INSERT INTO course_versions(id,tenant_id,course_id,version,content) VALUES ($1,$2,$3,2,'{"sections":[]}'::jsonb)`,
		versionID, tenantB, otherID); err != nil {
		t.Fatalf("seed version: %v", err)
	}
	if _, err := tx4.Exec(ctx, `SAVEPOINT version_probe`); err != nil {
		t.Fatalf("savepoint version: %v", err)
	}
	if _, err := tx4.Exec(ctx, `UPDATE course_versions SET content='{"sections":[1]}'::jsonb WHERE id=$1`, versionID); err == nil {
		t.Fatal("mutating a published version should be rejected")
	}
	if _, err := tx4.Exec(ctx, `ROLLBACK TO SAVEPOINT version_probe`); err != nil {
		t.Fatalf("rollback version content: %v", err)
	}
	if _, err := tx4.Exec(ctx, `DELETE FROM course_versions WHERE id=$1`, versionID); err == nil {
		t.Fatal("deleting a published version should be rejected")
	}
	if _, err := tx4.Exec(ctx, `ROLLBACK TO SAVEPOINT version_probe`); err != nil {
		t.Fatalf("rollback version delete: %v", err)
	}
	if _, err := tx4.Exec(ctx, `UPDATE course_versions SET status='superseded' WHERE id=$1`, versionID); err != nil {
		t.Fatalf("superseding a published version should be allowed: %v", err)
	}
	_ = tx4.Rollback(ctx)
}
