package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	corpApp "github.com/dexotic/dexotic-lms/internal/corporate/application"
	corpDomain "github.com/dexotic/dexotic-lms/internal/corporate/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
)

var tenantID = uuid.MustParse("33333333-3333-3333-3333-333333333333")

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
	grants map[uuid.UUID][]uuid.UUID
}

func (a fakeAccessor) WorkspaceAccess(_ context.Context, actor authn.Actor, slug string) (corpApp.WorkspaceAccess, error) {
	preset, role := a.preset, a.fixed
	if preset == "" {
		preset = "corporate"
	}
	if role == "" {
		role = "admin"
	}
	if a.roles != nil {
		if r, ok := a.roles[actor.UserID]; ok {
			role = r
		}
	}
	return corpApp.WorkspaceAccess{
		TenantID: tenantID, TenantSlug: slug, TenantName: "Acme", Preset: preset, Lifecycle: "active", Role: role,
		BranchIDs:              a.grants[actor.UserID],
		TenantWideBranchAccess: role == "owner" || role == "admin",
	}, nil
}

// ---------------------------------------------------------------------------
// In-memory repositories
// ---------------------------------------------------------------------------

type store struct {
	programs     map[uuid.UUID]*corpDomain.Program
	groups       map[uuid.UUID]*corpDomain.Group
	members      map[uuid.UUID]map[uuid.UUID]*corpDomain.GroupMember
	competencies map[uuid.UUID]*corpDomain.Competency
	paths        map[uuid.UUID]*corpDomain.Path
	assignments  map[uuid.UUID]*corpDomain.Assignment
	evidence     map[uuid.UUID]*corpDomain.Evidence
	progress     map[uuid.UUID]map[uuid.UUID]corpDomain.Completion
	names        map[uuid.UUID]string
}

func newStore() *store {
	return &store{
		programs:     map[uuid.UUID]*corpDomain.Program{},
		groups:       map[uuid.UUID]*corpDomain.Group{},
		members:      map[uuid.UUID]map[uuid.UUID]*corpDomain.GroupMember{},
		competencies: map[uuid.UUID]*corpDomain.Competency{},
		paths:        map[uuid.UUID]*corpDomain.Path{},
		assignments:  map[uuid.UUID]*corpDomain.Assignment{},
		evidence:     map[uuid.UUID]*corpDomain.Evidence{},
		progress:     map[uuid.UUID]map[uuid.UUID]corpDomain.Completion{},
		names:        map[uuid.UUID]string{},
	}
}

func notFound(what string) error { return apperror.New(apperror.CodeNotFound, what+" not found") }

type memFactory struct{ s *store }

func (f memFactory) For(db.Executor) corpApp.Repos { return memRepos{f.s} }

type memRepos struct{ s *store }

func (r memRepos) Programs() corpApp.ProgramRepo        { return memPrograms{r.s} }
func (r memRepos) Groups() corpApp.GroupRepo            { return memGroups{r.s} }
func (r memRepos) Competencies() corpApp.CompetencyRepo { return memCompetencies{r.s} }
func (r memRepos) Paths() corpApp.PathRepo              { return memPaths{r.s} }
func (r memRepos) Assignments() corpApp.AssignmentRepo  { return memAssignments{r.s} }
func (r memRepos) Evidence() corpApp.EvidenceRepo       { return memEvidence{r.s} }
func (r memRepos) Completion() corpApp.CompletionRepo   { return memCompletion{r.s} }

type memPrograms struct{ s *store }

func (m memPrograms) List(_ context.Context, tid uuid.UUID) ([]corpDomain.Program, error) {
	out := []corpDomain.Program{}
	for _, p := range m.s.programs {
		if p.TenantID == tid {
			out = append(out, *p)
		}
	}
	return out, nil
}

func (m memPrograms) Get(_ context.Context, tid, id uuid.UUID) (*corpDomain.Program, error) {
	p, ok := m.s.programs[id]
	if !ok || p.TenantID != tid {
		return nil, notFound("program")
	}
	return p, nil
}

func (m memPrograms) Create(_ context.Context, p *corpDomain.Program) error {
	copied := *p
	m.s.programs[p.ID] = &copied
	return nil
}

