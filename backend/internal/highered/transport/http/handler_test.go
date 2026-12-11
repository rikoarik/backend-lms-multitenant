package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	heApp "github.com/dexotic/dexotic-lms/backend/internal/highered/application"
	heDomain "github.com/dexotic/dexotic-lms/backend/internal/highered/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

var tenantID = uuid.MustParse("22222222-2222-2222-2222-222222222222")

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

type fakeTx struct{}

func (fakeTx) Do(_ context.Context, _ db.Scope, fn func(db.Executor) error) error { return fn(nil) }

type fakeGate struct{ on bool }

func (g fakeGate) LearningEnabled(_ context.Context, _, _ uuid.UUID) (bool, error) { return g.on, nil }

type fakeAccessor struct {
	preset string
	fixed  string
	roles  map[uuid.UUID]string
}

func (a fakeAccessor) WorkspaceAccess(_ context.Context, actor authn.Actor, slug string) (heApp.WorkspaceAccess, error) {
	preset, role := a.preset, a.fixed
	if preset == "" {
		preset = "higher_ed"
	}
	if role == "" {
		role = "admin"
	}
	if a.roles != nil {
		if r, ok := a.roles[actor.UserID]; ok {
			role = r
		}
	}
	return heApp.WorkspaceAccess{
		TenantID: tenantID, TenantSlug: slug, TenantName: "Universitas Nusantara",
		Preset: preset, Lifecycle: "active", Role: role,
	}, nil
}

// ---------------------------------------------------------------------------
// In-memory repositories
// ---------------------------------------------------------------------------

type memStore struct {
	programs  map[uuid.UUID]*heDomain.Program
	curricula map[uuid.UUID]*heDomain.CurriculumCourse
	semesters map[uuid.UUID]*heDomain.Semester
	offerings map[uuid.UUID]*heDomain.Offering
	krs       map[uuid.UUID]*heDomain.KRS
	results   map[uuid.UUID][]heDomain.SemesterResult
	names     map[uuid.UUID]string
}

func newStore() *memStore {
	return &memStore{
		programs:  map[uuid.UUID]*heDomain.Program{},
		curricula: map[uuid.UUID]*heDomain.CurriculumCourse{},
		semesters: map[uuid.UUID]*heDomain.Semester{},
		offerings: map[uuid.UUID]*heDomain.Offering{},
		krs:       map[uuid.UUID]*heDomain.KRS{},
		results:   map[uuid.UUID][]heDomain.SemesterResult{},
		names:     map[uuid.UUID]string{},
	}
}

type memFactory struct{ store *memStore }

func (f memFactory) For(db.Executor) heApp.Repos { return memRepos{f.store} }

type memRepos struct{ s *memStore }

func (r memRepos) Programs() heApp.ProgramRepo      { return memPrograms{r.s} }
func (r memRepos) Curriculum() heApp.CurriculumRepo { return memCurriculum{r.s} }
func (r memRepos) Semesters() heApp.SemesterRepo    { return memSemesters{r.s} }
func (r memRepos) Offerings() heApp.OfferingRepo    { return memOfferings{r.s} }
func (r memRepos) KRS() heApp.KRSRepo               { return memKRS{r.s} }
func (r memRepos) Results() heApp.ResultRepo        { return memResults{r.s} }

func notFound(what string) error { return apperror.New(apperror.CodeNotFound, what+" not found") }

type memPrograms struct{ s *memStore }

func (m memPrograms) List(_ context.Context, tid uuid.UUID) ([]heDomain.Program, error) {
	out := []heDomain.Program{}
	for _, p := range m.s.programs {
		if p.TenantID == tid {
			out = append(out, *p)
		}
	}
	return out, nil
}

func (m memPrograms) Get(_ context.Context, tid, id uuid.UUID) (*heDomain.Program, error) {
	p, ok := m.s.programs[id]
	if !ok || p.TenantID != tid {
		return nil, notFound("program")
	}
	return p, nil
}

