//go:build integration

package postgres_test

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	corpApp "github.com/dexotic/dexotic-lms/backend/internal/corporate/application"
	corpInfra "github.com/dexotic/dexotic-lms/backend/internal/corporate/infrastructure/postgres"
	corpHttp "github.com/dexotic/dexotic-lms/backend/internal/corporate/transport/http"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

var corporateTestDatabase = regexp.MustCompile(`^dexotic_(lms_test|free_course_[a-z0-9]+)$`)

// checkCorporateTestTarget refuses anything that is not the documented scratch
// database on a local socket or loopback address.
func checkCorporateTestTarget(conn *pgx.ConnConfig) error {
	local := func(host string) bool { return filepath.IsAbs(host) || net.ParseIP(host).IsLoopback() }
	if !corporateTestDatabase.MatchString(conn.Database) || !local(conn.Host) {
		return errors.New("refusing to run the corporate suite against a non-disposable or non-local database")
	}
	for _, fallback := range conn.Fallbacks {
		if !local(fallback.Host) {
			return errors.New("refusing to run the corporate suite with a non-local database fallback")
		}
	}
	return nil
}

func openCorporateTestDB(t *testing.T, ctx context.Context) *db.Pool {
	t.Helper()
	url := os.Getenv("LMS_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("corporate integration tests require an explicitly configured local disposable PostgreSQL database")
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal("LMS_TEST_DATABASE_URL is invalid")
	}
	conn := cfg.ConnConfig
	if err := checkCorporateTestTarget(conn); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LMS_DB_RUNTIME_ROLE", appTestRole)
	pool, err := db.Connect(ctx, url, 4)
	if err != nil {
		t.Fatalf("connect to disposable PostgreSQL: %v", err)
	}
	t.Cleanup(pool.Close)
	var name string
	if err := pool.Inner().QueryRow(ctx, `SELECT current_database()`).Scan(&name); err != nil || name != conn.Database {
		t.Fatalf("expected the configured disposable database, got %q: %v", name, err)
	}
	canSeedQuery := `SELECT r.rolsuper OR pg_get_userbyid(d.datdba) = current_user
		FROM pg_database d JOIN pg_roles r ON r.rolname = current_user
		WHERE d.datname = current_database()`
	var canSeed bool
	if err := pool.Inner().QueryRow(ctx, canSeedQuery).Scan(&canSeed); err != nil {
		t.Fatalf("check fixture privileges: %v", err)
	}
	if !canSeed {
		t.Skipf("%s can read but not seed %s; point LMS_TEST_DATABASE_URL at the owner-owned scratch database",
			conn.User, conn.Database)
	}
	ensureAppRole(ctx, pool.Inner(), t)
	if err := pool.Do(ctx, db.Scope{}, func(exec db.Executor) error {
		var role string
		var rlsActive bool
		if err := exec.QueryRow(ctx, `SELECT current_user, row_security_active('corporate_programs'::regclass)`).
			Scan(&role, &rlsActive); err != nil {
			return err
		}
		if role != appTestRole || !rlsActive {
			t.Errorf("corporate transaction role=%q, RLS active=%t; want %q with RLS",
				role, rlsActive, appTestRole)
		}
		return nil
	}); err != nil {
		t.Fatalf("verify corporate transaction role: %v", err)
	}
	if t.Failed() {
		t.FailNow()
	}
	return pool
}

func TestCorporateTestTargetGuard(t *testing.T) {
	for _, tc := range []struct {
		name string
		url  string
		ok   bool
	}{
		{"documented scratch database", "postgres:///dexotic_lms_test?host=/tmp&sslmode=disable", true},
		{"qa disposable database", "postgres:///dexotic_free_course_abc123?host=127.0.0.1&sslmode=disable", true},
		{"non-disposable name", "postgres:///dexotic_lms?host=/tmp&sslmode=disable", false},
		{"production-looking name", "postgres:///dexotic_prod?host=/tmp&sslmode=disable", false},
		{"remote host", "postgres://db.example.com/dexotic_lms_test?sslmode=disable", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := pgxpool.ParseConfig(tc.url)
			if err != nil {
				t.Fatal(err)
			}
			if err := checkCorporateTestTarget(cfg.ConnConfig); (err == nil) != tc.ok {
				t.Fatalf("guard error=%v, want accepted=%t", err, tc.ok)
			}
		})
	}
}

type corporateClock struct{ now time.Time }

func (c corporateClock) Now() time.Time { return c.now }

type corporateGate struct{ on bool }

func (g corporateGate) LearningEnabled(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return g.on, nil
}