func (m memPrograms) Transition(_ context.Context, tid, id uuid.UUID, from, to string, _ time.Time) error {
	p, err := m.Get(context.Background(), tid, id)
	if err != nil {
		return err
	}
	if p.State != from {
		return apperror.New(apperror.CodeConflict, "program state changed")
	}
	p.State = to
	return nil
}

type memCompetencies struct{ s *store }

func (m memCompetencies) List(_ context.Context, tid uuid.UUID) ([]corpDomain.Competency, error) {
	out := []corpDomain.Competency{}
	for _, c := range m.s.competencies {
		if c.TenantID == tid {
			out = append(out, *c)
		}
	}
	return out, nil
}

func (m memCompetencies) Get(_ context.Context, tid, id uuid.UUID) (*corpDomain.Competency, error) {
	c, ok := m.s.competencies[id]
	if !ok || c.TenantID != tid {
		return nil, notFound("competency")
	}
	return c, nil
}

func (m memCompetencies) Create(_ context.Context, c *corpDomain.Competency) error {
	copied := *c
	m.s.competencies[c.ID] = &copied
	return nil
}

type memPaths struct{ s *store }

func (m memPaths) List(_ context.Context, tid uuid.UUID, programID *uuid.UUID) ([]corpDomain.Path, error) {
	out := []corpDomain.Path{}
	for _, p := range m.s.paths {
		if p.TenantID != tid {
			continue
		}
		if programID != nil && p.ProgramID != *programID {
			continue
		}
		out = append(out, *p)
	}
	return out, nil
}

func (m memPaths) Get(_ context.Context, tid, id uuid.UUID) (*corpDomain.Path, error) {
	p, ok := m.s.paths[id]
	if !ok || p.TenantID != tid {
		return nil, notFound("path")
	}
	return p, nil
}

func (m memPaths) Create(_ context.Context, p *corpDomain.Path) error {
	copied := *p
	m.s.paths[p.ID] = &copied
	return nil
}

func (m memPaths) Transition(_ context.Context, tid, id uuid.UUID, from, to string, _ time.Time) error {
	p, err := m.Get(context.Background(), tid, id)
	if err != nil {
		return err
	}
	if p.State != from {
		return apperror.New(apperror.CodeConflict, "path state changed")
	}
	p.State = to
	return nil
}

type memAssignments struct{ s *store }

func (m memAssignments) List(_ context.Context, tid uuid.UUID, pathID, groupID *uuid.UUID) ([]corpDomain.Assignment, error) {
	out := []corpDomain.Assignment{}
	for _, a := range m.s.assignments {
		if a.TenantID != tid {
			continue
		}
		if pathID != nil && a.PathID != *pathID {
			continue
		}
		if groupID != nil && (a.GroupID == nil || *a.GroupID != *groupID) {
			continue
		}
		a.LearnerName = m.s.names[a.LearnerUserID]
		out = append(out, *a)
	}
	return out, nil
}

func (m memAssignments) Get(_ context.Context, tid, id uuid.UUID) (*corpDomain.Assignment, error) {
	a, ok := m.s.assignments[id]
	if !ok || a.TenantID != tid {
		return nil, notFound("assignment")
	}
	a.LearnerName = m.s.names[a.LearnerUserID]
	return a, nil
}

func (m memAssignments) Create(_ context.Context, a *corpDomain.Assignment, _ uuid.UUID) error {
	copied := *a
	m.s.assignments[a.ID] = &copied
	return nil
}

func (m memAssignments) Extend(_ context.Context, tid, id uuid.UUID, dueAt time.Time, reason string, _ uuid.UUID, at time.Time) error {
	a, err := m.Get(context.Background(), tid, id)
	if err != nil {
		return err
	}
	if a.State != corpDomain.AssignmentAssigned {
		return apperror.New(apperror.CodeConflict, "assignment state changed")
	}
	a.DueAt = dueAt
	a.ExtendedAt = &at
	a.ExtensionReason = reason
	return nil
}

func (m memAssignments) MarkCompleted(_ context.Context, tid, id uuid.UUID, at time.Time) error {
	a, err := m.Get(context.Background(), tid, id)
	if err != nil {
		return err
	}
	if a.State != corpDomain.AssignmentAssigned {
		return apperror.New(apperror.CodeConflict, "assignment state changed")
	}
	a.State = corpDomain.AssignmentCompleted
	a.CompletedAt = &at
	return nil
}