func (m memPrograms) Create(_ context.Context, p *heDomain.Program) error {
	copied := *p
	m.s.programs[p.ID] = &copied
	return nil
}

type memCurriculum struct{ s *memStore }

func (m memCurriculum) List(_ context.Context, tid, programID uuid.UUID) ([]heDomain.CurriculumCourse, error) {
	out := []heDomain.CurriculumCourse{}
	for _, c := range m.s.curricula {
		if c.TenantID == tid && c.ProgramID == programID {
			out = append(out, *c)
		}
	}
	return out, nil
}

func (m memCurriculum) Get(_ context.Context, tid, id uuid.UUID) (*heDomain.CurriculumCourse, error) {
	c, ok := m.s.curricula[id]
	if !ok || c.TenantID != tid {
		return nil, notFound("curriculum course")
	}
	return c, nil
}

func (m memCurriculum) Create(_ context.Context, c *heDomain.CurriculumCourse) error {
	copied := *c
	m.s.curricula[c.ID] = &copied
	return nil
}

type memSemesters struct{ s *memStore }

func (m memSemesters) List(_ context.Context, tid uuid.UUID, programID *uuid.UUID) ([]heDomain.Semester, error) {
	out := []heDomain.Semester{}
	for _, sem := range m.s.semesters {
		if sem.TenantID != tid {
			continue
		}
		if programID != nil && sem.ProgramID != *programID {
			continue
		}
		out = append(out, *sem)
	}
	return out, nil
}

func (m memSemesters) Get(_ context.Context, tid, id uuid.UUID) (*heDomain.Semester, error) {
	sem, ok := m.s.semesters[id]
	if !ok || sem.TenantID != tid {
		return nil, notFound("semester")
	}
	return sem, nil
}

func (m memSemesters) Create(_ context.Context, sem *heDomain.Semester) error {
	copied := *sem
	m.s.semesters[sem.ID] = &copied
	return nil
}

func (m memSemesters) Transition(_ context.Context, tid, id uuid.UUID, from, to, reason string, _ time.Time) error {
	sem, err := m.Get(context.Background(), tid, id)
	if err != nil {
		return err
	}
	if sem.State != from {
		return apperror.New(apperror.CodeConflict, "semester state changed")
	}
	sem.State = to
	if to == heDomain.SemesterOpen {
		sem.ReopenedReason = reason
	}
	return nil
}

type memOfferings struct{ s *memStore }

func (m memOfferings) List(_ context.Context, tid, semesterID uuid.UUID) ([]heDomain.Offering, error) {
	out := []heDomain.Offering{}
	for _, o := range m.s.offerings {
		if o.TenantID == tid && o.SemesterID == semesterID {
			out = append(out, *o)
		}
	}
	return out, nil
}

func (m memOfferings) Get(_ context.Context, tid, id uuid.UUID) (*heDomain.Offering, error) {
	o, ok := m.s.offerings[id]
	if !ok || o.TenantID != tid {
		return nil, notFound("offering")
	}
	return o, nil
}

func (m memOfferings) Create(_ context.Context, o *heDomain.Offering) error {
	copied := *o
	m.s.offerings[o.ID] = &copied
	return nil
}

type memKRS struct{ s *memStore }

func (m memKRS) ListBySemester(_ context.Context, tid, semesterID uuid.UUID) ([]heDomain.KRS, error) {
	out := []heDomain.KRS{}
	for _, k := range m.s.krs {
		if k.TenantID == tid && k.SemesterID == semesterID {
			out = append(out, *k)
		}
	}
	return out, nil
}

func (m memKRS) Get(_ context.Context, tid, id uuid.UUID) (*heDomain.KRS, error) {
	k, ok := m.s.krs[id]
	if !ok || k.TenantID != tid {
		return nil, notFound("study plan")
	}
	return k, nil
}