type corporateAccess struct {
	tenantID uuid.UUID
	preset   string
	fixed    string
	roles    map[uuid.UUID]string
}

func (a corporateAccess) WorkspaceAccess(
	_ context.Context, actor authn.Actor, slug string,
) (corpApp.WorkspaceAccess, error) {
	if a.tenantID == uuid.Nil {
		return corpApp.WorkspaceAccess{}, errors.New("test tenant is not configured")
	}
	role := a.fixed
	if role == "" {
		role = "admin"
	}
	if a.roles != nil {
		if r, ok := a.roles[actor.UserID]; ok {
			role = r
		}
	}
	return corpApp.WorkspaceAccess{
		TenantID: a.tenantID, TenantSlug: slug, TenantName: "CP-01",
		Preset: a.preset, Lifecycle: "active", Role: role,
	}, nil
}

func newCorporateHandler(
	t *testing.T, pool *db.Pool, gate bool, access corporateAccess,
) (*corpHttp.Handler, time.Time) {
	t.Helper()
	now := time.Date(2026, 8, 10, 9, 0, 0, 0, time.UTC)
	svc := corpApp.NewService(corpInfra.NewFactory(), pool, corporateClock{now: now}, corporateGate{on: gate})
	return corpHttp.NewHandler(svc, access), now
}

func corporateGet(
	t *testing.T, h *corpHttp.Handler, actor uuid.UUID, slug string,
) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/tenants/"+slug+"/corporate/overview", nil)
	req = req.WithContext(authn.WithActor(req.Context(), authn.Actor{
		UserID: actor, Email: "cp01@example.com",
	}))
	rec := httptest.NewRecorder()
	router := chi.NewRouter()
	h.TenantRoutes(router)
	router.ServeHTTP(rec, req)
	return rec
}

type corporateOverviewResponse struct {
	Data struct {
		Programs []struct {
			ID          string `json:"id"`
			Name        string `json:"name"`
			Description string `json:"description"`
			State       string `json:"state"`
			CreatedAt   string `json:"createdAt"`
		} `json:"programs"`
		Competencies []struct {
			ID       string `json:"id"`
			Code     string `json:"code"`
			ScaleMin int    `json:"scaleMin"`
			ScaleMax int    `json:"scaleMax"`
		} `json:"competencies"`
		Paths []struct {
			ID        string `json:"id"`
			ProgramID string `json:"programId"`
			Name      string `json:"name"`
			State     string `json:"state"`
			Items     []struct {
				Sequence int     `json:"sequence"`
				Title    string  `json:"title"`
				CourseID *string `json:"courseId"`
				Required bool    `json:"required"`
			} `json:"items"`
		} `json:"paths"`
		Assignments []corporateAssignmentView `json:"assignments"`
	} `json:"data"`
	CorrelationID string `json:"correlationId"`
}

type corporateAssignmentView struct {
	ID                string  `json:"id"`
	PathID            string  `json:"pathId"`
	LearnerUserID     string  `json:"learnerUserId"`
	LearnerName       string  `json:"learnerName"`
	DueAt             string  `json:"dueAt"`
	State             string  `json:"state"`
	CompletionPercent int     `json:"completionPercent"`
	Compliance        string  `json:"compliance"`
	ValidityExpiresAt *string `json:"validityExpiresAt"`
}

func findCorporateAssignment(
	t *testing.T, list []corporateAssignmentView, learner, path uuid.UUID,
) corporateAssignmentView {
	t.Helper()
	var found []corporateAssignmentView
	for _, a := range list {
		if a.LearnerUserID == learner.String() && a.PathID == path.String() {
			found = append(found, a)
		}
	}
	if len(found) != 1 {
		t.Fatalf("assignments for %s/%s = %d, want 1: %#v", learner, path, len(found), list)
	}
	return found[0]
}

func decodeCorporateOverview(t *testing.T, rec *httptest.ResponseRecorder) corporateOverviewResponse {
	t.Helper()
	var out corporateOverviewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode overview %q: %v", rec.Body.String(), err)
	}
	return out
}

// assertOverviewKeys pins the payload to the provisional contract. CP-01's
// groups screen has no group read model, so the overview must not grow one
// silently; onboarding is derived from paths and items instead.
func assertOverviewKeys(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	var body struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode overview keys: %v", err)
	}
	got := make([]string, 0, len(body.Data))
	for key := range body.Data {
		got = append(got, key)
	}
	sort.Strings(got)
	want := []string{"assignments", "competencies", "paths", "programs"}
	if !slices.Equal(got, want) {
		t.Fatalf("overview data keys = %v, want %v", got, want)
	}
}