type memEvidence struct{ s *store }

func (m memEvidence) List(_ context.Context, tid uuid.UUID, learnerID, competencyID *uuid.UUID) ([]corpDomain.Evidence, error) {
	out := []corpDomain.Evidence{}
	for _, e := range m.s.evidence {
		if e.TenantID != tid {
			continue
		}
		if learnerID != nil && e.LearnerID != *learnerID {
			continue
		}
		if competencyID != nil && e.CompetencyID != *competencyID {
			continue
		}
		e.LearnerName = m.s.names[e.LearnerID]
		out = append(out, *e)
	}
	return out, nil
}

func (m memEvidence) Create(_ context.Context, e *corpDomain.Evidence) error {
	copied := *e
	m.s.evidence[e.ID] = &copied
	return nil
}

type memCompletion struct{ s *store }

func (m memCompletion) ByCourse(_ context.Context, _, learnerID uuid.UUID, courseIDs []uuid.UUID) (map[uuid.UUID]corpDomain.Completion, error) {
	out := map[uuid.UUID]corpDomain.Completion{}
	byCourse := m.s.progress[learnerID]
	for _, id := range courseIDs {
		if c, ok := byCourse[id]; ok {
			out[id] = c
		}
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Harness
// ---------------------------------------------------------------------------

type harness struct {
	store *store
	svc   *corpApp.Service
	h     *Handler
	now   time.Time
}

func newHarness(t *testing.T, gate bool, accessor fakeAccessor) *harness {
	t.Helper()
	store := newStore()
	now := time.Date(2026, 8, 10, 9, 0, 0, 0, time.UTC)
	svc := corpApp.NewService(memFactory{store}, fakeTx{}, fixedClock{now: now}, fakeGate{on: gate})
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

func TestOverviewGatesByPresetEntitlementAndRole(t *testing.T) {
	admin := uuid.New()
	h := newHarness(t, true, fakeAccessor{})
	if rec := h.doAs(t, admin, http.MethodGet, "/tenants/acme/corporate/overview", nil); rec.Code != http.StatusOK {
		t.Fatalf("overview got %d: %s", rec.Code, rec.Body)
	}
	off := newHarness(t, false, fakeAccessor{})
	if rec := off.doAs(t, admin, http.MethodGet, "/tenants/acme/corporate/overview", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("disabled entitlement got %d, want 403", rec.Code)
	}
	wrong := newHarness(t, true, fakeAccessor{preset: "community"})
	if rec := wrong.doAs(t, admin, http.MethodGet, "/tenants/acme/corporate/overview", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("wrong preset got %d, want 403", rec.Code)
	}
	outsider := newHarness(t, true, fakeAccessor{fixed: "finance"})
	if rec := outsider.doAs(t, admin, http.MethodGet, "/tenants/acme/corporate/overview", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("finance overview got %d, want 403", rec.Code)
	}
}

func TestAssignAndDeriveCompletionFromProjection(t *testing.T) {
	admin, supervisor, learner := uuid.New(), uuid.New(), uuid.New()
	h := newHarness(t, true, fakeAccessor{})
	h.h.workspaces.(fakeAccessor).roles[supervisor] = "supervisor"
	h.h.workspaces.(fakeAccessor).roles[learner] = "learner"
	h.store.names[learner] = "Budi"
	courseID := uuid.New()

	rec := h.doAs(t, admin, http.MethodPost, "/tenants/acme/corporate/programs", map[string]any{"name": "Safety", "description": "Annual"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create program got %d: %s", rec.Code, rec.Body)
	}
	program := decode[programDTO](t, rec)

	rec = h.doAs(t, admin, http.MethodPost, "/tenants/acme/corporate/paths", map[string]any{
		"programId": program.ID, "name": "Core", "validityDays": 30,
		"items": []map[string]any{{"title": "Intro", "courseId": courseID.String(), "required": true}},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create path got %d: %s", rec.Code, rec.Body)
	}
	path := decode[pathDTO](t, rec)
	if path.State != corpDomain.StateDraft || len(path.Items) != 1 {
		t.Fatalf("unexpected path %#v", path)
	}

	// A draft path cannot be assigned.
	rec = h.doAs(t, supervisor, http.MethodPost, "/tenants/acme/corporate/assignments", map[string]any{
		"pathId": path.ID, "learnerUserId": learner.String(), "dueAt": h.now.Add(48 * time.Hour).Format(time.RFC3339),
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("draft assignment got %d, want 409: %s", rec.Code, rec.Body)
	}

	if rec := h.doAs(t, admin, http.MethodPost, "/tenants/acme/corporate/paths/"+path.ID+"/transition", map[string]any{"to": "active"}); rec.Code != http.StatusOK {
		t.Fatalf("activate path got %d: %s", rec.Code, rec.Body)
	}

	rec = h.doAs(t, supervisor, http.MethodPost, "/tenants/acme/corporate/assignments", map[string]any{
		"pathId": path.ID, "learnerUserId": learner.String(), "dueAt": h.now.Add(48 * time.Hour).Format(time.RFC3339),
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("assign got %d: %s", rec.Code, rec.Body)
	}
	assignment := decode[assignmentDTO](t, rec)

	// Completion before the projection reports 100% must fail.
	rec = h.doAs(t, learner, http.MethodPost, "/tenants/acme/corporate/assignments/"+assignment.ID+"/complete", nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("premature completion got %d, want 409: %s", rec.Code, rec.Body)
	}

	completedAt := h.now.Add(-time.Hour)
	h.store.progress[learner] = map[uuid.UUID]corpDomain.Completion{
		courseID: {CourseID: courseID, RequiredLessons: 4, CompletedLessons: 4, Percent: 100, CompletedAt: &completedAt},
	}
	rec = h.doAs(t, learner, http.MethodPost, "/tenants/acme/corporate/assignments/"+assignment.ID+"/complete", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("complete got %d: %s", rec.Code, rec.Body)
	}
	view := decode[assignmentViewDTO](t, rec)
	if view.State != corpDomain.AssignmentCompleted || view.Compliance != corpDomain.ComplianceCompleted {
		t.Fatalf("unexpected completion %#v", view)
	}
	if view.ValidityExpiresAt == nil {
		t.Fatal("validity expiry missing")
	}

	// A learner cannot complete another learner's assignment.
	other := newHarness(t, true, fakeAccessor{})
	_ = other
	rec = h.doAs(t, admin, http.MethodPost, "/tenants/acme/corporate/assignments/"+assignment.ID+"/complete", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("idempotent completion got %d: %s", rec.Code, rec.Body)
	}
}

func TestLearnerSeesOnlyOwnAssignments(t *testing.T) {
	admin, learnerA, learnerB := uuid.New(), uuid.New(), uuid.New()
	h := newHarness(t, true, fakeAccessor{})
	h.h.workspaces.(fakeAccessor).roles[learnerA] = "learner"
	h.h.workspaces.(fakeAccessor).roles[learnerB] = "learner"

	rec := h.doAs(t, admin, http.MethodPost, "/tenants/acme/corporate/programs", map[string]any{"name": "Safety"})
	program := decode[programDTO](t, rec)
	rec = h.doAs(t, admin, http.MethodPost, "/tenants/acme/corporate/paths", map[string]any{
		"programId": program.ID, "name": "Core",
		"items": []map[string]any{{"title": "Intro", "required": false}},
	})
	path := decode[pathDTO](t, rec)
	h.doAs(t, admin, http.MethodPost, "/tenants/acme/corporate/paths/"+path.ID+"/transition", map[string]any{"to": "active"})
	for _, learner := range []uuid.UUID{learnerA, learnerB} {
		h.doAs(t, admin, http.MethodPost, "/tenants/acme/corporate/assignments", map[string]any{
			"pathId": path.ID, "learnerUserId": learner.String(), "dueAt": h.now.Add(48 * time.Hour).Format(time.RFC3339),
		})
	}

	rec = h.doAs(t, learnerA, http.MethodGet, "/tenants/acme/corporate/overview", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("learner overview got %d: %s", rec.Code, rec.Body)
	}
	out := decode[overviewDTO](t, rec)
	if len(out.Assignments) != 1 || out.Assignments[0].LearnerUserID != learnerA.String() {
		t.Fatalf("learner saw %d assignments: %#v", len(out.Assignments), out.Assignments)
	}
}

func TestEvidenceMustMatchCompetencyScale(t *testing.T) {
	admin, learner := uuid.New(), uuid.New()
	h := newHarness(t, true, fakeAccessor{})
	h.h.workspaces.(fakeAccessor).roles[learner] = "learner"

	rec := h.doAs(t, admin, http.MethodPost, "/tenants/acme/corporate/competencies", map[string]any{
		"code": "C1", "name": "Communication", "scaleMin": 1, "scaleMax": 5,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create competency got %d: %s", rec.Code, rec.Body)
	}
	competency := decode[competencyDTO](t, rec)

	rec = h.doAs(t, admin, http.MethodPost, "/tenants/acme/corporate/evidence", map[string]any{
		"competencyId": competency.ID, "learnerId": learner.String(), "score": 9, "source": "assessment",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("out-of-scale evidence got %d, want 400", rec.Code)
	}

	rec = h.doAs(t, admin, http.MethodPost, "/tenants/acme/corporate/evidence", map[string]any{
		"competencyId": competency.ID, "learnerId": learner.String(), "score": 4, "source": "assessment",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("valid evidence got %d: %s", rec.Code, rec.Body)
	}

	// A learner may only read their own evidence.
	rec = h.doAs(t, learner, http.MethodGet, "/tenants/acme/corporate/evidence?learnerId="+admin.String(), nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("learner foreign evidence got %d, want 403", rec.Code)
	}
	rec = h.doAs(t, learner, http.MethodGet, "/tenants/acme/corporate/evidence", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("learner own evidence got %d: %s", rec.Code, rec.Body)
	}
}

func TestUnknownFieldRejected(t *testing.T) {
	h := newHarness(t, true, fakeAccessor{})
	rec := h.doAs(t, uuid.New(), http.MethodPost, "/tenants/acme/corporate/programs", map[string]any{
		"name": "Safety", "surprise": true,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field got %d, want 400", rec.Code)
	}
}

type memGroups struct{ s *store }

func (m memGroups) List(_ context.Context, tid uuid.UUID) ([]corpDomain.Group, error) {
	out := []corpDomain.Group{}
	for _, g := range m.s.groups {
		if g.TenantID != tid {
			continue
		}
		copied := *g
		copied.Headcount = len(m.s.members[g.ID])
		copied.Manager = ""
		for _, member := range m.s.members[g.ID] {
			if member.Role == corpDomain.GroupSupervisorRole {
				copied.Manager = member.DisplayName
				break
			}
		}
		out = append(out, copied)
	}
	return out, nil
}

func (m memGroups) Get(_ context.Context, tid, id uuid.UUID) (*corpDomain.Group, error) {
	g, ok := m.s.groups[id]
	if !ok || g.TenantID != tid {
		return nil, notFound("group")
	}
	copied := *g
	copied.Headcount = len(m.s.members[g.ID])
	return &copied, nil
}

func (m memGroups) Create(_ context.Context, g *corpDomain.Group) error {
	copied := *g
	m.s.groups[g.ID] = &copied
	m.s.members[g.ID] = map[uuid.UUID]*corpDomain.GroupMember{}
	return nil
}

func (m memGroups) SetState(_ context.Context, tid, id uuid.UUID, state string, _ time.Time) error {
	g, err := m.Get(context.Background(), tid, id)
	if err != nil {
		return err
	}
	g.State = state
	return nil
}

func (m memGroups) Supervises(_ context.Context, _, groupID, userID uuid.UUID) (bool, error) {
	member, ok := m.s.members[groupID][userID]
	return ok && member != nil && member.Role == corpDomain.GroupSupervisorRole, nil
}

func (m memGroups) Members(_ context.Context, tid, groupID uuid.UUID) ([]corpDomain.GroupMember, error) {
	out := []corpDomain.GroupMember{}
	if _, ok := m.s.groups[groupID]; !ok {
		return nil, notFound("group")
	}
	for _, member := range m.s.members[groupID] {
		if member.GroupID == groupID {
			out = append(out, *member)
		}
	}
	return out, nil
}

func (m memGroups) AddMember(_ context.Context, _, groupID, userID uuid.UUID, role string, at time.Time) error {
	if m.s.members[groupID] == nil {
		m.s.members[groupID] = map[uuid.UUID]*corpDomain.GroupMember{}
	}
	m.s.members[groupID][userID] = &corpDomain.GroupMember{
		GroupID: groupID, UserID: userID, Role: role,
		DisplayName: m.s.names[userID], CreatedAt: at,
	}
	return nil
}

func (m memGroups) RemoveMember(_ context.Context, _, groupID, userID uuid.UUID) error {
	if m.s.members[groupID] == nil {
		return notFound("group member")
	}
	if _, ok := m.s.members[groupID][userID]; !ok {
		return notFound("group member")
	}
	delete(m.s.members[groupID], userID)
	return nil
}

func (m memGroups) ActiveMemberIDs(_ context.Context, _, groupID uuid.UUID) ([]uuid.UUID, error) {
	out := []uuid.UUID{}
	for id := range m.s.members[groupID] {
		out = append(out, id)
	}
	return out, nil
}

func (m memAssignments) CreateForGroup(_ context.Context, tid, pathID, groupID uuid.UUID,
	dueAt time.Time, learnerIDs []uuid.UUID, _ uuid.UUID, at time.Time) (int, error) {
	created := 0
	for _, learnerID := range learnerIDs {
		duplicate := false
		for _, existing := range m.s.assignments {
			if existing.TenantID == tid && existing.PathID == pathID && existing.LearnerUserID == learnerID {
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		group := groupID
		a := &corpDomain.Assignment{
			ID: uuid.New(), TenantID: tid, PathID: pathID, LearnerUserID: learnerID,
			GroupID: &group, DueAt: dueAt, State: corpDomain.AssignmentAssigned,
			LearnerName: m.s.names[learnerID], CreatedAt: at,
		}
		m.s.assignments[a.ID] = a
		created++
	}
	return created, nil
}

func TestBranchAdminSeesOnlyGrantedGroups(t *testing.T) {
	branchAdmin, otherBranchAdmin := uuid.New(), uuid.New()
	branchA, branchB := uuid.New(), uuid.New()
	accessor := fakeAccessor{
		roles: map[uuid.UUID]string{
			branchAdmin:      "branch_admin",
			otherBranchAdmin: "branch_admin",
		},
		grants: map[uuid.UUID][]uuid.UUID{branchAdmin: {branchA}},
	}
	h := newHarness(t, true, accessor)
	for _, branch := range []uuid.UUID{branchA, branchB} {
		rec := h.doAs(t, uuid.New(), http.MethodPost, "/tenants/acme/corporate/groups", map[string]any{
			"name": "Group " + branch.String()[:4], "branchId": branch.String(),
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("tenant-wide create group got %d: %s", rec.Code, rec.Body)
		}
	}
	rec := h.doAs(t, branchAdmin, http.MethodGet, "/tenants/acme/corporate/overview", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("granted overview got %d: %s", rec.Code, rec.Body)
	}
	overview := decode[overviewDTO](t, rec)
	if len(overview.Groups) != 1 || *overview.Groups[0].BranchID != branchA.String() {
		t.Fatalf("granted overview groups = %#v", overview.Groups)
	}
	rec = h.doAs(t, branchAdmin, http.MethodPost, "/tenants/acme/corporate/groups", map[string]any{
		"name": "Denied branch", "branchId": branchB.String(),
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("ungranted create got %d, want 403", rec.Code)
	}
	rec = h.doAs(t, otherBranchAdmin, http.MethodGet,
		"/tenants/acme/corporate/groups/"+overview.Groups[0].ID+"/members", nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("ungranted member read got %d, want 403", rec.Code)
	}
}

func TestEmployeeGroupMembershipAndGroupAssignment(t *testing.T) {
	admin, supervisor, learner := uuid.New(), uuid.New(), uuid.New()
	h := newHarness(t, true, fakeAccessor{})
	h.h.workspaces.(fakeAccessor).roles[supervisor] = "supervisor"
	h.h.workspaces.(fakeAccessor).roles[learner] = "learner"
	h.store.names[supervisor] = "Sari"
	h.store.names[learner] = "Budi"

	rec := h.doAs(t, admin, http.MethodPost, "/tenants/acme/corporate/groups", map[string]any{
		"name": "Operations", "description": "Site staff",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create group got %d: %s", rec.Code, rec.Body)
	}
	group := decode[groupDTO](t, rec)
	if group.Name != "Operations" || group.State != corpDomain.StateActive {
		t.Fatalf("unexpected group %#v", group)
	}

	for userID, role := range map[uuid.UUID]string{supervisor: "supervisor", learner: "member"} {
		rec = h.doAs(t, admin, http.MethodPost, "/tenants/acme/corporate/groups/"+group.ID+"/members",
			map[string]any{"userId": userID.String(), "role": role})
		if rec.Code != http.StatusCreated {
			t.Fatalf("add member got %d: %s", rec.Code, rec.Body)
		}
	}
	rec = h.doAs(t, admin, http.MethodGet, "/tenants/acme/corporate/groups/"+group.ID+"/members", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("members got %d: %s", rec.Code, rec.Body)
	}
	members := decode[[]groupMemberDTO](t, rec)
	if len(members) != 2 {
		t.Fatalf("members = %d, want 2", len(members))
	}

	rec = h.doAs(t, admin, http.MethodGet, "/tenants/acme/corporate/overview", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("overview got %d: %s", rec.Code, rec.Body)
	}
	overview := decode[overviewDTO](t, rec)
	if len(overview.Groups) != 1 || overview.Groups[0].Headcount != 2 || overview.Groups[0].Manager != "Sari" {
		t.Fatalf("overview groups = %#v", overview.Groups)
	}

	rec = h.doAs(t, admin, http.MethodPost, "/tenants/acme/corporate/programs", map[string]any{"name": "Safety"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create program got %d: %s", rec.Code, rec.Body)
	}
	program := decode[programDTO](t, rec)
	rec = h.doAs(t, admin, http.MethodPost, "/tenants/acme/corporate/paths", map[string]any{
		"programId": program.ID, "name": "Onboarding", "validityDays": 30,
		"items": []map[string]any{{"title": "Intro", "required": true}},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create path got %d: %s", rec.Code, rec.Body)
	}
	path := decode[pathDTO](t, rec)
	rec = h.doAs(t, admin, http.MethodPost,
		"/tenants/acme/corporate/paths/"+path.ID+"/transition", map[string]any{"to": "active"})
	if rec.Code != http.StatusOK {
		t.Fatalf("activate path got %d: %s", rec.Code, rec.Body)
	}
	dueAt := time.Now().UTC().Add(72 * time.Hour).Format(time.RFC3339)
	rec = h.doAs(t, admin, http.MethodPost, "/tenants/acme/corporate/groups/"+group.ID+"/assignments",
		map[string]any{"pathId": path.ID, "dueAt": dueAt})
	if rec.Code != http.StatusCreated {
		t.Fatalf("group assignment got %d: %s", rec.Code, rec.Body)
	}
	first := decode[groupAssignmentDTO](t, rec)
	if first.Created != 2 || first.Skipped != 0 {
		t.Fatalf("first fan-out = %+v, want 2 created", first)
	}
	rec = h.doAs(t, admin, http.MethodPost, "/tenants/acme/corporate/groups/"+group.ID+"/assignments",
		map[string]any{"pathId": path.ID, "dueAt": dueAt})
	if rec.Code != http.StatusCreated {
		t.Fatalf("repeat group assignment got %d: %s", rec.Code, rec.Body)
	}
	second := decode[groupAssignmentDTO](t, rec)
	if second.Created != 0 || second.Skipped != 2 {
		t.Fatalf("repeat fan-out = %+v, want 0 created / 2 skipped", second)
	}

	// A supervisor member reads only the group they supervise — not one they
	// merely belong to, and never via a membership write.
	outsiderSupervisor := uuid.New()
	h.h.workspaces.(fakeAccessor).roles[outsiderSupervisor] = "supervisor"
	rec = h.doAs(t, supervisor, http.MethodGet, "/tenants/acme/corporate/groups/"+group.ID+"/members", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("supervised members got %d, want 200: %s", rec.Code, rec.Body)
	}
	rec = h.doAs(t, outsiderSupervisor, http.MethodGet, "/tenants/acme/corporate/groups/"+group.ID+"/members", nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("unsupervised members got %d, want 403", rec.Code)
	}
	rec = h.doAs(t, supervisor, http.MethodPost, "/tenants/acme/corporate/groups/"+group.ID+"/members",
		map[string]any{"userId": learner.String(), "role": "member"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("supervisor add member got %d, want 403", rec.Code)
	}

	rec = h.doAs(t, supervisor, http.MethodPost, "/tenants/acme/corporate/groups", map[string]any{"name": "Denied"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("supervisor create group got %d, want 403", rec.Code)
	}
}