func (m memKRS) GetForLearner(_ context.Context, tid, semesterID, learnerID uuid.UUID) (*heDomain.KRS, error) {
	for _, k := range m.s.krs {
		if k.TenantID == tid && k.SemesterID == semesterID && k.LearnerUserID == learnerID {
			k.LearnerName = m.s.names[k.LearnerUserID]
			return k, nil
		}
	}
	return nil, notFound("study plan")
}

func (m memKRS) Save(_ context.Context, tid uuid.UUID, k *heDomain.KRS) error {
	for _, existing := range m.s.krs {
		if existing.TenantID == tid && existing.SemesterID == k.SemesterID && existing.LearnerUserID == k.LearnerUserID {
			k.ID = existing.ID
			existing.TotalSKS = k.TotalSKS
			existing.Note = k.Note
			existing.Items = k.Items
			return nil
		}
	}
	copied := *k
	m.s.krs[k.ID] = &copied
	return nil
}

func (m memKRS) Transition(_ context.Context, tid, id uuid.UUID, from, to string, actorID uuid.UUID, reason string, at time.Time) error {
	k, err := m.Get(context.Background(), tid, id)
	if err != nil {
		return err
	}
	if k.State != from {
		return apperror.New(apperror.CodeConflict, "study plan state changed")
	}
	k.State = to
	k.DecisionReason = reason
	if to == heDomain.KRSApproved || to == heDomain.KRSRejected {
		k.DecidedAt = &at
	}
	return nil
}

type memResults struct{ s *memStore }

func (m memResults) SemesterResults(_ context.Context, _, semesterID, learnerID uuid.UUID) ([]heDomain.SemesterResult, error) {
	approved := false
	for _, k := range m.s.krs {
		if k.SemesterID == semesterID && k.LearnerUserID == learnerID && k.State == heDomain.KRSApproved {
			approved = true
		}
	}
	if !approved {
		return []heDomain.SemesterResult{}, nil
	}
	out := []heDomain.SemesterResult{}
	out = append(out, m.s.results[learnerID]...)
	return out, nil
}

func (m memResults) TranscriptRows(_ context.Context, _, programID, learnerID uuid.UUID) ([]heDomain.TranscriptRow, error) {
	out := []heDomain.TranscriptRow{}
	for _, sem := range m.s.semesters {
		if sem.ProgramID != programID {
			continue
		}
		for _, k := range m.s.krs {
			if k.SemesterID != sem.ID || k.LearnerUserID != learnerID || k.State != heDomain.KRSApproved {
				continue
			}
			out = append(out, heDomain.TranscriptRow{
				SemesterCode: sem.Code, SemesterName: sem.Name, TotalSKS: k.TotalSKS,
				Results: m.s.results[learnerID], Scale: sem.GradingScale,
			})
		}
	}
	return out, nil
}

func (m memResults) LearnerName(_ context.Context, _, learnerID uuid.UUID) (string, error) {
	return m.s.names[learnerID], nil
}

// ---------------------------------------------------------------------------
// Harness
// ---------------------------------------------------------------------------

type harness struct {
	store *memStore
	svc   *heApp.Service
	h     *Handler
	now   time.Time
}

func newHarness(t *testing.T, gate bool, accessor fakeAccessor) *harness {
	t.Helper()
	store := newStore()
	now := time.Date(2026, 8, 10, 9, 0, 0, 0, time.UTC)
	svc := heApp.NewService(memFactory{store}, fakeTx{}, fixedClock{now: now}, fakeGate{on: gate})
	if accessor.roles == nil {
		accessor.roles = map[uuid.UUID]string{}
	}
	return &harness{store: store, svc: svc, h: NewHandler(svc, accessor), now: now}
}