func TestCorporateOverviewRuntime(t *testing.T) {
	ctx := context.Background()
	pool := openCorporateTestDB(t, ctx)

	suffix := uuid.NewString()[:8]
	tenantA := createTenant(t, ctx, pool.Inner(), "cp-a-"+suffix)
	tenantB := createTenant(t, ctx, pool.Inner(), "cp-b-"+suffix)
	adminA, learnerA, learnerB := uuid.New(), uuid.New(), uuid.New()
	learnerC := uuid.New()
	t.Cleanup(func() {
		_, _ = pool.Inner().Exec(ctx, `DELETE FROM tenants WHERE id IN ($1,$2)`, tenantA, tenantB)
		_, _ = pool.Inner().Exec(ctx, `DELETE FROM users WHERE id IN ($1,$2,$3,$4)`,
			adminA, learnerA, learnerB, learnerC)
	})

	mustExec := func(stmt string, args ...any) {
		t.Helper()
		if _, err := pool.Inner().Exec(ctx, stmt, args...); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	mustExec(`INSERT INTO users(id,email,display_name,password_hash,email_verified) VALUES
		($1,$2,'A Admin','x',true), ($3,$4,'A Learner','x',true),
		($5,$6,'B Learner','x',true), ($7,$8,'C Learner','x',true)`,
		adminA, "cp-admin-"+suffix+"@example.com",
		learnerA, "cp-learner-a-"+suffix+"@example.com",
		learnerB, "cp-learner-b-"+suffix+"@example.com",
		learnerC, "cp-learner-c-"+suffix+"@example.com")

	mustExec(`INSERT INTO memberships(tenant_id,user_id,role,status) VALUES
		($1,$2,'admin','active'), ($1,$3,'learner','active'), ($1,$4,'learner','active'),
		($5,$6,'learner','active')`,
		tenantA, adminA, learnerA, learnerB, tenantB, learnerC)

	programA1, programA2, programB := uuid.New(), uuid.New(), uuid.New()
	mustExec(`INSERT INTO corporate_programs(id,tenant_id,name,description,state) VALUES
		($1,$2,'Safety','Annual safety training','active'),
		($3,$2,'Onboarding','New hire onboarding','active'),
		($4,$5,'Hidden','Other tenant only','active')`,
		programA1, tenantA, programA2, programB, tenantB)

	competencyA := uuid.New()
	mustExec(`INSERT INTO corporate_competencies(id,tenant_id,code,name,scale_min,scale_max)
		VALUES ($1,$2,'C1','Communication',1,5)`, competencyA, tenantA)

	pathA, pathA2, pathB := uuid.New(), uuid.New(), uuid.New()
	mustExec(`INSERT INTO corporate_paths(id,tenant_id,program_id,name,validity_days,state) VALUES
		($1,$2,$3,'Core',30,'active'),
		($4,$2,$5,'SOP',0,'active'),
		($6,$7,$8,'Hidden path',0,'active')`,
		pathA, tenantA, programA1, pathA2, programA2, pathB, tenantB, programB)

	courseA := uuid.New()
	mustExec(`INSERT INTO courses(id,tenant_id,title,status) VALUES ($1,$2,'Safety 101','published')`,
		courseA, tenantA)
	mustExec(`INSERT INTO corporate_path_items(tenant_id,path_id,sequence,title,course_id,required) VALUES
		($1,$2,1,'Watch the safety video',$3,true),
		($1,$2,2,'Read the handbook',NULL,false)`, tenantA, pathA, courseA)

	futureDue := time.Date(2026, 8, 12, 9, 0, 0, 0, time.UTC)
	pastDue := time.Date(2026, 8, 9, 9, 0, 0, 0, time.UTC)
	mustExec(`INSERT INTO corporate_assignments
		(id,tenant_id,path_id,learner_user_id,due_at,state,assigned_by) VALUES
		($1,$2,$3,$4,$5,'assigned',$6),
		($7,$2,$8,$9,$10,'assigned',$6),
		($11,$2,$12,$13,$14,'revoked',$6),
		($15,$16,$17,$18,$19,'assigned',$6)`,
		uuid.New(), tenantA, pathA, learnerA, futureDue, adminA,
		uuid.New(), pathA, learnerB, pastDue,
		uuid.New(), pathA2, learnerB, futureDue,
		uuid.New(), tenantB, pathB, learnerC, futureDue)

	// Learning rows that feed the completion projection for learner A only.
	sectionA := uuid.New()
	mustExec(`INSERT INTO course_sections(id,tenant_id,course_id,position,title)
		VALUES ($1,$2,$3,0,'Week 1')`, sectionA, tenantA, courseA)
	lessonA := uuid.New()
	mustExec(`INSERT INTO course_lessons(id,tenant_id,course_id,section_id,position,title,required)
		VALUES ($1,$2,$3,$4,0,'Video',true)`, lessonA, tenantA, courseA, sectionA)
	versionA := uuid.New()
	mustExec(`INSERT INTO course_versions(id,tenant_id,course_id,version,content)
		VALUES ($1,$2,$3,1,'{"sections":[]}'::jsonb)`, versionA, tenantA, courseA)
	offeringA := uuid.New()
	seedOffering(t, ctx, pool.Inner(), offeringA, tenantA, courseA, versionA)
	enrollmentA := uuid.New()
	mustExec(`INSERT INTO course_enrollments(id,tenant_id,offering_id,learner_user_id,learner_email,state)
		VALUES ($1,$2,$3,$4,$5,'enrolled')`,
		enrollmentA, tenantA, offeringA, learnerA, "cp-learner-a-"+suffix+"@example.com")
	mustExec(`INSERT INTO lesson_progress(id,tenant_id,enrollment_id,lesson_id,state,completed_at)
		VALUES ($1,$2,$3,$4,'completed','2026-08-08T12:00:00Z')`,
		uuid.New(), tenantA, enrollmentA, lessonA)

	// RLS is the defense in depth behind the explicit tenant predicates.
	err := pool.Do(ctx, db.Scope{ActorID: adminA, TenantID: tenantA}, func(exec db.Executor) error {
		var role string
		var rlsActive bool
		if err := exec.QueryRow(ctx, `SELECT current_user, row_security_active('corporate_programs'::regclass)`).
			Scan(&role, &rlsActive); err != nil {
			return err
		}
		if role != appTestRole || !rlsActive {
			t.Errorf("request role=%q, RLS active=%t; want %q with RLS", role, rlsActive, appTestRole)
		}
		var programs, hidden int
		if err := exec.QueryRow(ctx, `SELECT count(*) FROM corporate_programs`).Scan(&programs); err != nil {
			return err
		}
		if err := exec.QueryRow(ctx, `SELECT count(*) FROM corporate_programs WHERE name = 'Hidden'`).
			Scan(&hidden); err != nil {
			return err
		}
		if programs != 2 || hidden != 0 {
			t.Errorf("scope A programs=%d hidden=%d; want 2 and 0", programs, hidden)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("RLS read: %v", err)
	}
	crossErr := pool.Do(ctx, db.Scope{ActorID: adminA, TenantID: tenantA}, func(exec db.Executor) error {
		_, err := exec.Exec(ctx, `INSERT INTO corporate_programs(id,tenant_id,name) VALUES ($1,$2,'Cross')`,
			uuid.New(), tenantB)
		return err
	})
	if crossErr == nil {
		t.Fatal("cross-tenant program insert should be rejected by WITH CHECK")
	}

	h, _ := newCorporateHandler(t, pool, true, corporateAccess{
		tenantID: tenantA, preset: "corporate",
		roles: map[uuid.UUID]string{learnerA: "learner", learnerB: "learner"},
	})

	rec := corporateGet(t, h, adminA, "cp-a-"+suffix)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin overview got %d: %s", rec.Code, rec.Body)
	}
	out := decodeCorporateOverview(t, rec)
	if out.CorrelationID == "" {
		t.Error("success envelope is missing correlationId")
	}
	assertOverviewKeys(t, rec)
	if len(out.Data.Programs) != 2 || out.Data.Programs[0].Name != "Onboarding" ||
		out.Data.Programs[1].Name != "Safety" {
		t.Fatalf("programs = %#v, want Onboarding then Safety", out.Data.Programs)
	}
	if len(out.Data.Competencies) != 1 || out.Data.Competencies[0].Code != "C1" ||
		out.Data.Competencies[0].ScaleMin != 1 || out.Data.Competencies[0].ScaleMax != 5 {
		t.Fatalf("competencies = %#v", out.Data.Competencies)
	}
	if len(out.Data.Paths) != 2 || out.Data.Paths[0].Name != "Core" || out.Data.Paths[1].Name != "SOP" {
		t.Fatalf("paths = %#v, want Core then SOP", out.Data.Paths)
	}
	core := out.Data.Paths[0]
	if len(core.Items) != 2 || core.Items[0].Title != "Watch the safety video" ||
		core.Items[0].CourseID == nil || !core.Items[0].Required ||
		core.Items[1].CourseID != nil || core.Items[1].Required {
		t.Fatalf("path items = %#v", core.Items)
	}
	if len(out.Data.Assignments) != 3 {
		t.Fatalf("admin assignments = %d, want 3", len(out.Data.Assignments))
	}
	own := findCorporateAssignment(t, out.Data.Assignments, learnerA, pathA)
	if own.CompletionPercent != 100 || own.Compliance != "pending" || own.ValidityExpiresAt == nil ||
		own.LearnerName != "A Learner" {
		t.Fatalf("learner A view = %#v", own)
	}
	expiry, err := time.Parse(time.RFC3339, *own.ValidityExpiresAt)
	if err != nil || !expiry.Equal(time.Date(2026, 9, 7, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("validityExpiresAt = %v (parse %v), want 2026-09-07T12:00:00Z",
			own.ValidityExpiresAt, err)
	}
	overdue := findCorporateAssignment(t, out.Data.Assignments, learnerB, pathA)
	if overdue.CompletionPercent != 0 || overdue.Compliance != "overdue" || overdue.ValidityExpiresAt != nil {
		t.Fatalf("learner B Core view = %#v", overdue)
	}
	revoked := findCorporateAssignment(t, out.Data.Assignments, learnerB, pathA2)
	if revoked.Compliance != "revoked" || revoked.State != "revoked" {
		t.Fatalf("revoked view = %#v", revoked)
	}

	learnerRec := corporateGet(t, h, learnerA, "cp-a-"+suffix)
	if learnerRec.Code != http.StatusOK {
		t.Fatalf("learner overview got %d: %s", learnerRec.Code, learnerRec.Body)
	}
	learnerOut := decodeCorporateOverview(t, learnerRec)
	if len(learnerOut.Data.Assignments) != 1 ||
		learnerOut.Data.Assignments[0].LearnerUserID != learnerA.String() {
		t.Fatalf("learner saw %#v", learnerOut.Data.Assignments)
	}
	learnerBRec := corporateGet(t, h, learnerB, "cp-a-"+suffix)
	if learnerBRec.Code != http.StatusOK {
		t.Fatalf("learner B overview got %d: %s", learnerBRec.Code, learnerBRec.Body)
	}
	learnerBOut := decodeCorporateOverview(t, learnerBRec)
	if len(learnerBOut.Data.Assignments) != 2 {
		t.Fatalf("learner B saw %#v", learnerBOut.Data.Assignments)
	}

	otherHandler, _ := newCorporateHandler(t, pool, true, corporateAccess{
		tenantID: tenantB, preset: "corporate",
	})
	otherRec := corporateGet(t, otherHandler, adminA, "cp-b-"+suffix)
	if otherRec.Code != http.StatusOK {
		t.Fatalf("cross-tenant overview got %d: %s", otherRec.Code, otherRec.Body)
	}
	other := decodeCorporateOverview(t, otherRec)
	if len(other.Data.Programs) != 1 || other.Data.Programs[0].Name != "Hidden" ||
		len(other.Data.Paths) != 1 || other.Data.Paths[0].Name != "Hidden path" ||
		len(other.Data.Assignments) != 1 || other.Data.Assignments[0].LearnerUserID != learnerC.String() {
		t.Fatalf("cross-tenant overview = %#v", other.Data)
	}

	finance, _ := newCorporateHandler(t, pool, true, corporateAccess{
		tenantID: tenantA, preset: "corporate", fixed: "finance",
	})
	if rec := corporateGet(t, finance, adminA, "cp-a-"+suffix); rec.Code != http.StatusForbidden {
		t.Fatalf("finance overview got %d, want 403", rec.Code)
	}
	wrongPreset, _ := newCorporateHandler(t, pool, true, corporateAccess{
		tenantID: tenantA, preset: "community",
	})
	if rec := corporateGet(t, wrongPreset, adminA, "cp-a-"+suffix); rec.Code != http.StatusForbidden {
		t.Fatalf("community preset overview got %d, want 403", rec.Code)
	}
	disabled, _ := newCorporateHandler(t, pool, false, corporateAccess{
		tenantID: tenantA, preset: "corporate",
	})
	if rec := corporateGet(t, disabled, adminA, "cp-a-"+suffix); rec.Code != http.StatusForbidden {
		t.Fatalf("disabled entitlement overview got %d, want 403", rec.Code)
	}
	req := httptest.NewRequest(http.MethodGet, "/tenants/cp-a-"+suffix+"/corporate/overview", nil)
	rec = httptest.NewRecorder()
	router := chi.NewRouter()
	h.TenantRoutes(router)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("unauthenticated overview got %d, want 403", rec.Code)
	}
}