func (h *harness) doAs(t *testing.T, userID uuid.UUID, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(authn.WithActor(req.Context(), authn.Actor{UserID: userID, Email: "user@example.com"}))
	rec := httptest.NewRecorder()
	router := chi.NewRouter()
	h.h.TenantRoutes(router)
	router.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode envelope %q: %v", rec.Body.String(), err)
	}
	var out T
	if err := json.Unmarshal(envelope.Data, &out); err != nil {
		t.Fatalf("decode data %q: %v", string(envelope.Data), err)
	}
	return out
}

// ---------------------------------------------------------------------------
// Tests
// ---------------------------------------------------------------------------

func TestAcademicGatesByPresetAndEntitlement(t *testing.T) {
	admin := uuid.New()
	h := newHarness(t, true, fakeAccessor{})
	if rec := h.doAs(t, admin, http.MethodGet, "/tenants/acme/higher-education/academic", nil); rec.Code != http.StatusOK {
		t.Fatalf("academic got %d: %s", rec.Code, rec.Body)
	}
	off := newHarness(t, false, fakeAccessor{})
	if rec := off.doAs(t, admin, http.MethodGet, "/tenants/acme/higher-education/academic", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("disabled entitlement got %d, want 403", rec.Code)
	}
	wrong := newHarness(t, true, fakeAccessor{preset: "corporate"})
	if rec := wrong.doAs(t, admin, http.MethodGet, "/tenants/acme/higher-education/academic", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("wrong preset got %d, want 403", rec.Code)
	}
	learner := newHarness(t, true, fakeAccessor{fixed: "learner"})
	if rec := learner.doAs(t, admin, http.MethodGet, "/tenants/acme/higher-education/academic", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("learner academic setup got %d, want 403", rec.Code)
	}
}

func TestHEAcademicSetupRolesInEmptyWorkspace(t *testing.T) {
	const path = "/tenants/acme/higher-education/academic/setup"
	actor := uuid.New()
	for _, tc := range []struct {
		name     string
		access   fakeAccessor
		learning bool
		want     int
	}{
		{"owner", fakeAccessor{fixed: heDomain.RoleOwner}, true, http.StatusOK},
		{"admin", fakeAccessor{fixed: heDomain.RoleAdmin}, true, http.StatusOK},
		{"instructor", fakeAccessor{fixed: heDomain.RoleInstructor}, true, http.StatusForbidden},
		{"branch admin", fakeAccessor{fixed: heDomain.RoleBranchAdmin}, true, http.StatusForbidden},
		{"learner", fakeAccessor{fixed: heDomain.RoleLearner}, true, http.StatusForbidden},
		{"disabled learning", fakeAccessor{fixed: heDomain.RoleOwner}, false, http.StatusForbidden},
		{"wrong preset", fakeAccessor{preset: "corporate", fixed: heDomain.RoleAdmin}, true, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t, tc.learning, tc.access)
			rec := h.doAs(t, actor, http.MethodGet, path, nil)
			if rec.Code != tc.want {
				t.Fatalf("setup got %d, want %d: %s", rec.Code, tc.want, rec.Body)
			}
			if tc.want == http.StatusOK {
				got := decode[academicResponse](t, rec)
				if got.Programs == nil || got.Semesters == nil || len(got.Programs)+len(got.Semesters) != 0 {
					t.Fatalf("expected empty arrays, got %s", rec.Body)
				}
				return
			}
			var envelope map[string]json.RawMessage
			if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
				t.Fatalf("decode denial: %v", err)
			}
			if _, ok := envelope["data"]; ok {
				t.Fatalf("denial returned academic data: %s", rec.Body)
			}
		})
	}
}

func TestHEAcademicReadRoles(t *testing.T) {
	owner, admin := uuid.New(), uuid.New()
	instructor, branchAdmin, learner := uuid.New(), uuid.New(), uuid.New()
	h := newHarness(t, true, fakeAccessor{roles: map[uuid.UUID]string{
		owner:       heDomain.RoleOwner,
		instructor:  heDomain.RoleInstructor,
		branchAdmin: heDomain.RoleBranchAdmin,
		learner:     heDomain.RoleLearner,
	}})

	rec := h.doAs(t, admin, http.MethodPost, "/tenants/acme/higher-education/programs", map[string]any{
		"code": "IF", "name": "Informatics", "semesterCount": 8,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("seed program got %d: %s", rec.Code, rec.Body)
	}
	academic := "/tenants/acme/higher-education/academic"
	programID := decode[programDTO](t, rec).ID
	curriculum := "/tenants/acme/higher-education/programs/" + programID + "/curriculum"

	setup := h.doAs(t, owner, http.MethodGet, academic+"/setup", nil)
	if setup.Code != http.StatusOK {
		t.Fatalf("populated setup got %d: %s", setup.Code, setup.Body)
	}
	if programs := decode[academicResponse](t, setup).Programs; len(programs) != 1 || programs[0].ID != programID {
		t.Fatalf("setup did not return the configured program: %s", setup.Body)
	}

	cases := []struct {
		name string
		user uuid.UUID
		path string
		want int
	}{
		{"owner academic", owner, academic, http.StatusOK},
		{"admin academic", admin, academic, http.StatusOK},
		{"branch admin academic", branchAdmin, academic, http.StatusOK},
		{"instructor academic for HE-02/03", instructor, academic, http.StatusOK},
		{"learner academic", learner, academic, http.StatusForbidden},
		{"owner curriculum", owner, curriculum, http.StatusOK},
		{"admin curriculum", admin, curriculum, http.StatusOK},
		{"branch admin curriculum", branchAdmin, curriculum, http.StatusForbidden},
		{"instructor curriculum", instructor, curriculum, http.StatusForbidden},
		{"learner curriculum", learner, curriculum, http.StatusForbidden},
	}
	for _, tc := range cases {
		if rec := h.doAs(t, tc.user, http.MethodGet, tc.path, nil); rec.Code != tc.want {
			t.Fatalf("%s got %d, want %d: %s", tc.name, rec.Code, tc.want, rec.Body)
		}
	}
}

func TestFullSemesterFlowFromProgramToTranscript(t *testing.T) {
	admin := uuid.New()
	learner := uuid.New()
	h := newHarness(t, true, fakeAccessor{})
	h.h.workspaces.(fakeAccessor).roles[learner] = "learner"
	h.store.names[learner] = "Ayu"

	rec := h.doAs(t, admin, http.MethodPost, "/tenants/acme/higher-education/programs", map[string]any{
		"code": "IF", "name": "Informatics", "degreeLevel": "S1", "totalCredits": 144, "semesterCount": 8,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create program got %d: %s", rec.Code, rec.Body)
	}
	program := decode[programDTO](t, rec)

	rec = h.doAs(t, admin, http.MethodPost, "/tenants/acme/higher-education/programs/"+program.ID+"/curriculum", map[string]any{
		"code": "IF101", "title": "Algorithms", "sks": 3, "semesterIndex": 1, "required": true,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("curriculum got %d: %s", rec.Code, rec.Body)
	}
	curriculum := decode[curriculumDTO](t, rec)
	if curriculum.SKS != 3 {
		t.Fatalf("curriculum SKS = %d, want 3", curriculum.SKS)
	}

	rec = h.doAs(t, admin, http.MethodPost, "/tenants/acme/higher-education/semesters", map[string]any{
		"programId": program.ID, "code": "2026-1", "name": "Semester 1",
		"startsAt": "2026-08-01", "endsAt": "2026-12-20", "maxSks": 6,
		"gradingScale": []map[string]any{{"min": 85, "label": "A"}, {"min": 70, "label": "B"}},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create semester got %d: %s", rec.Code, rec.Body)
	}
	semester := decode[semesterDTO](t, rec)
	if semester.State != heDomain.SemesterDraft {
		t.Fatalf("semester state = %q, want draft", semester.State)
	}

	// A draft semester must refuse study plans.
	rec = h.doAs(t, learner, http.MethodPost, "/tenants/acme/higher-education/krs", map[string]any{
		"semesterId": semester.ID, "offeringIds": []string{uuid.NewString()},
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("KRS in draft semester got %d, want 409", rec.Code)
	}

	rec = h.doAs(t, admin, http.MethodPost, "/tenants/acme/higher-education/semesters/"+semester.ID+"/transition", map[string]any{"to": "open"})
	if rec.Code != http.StatusOK {
		t.Fatalf("open semester got %d: %s", rec.Code, rec.Body)
	}

	rec = h.doAs(t, admin, http.MethodPost, "/tenants/acme/higher-education/semesters/"+semester.ID+"/offerings", map[string]any{
		"curriculumCourseId": curriculum.ID, "capacity": 40,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create offering got %d: %s", rec.Code, rec.Body)
	}
	offering := decode[offeringDTO](t, rec)
	if offering.SKS != 3 || offering.Code != "IF101" {
		t.Fatalf("offering must inherit the institution SKS and code, got %#v", offering)
	}

	rec = h.doAs(t, learner, http.MethodPost, "/tenants/acme/higher-education/krs", map[string]any{
		"semesterId": semester.ID, "offeringIds": []string{offering.ID},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("save KRS got %d: %s", rec.Code, rec.Body)
	}
	krs := decode[krsDTO](t, rec)
	if krs.TotalSKS != 3 || krs.State != heDomain.KRSSubmitted {
		t.Fatalf("unexpected KRS %#v", krs)
	}

	// A learner cannot approve their own plan.
	rec = h.doAs(t, learner, http.MethodPost, "/tenants/acme/higher-education/krs/"+krs.ID+"/decision", map[string]any{"approve": true})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("learner decision got %d, want 403", rec.Code)
	}

	rec = h.doAs(t, admin, http.MethodPost, "/tenants/acme/higher-education/krs/"+krs.ID+"/decision", map[string]any{"approve": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("approve KRS got %d: %s", rec.Code, rec.Body)
	}

	score := 88
	h.store.results[learner] = []heDomain.SemesterResult{{
		OfferingID: uuid.MustParse(offering.ID), Code: "IF101", Title: "Algorithms", SKS: 3, ScorePercent: &score,
	}}

	rec = h.doAs(t, learner, http.MethodGet, "/tenants/acme/higher-education/semesters/"+semester.ID+"/khs", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("KHS got %d: %s", rec.Code, rec.Body)
	}
	khs := decode[khsResponse](t, rec)
	if khs.TotalSKS != 3 || khs.Measured != 1 || khs.Results[0].Grade != "A" {
		t.Fatalf("unexpected KHS %#v", khs)
	}

	rec = h.doAs(t, admin, http.MethodGet, "/tenants/acme/higher-education/transcript?programId="+program.ID+"&learnerId="+learner.String()+"&format=csv", nil)
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), "semester_code") {
		t.Fatalf("transcript CSV got %d: %s", rec.Code, rec.Body)
	}
	if !strings.Contains(rec.Body.String(), "IF101,Algorithms,3,88,A") {
		t.Fatalf("transcript row missing: %s", rec.Body)
	}
}

func TestKRSRejectsOverCeilingAndForeignOffering(t *testing.T) {
	admin := uuid.New()
	learner := uuid.New()
	h := newHarness(t, true, fakeAccessor{})
	program, semester := h.seedOpenSemester(t, admin, 4)
	_ = program

	otherProgram, otherSemester := h.seedOpenSemester(t, admin, 24)
	_ = otherProgram
	foreign := h.seedOffering(t, admin, otherSemester, 3)

	rec := h.doAs(t, learner, http.MethodPost, "/tenants/acme/higher-education/krs", map[string]any{
		"semesterId": semester.ID, "offeringIds": []string{foreign.ID},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("foreign offering got %d, want 400: %s", rec.Code, rec.Body)
	}

	a := h.seedOffering(t, admin, semester, 3)
	b := h.seedOffering(t, admin, semester, 3)
	rec = h.doAs(t, learner, http.MethodPost, "/tenants/acme/higher-education/krs", map[string]any{
		"semesterId": semester.ID, "offeringIds": []string{a.ID, b.ID},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("over-ceiling KRS got %d, want 400: %s", rec.Code, rec.Body)
	}
}

func TestSemesterReopenRequiresReason(t *testing.T) {
	admin := uuid.New()
	h := newHarness(t, true, fakeAccessor{})
	_, semester := h.seedOpenSemester(t, admin, 24)
	if rec := h.doAs(t, admin, http.MethodPost, "/tenants/acme/higher-education/semesters/"+semester.ID+"/transition", map[string]any{"to": "closed"}); rec.Code != http.StatusOK {
		t.Fatalf("close got %d: %s", rec.Code, rec.Body)
	}
	rec := h.doAs(t, admin, http.MethodPost, "/tenants/acme/higher-education/semesters/"+semester.ID+"/transition", map[string]any{"to": "open"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("reopen without reason got %d, want 400", rec.Code)
	}
	rec = h.doAs(t, admin, http.MethodPost, "/tenants/acme/higher-education/semesters/"+semester.ID+"/transition", map[string]any{"to": "open", "reason": "grade correction"})
	if rec.Code != http.StatusOK {
		t.Fatalf("reopen with reason got %d: %s", rec.Code, rec.Body)
	}
}

func TestUnknownFieldRejected(t *testing.T) {
	h := newHarness(t, true, fakeAccessor{})
	rec := h.doAs(t, uuid.New(), http.MethodPost, "/tenants/acme/higher-education/programs", map[string]any{
		"code": "IF", "name": "Informatics", "surprise": true,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field got %d, want 400", rec.Code)
	}
}

// ---------------------------------------------------------------------------
// Seed helpers
// ---------------------------------------------------------------------------

func (h *harness) seedOpenSemester(t *testing.T, actor uuid.UUID, maxSKS int) (programDTO, semesterDTO) {
	t.Helper()
	rec := h.doAs(t, actor, http.MethodPost, "/tenants/acme/higher-education/programs", map[string]any{
		"code": "P" + uuid.NewString()[:6], "name": "Program", "semesterCount": 8,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("seed program got %d: %s", rec.Code, rec.Body)
	}
	program := decode[programDTO](t, rec)
	rec = h.doAs(t, actor, http.MethodPost, "/tenants/acme/higher-education/semesters", map[string]any{
		"programId": program.ID, "code": "S" + uuid.NewString()[:6], "name": "Semester",
		"startsAt": "2026-08-01", "endsAt": "2026-12-20", "maxSks": maxSKS,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("seed semester got %d: %s", rec.Code, rec.Body)
	}
	semester := decode[semesterDTO](t, rec)
	rec = h.doAs(t, actor, http.MethodPost, "/tenants/acme/higher-education/semesters/"+semester.ID+"/transition", map[string]any{"to": "open"})
	if rec.Code != http.StatusOK {
		t.Fatalf("seed open got %d: %s", rec.Code, rec.Body)
	}
	return program, semester
}

func (h *harness) seedOffering(t *testing.T, actor uuid.UUID, semester semesterDTO, sks int) offeringDTO {
	t.Helper()
	rec := h.doAs(t, actor, http.MethodPost, "/tenants/acme/higher-education/semesters/"+semester.ID+"/offerings", map[string]any{
		"code": "C" + uuid.NewString()[:6], "title": "Course", "sks": sks, "capacity": 10,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("seed offering got %d: %s", rec.Code, rec.Body)
	}
	return decode[offeringDTO](t, rec)
}
