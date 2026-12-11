package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	schoolApp "github.com/dexotic/dexotic-lms/internal/school/application"
	schoolDomain "github.com/dexotic/dexotic-lms/internal/school/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
)

var tenantID = uuid.MustParse("11111111-1111-1111-1111-111111111111")

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

type fakeTx struct{}

func (fakeTx) Do(_ context.Context, _ db.Scope, fn func(db.Executor) error) error { return fn(nil) }

type fakeGate struct{ on bool }

func (g fakeGate) LearningEnabled(_ context.Context, _, _ uuid.UUID) (bool, error) { return g.on, nil }

type fakeAccessor struct{}

func (fakeAccessor) WorkspaceAccess(_ context.Context, actor authn.Actor, slug string) (schoolApp.WorkspaceAccess, error) {
	return schoolApp.WorkspaceAccess{
		TenantID: tenantID, TenantSlug: slug, TenantName: "Sekolah Nusantara",
		Preset: "school", Lifecycle: "active", Role: actor.DisplayName,
	}, nil
}

// ---------------------------------------------------------------------------
// In-memory repositories. The transport test exercises the real application
// service and domain rules without a database.
// ---------------------------------------------------------------------------

type memStore struct {
	years      map[uuid.UUID]*schoolDomain.AcademicYear
	terms      map[uuid.UUID]*schoolDomain.Term
	classes    map[uuid.UUID]*schoolDomain.Class
	roster     map[string]*schoolDomain.RosterMember
	attendance map[string]*schoolDomain.AttendanceRecord
	revisions  []*schoolDomain.AttendanceRevision
	reports    map[string]*schoolDomain.ReportCard
	guardians  map[uuid.UUID]*schoolDomain.Guardian
	promotions []schoolApp.Promotion
	scores     map[uuid.UUID]int
	users      map[uuid.UUID]string
}

func newStore() *memStore {
	return &memStore{
		years:      map[uuid.UUID]*schoolDomain.AcademicYear{},
		terms:      map[uuid.UUID]*schoolDomain.Term{},
		classes:    map[uuid.UUID]*schoolDomain.Class{},
		roster:     map[string]*schoolDomain.RosterMember{},
		attendance: map[string]*schoolDomain.AttendanceRecord{},
		reports:    map[string]*schoolDomain.ReportCard{},
		guardians:  map[uuid.UUID]*schoolDomain.Guardian{},
		scores:     map[uuid.UUID]int{},
		users:      map[uuid.UUID]string{},
	}
}

func rosterKey(classID, userID uuid.UUID) string { return classID.String() + "|" + userID.String() }

func reportKey(termID, learnerID uuid.UUID) string { return termID.String() + "|" + learnerID.String() }

type memFactory struct{ store *memStore }

func (f memFactory) For(db.Executor) schoolApp.Repos { return memRepos{store: f.store} }

type memRepos struct{ store *memStore }

func (r memRepos) Guardians() schoolApp.GuardianRepo    { return memGuardians{r.store} }
func (r memRepos) Years() schoolApp.YearRepo            { return memYears{r.store} }
func (r memRepos) Terms() schoolApp.TermRepo            { return memTerms{r.store} }
func (r memRepos) Classes() schoolApp.ClassRepo         { return memClasses{r.store} }
func (r memRepos) Roster() schoolApp.RosterRepo         { return memRoster{r.store} }
func (r memRepos) Attendance() schoolApp.AttendanceRepo { return memAttendance{r.store} }
func (r memRepos) Reports() schoolApp.ReportRepo        { return memReports{r.store} }
func (r memRepos) Results() schoolApp.ResultRepo        { return memResults{r.store} }
func (r memRepos) Promotions() schoolApp.PromotionRepo  { return memPromotions{r.store} }

func (s *memStore) name(id uuid.UUID) string { return s.users[id] }

// Guardians

type memGuardians struct{ s *memStore }

func (m memGuardians) List(_ context.Context, tid uuid.UUID) ([]schoolDomain.Guardian, error) {
	out := []schoolDomain.Guardian{}
	for _, g := range m.s.guardians {
		if g.TenantID == tid {
			out = append(out, *g)
		}
	}
	return out, nil
}

func (m memGuardians) ListForGuardian(_ context.Context, tid, guardianID uuid.UUID) ([]schoolDomain.Guardian, error) {
	out := []schoolDomain.Guardian{}
	for _, g := range m.s.guardians {
		if g.TenantID == tid && g.GuardianUserID == guardianID {
			out = append(out, *g)
		}
	}
	return out, nil
}

func (m memGuardians) Get(_ context.Context, tid, id uuid.UUID) (*schoolDomain.Guardian, error) {
	g, ok := m.s.guardians[id]
	if !ok || g.TenantID != tid {
		return nil, notFound("guardian")
	}
	return g, nil
}

func (m memGuardians) Insert(_ context.Context, g *schoolDomain.Guardian) error {
	if _, exists := m.s.guardians[g.ID]; exists {
		return errConflict("guardian already linked")
	}
	copied := *g
	m.s.guardians[g.ID] = &copied
	return nil
}

func (m memGuardians) Verify(_ context.Context, tid, id, actorID uuid.UUID, at time.Time) error {
	g, err := m.Get(context.Background(), tid, id)
	if err != nil {
		return err
	}
	g.State = schoolDomain.GuardianVerified
	g.VerifiedAt = &at
	return nil
}

func (m memGuardians) SetConsent(_ context.Context, tid, id uuid.UUID, consent string, at time.Time) error {
	g, err := m.Get(context.Background(), tid, id)
	if err != nil {
		return err
	}
	g.ConsentState = consent
	if consent == schoolDomain.ConsentGranted {
		g.ConsentGrantedAt = &at
	}
	return nil
}

func (m memGuardians) Revoke(_ context.Context, tid, id uuid.UUID, at time.Time, reason string) error {
	g, err := m.Get(context.Background(), tid, id)
	if err != nil {
		return err
	}
	g.State = schoolDomain.GuardianRevoked
	g.ConsentState = schoolDomain.ConsentRevoked
	g.RevokedReason = reason
	return nil
}

// Years

type memYears struct{ s *memStore }

func (m memYears) List(_ context.Context, tid uuid.UUID) ([]schoolDomain.AcademicYear, error) {
	out := []schoolDomain.AcademicYear{}
	for _, y := range m.s.years {
		if y.TenantID == tid {
			out = append(out, *y)
		}
	}
	return out, nil
}

func (m memYears) Get(_ context.Context, tid, id uuid.UUID) (*schoolDomain.AcademicYear, error) {
	y, ok := m.s.years[id]
	if !ok || y.TenantID != tid {
		return nil, notFound("academic year")
	}
	return y, nil
}

func (m memYears) GetForUpdate(ctx context.Context, tid, id uuid.UUID) (*schoolDomain.AcademicYear, error) {
	return m.Get(ctx, tid, id)
}

func (m memYears) GetForShare(ctx context.Context, tid, id uuid.UUID) (*schoolDomain.AcademicYear, error) {
	return m.Get(ctx, tid, id)
}

func (m memYears) Create(_ context.Context, y *schoolDomain.AcademicYear) error {
	copied := *y
	m.s.years[y.ID] = &copied
	return nil
}

func (m memYears) Transition(_ context.Context, tid, id uuid.UUID, from, to string, _ time.Time) error {
	y, err := m.Get(context.Background(), tid, id)
	if err != nil {
		return err
	}
	if y.State != from {
		return errConflict("academic year state changed")
	}
	y.State = to
	return nil
}

// Terms

type memTerms struct{ s *memStore }

func (m memTerms) List(_ context.Context, tid uuid.UUID, yearID *uuid.UUID) ([]schoolDomain.Term, error) {
	out := []schoolDomain.Term{}
	for _, t := range m.s.terms {
		if t.TenantID != tid {
			continue
		}
		if yearID != nil && t.AcademicYearID != *yearID {
			continue
		}
		out = append(out, *t)
	}
	return out, nil
}

func (m memTerms) Get(_ context.Context, tid, id uuid.UUID) (*schoolDomain.Term, error) {
	t, ok := m.s.terms[id]
	if !ok || t.TenantID != tid {
		return nil, notFound("term")
	}
	return t, nil
}

func (m memTerms) GetForAttendance(ctx context.Context, tid, id uuid.UUID) (*schoolDomain.Term, error) {
	return m.Get(ctx, tid, id)
}

func (m memTerms) Create(_ context.Context, t *schoolDomain.Term) error {
	copied := *t
	m.s.terms[t.ID] = &copied
	return nil
}

func (m memTerms) Transition(_ context.Context, tid, id uuid.UUID, from, to, reason string, _ time.Time) error {
	t, err := m.Get(context.Background(), tid, id)
	if err != nil {
		return err
	}
	if t.State != from {
		return errConflict("term state changed")
	}
	t.State = to
	if reason != "" {
		t.ReopenedReason = reason
	}
	return nil
}

// Classes

type memClasses struct{ s *memStore }

func (m memClasses) List(_ context.Context, tid uuid.UUID, termID *uuid.UUID) ([]schoolDomain.Class, error) {
	out := []schoolDomain.Class{}
	for _, c := range m.s.classes {
		if c.TenantID != tid {
			continue
		}
		if termID != nil && c.TermID != *termID {
			continue
		}
		out = append(out, *c)
	}
	return out, nil
}

func (m memClasses) Get(_ context.Context, tid, id uuid.UUID) (*schoolDomain.Class, error) {
	c, ok := m.s.classes[id]
	if !ok || c.TenantID != tid {
		return nil, notFound("class")
	}
	return c, nil
}

func (m memClasses) Create(_ context.Context, c *schoolDomain.Class) error {
	copied := *c
	m.s.classes[c.ID] = &copied
	return nil
}

// Roster

type memRoster struct{ s *memStore }

func (m memRoster) List(_ context.Context, _ uuid.UUID, classID uuid.UUID) ([]schoolDomain.RosterMember, error) {
	out := []schoolDomain.RosterMember{}
	for key, member := range m.s.roster {
		if uuid.MustParse(key[:36]) != classID {
			continue
		}
		out = append(out, *member)
	}
	return out, nil
}

func (m memRoster) LockAssignedTeacher(_ context.Context, tid, classID, teacherID uuid.UUID) error {
	class := m.s.classes[classID]
	member := m.s.roster[rosterKey(classID, teacherID)]
	if class == nil || class.TenantID != tid || member == nil || member.Role != "teacher" || member.State != "active" {
		return apperror.New(apperror.CodeDenied, "the teacher is not assigned to this class")
	}
	return nil
}

func (m memRoster) LockActiveLearner(_ context.Context, tid, classID, learnerID uuid.UUID) error {
	class := m.s.classes[classID]
	member := m.s.roster[rosterKey(classID, learnerID)]
	if class == nil || class.TenantID != tid || member == nil || member.Role != "learner" || member.State != "active" {
		return apperror.New(apperror.CodeDenied, "the learner is not active in this class")
	}
	return nil
}

func (m memRoster) ListLearnersByTerm(_ context.Context, tid, termID uuid.UUID) ([]schoolApp.LearnerPlacement, error) {
	out := []schoolApp.LearnerPlacement{}
	for key, member := range m.s.roster {
		classID := uuid.MustParse(key[:36])
		class, ok := m.s.classes[classID]
		if !ok || class.TenantID != tid || class.TermID != termID {
			continue
		}
		if member.Role != "learner" || member.State != "active" {
			continue
		}
		out = append(out, schoolApp.LearnerPlacement{UserID: member.UserID, DisplayName: m.s.name(member.UserID), ClassID: classID, ClassName: class.Name})
	}
	return out, nil
}

func (m memRoster) CurrentPlacement(_ context.Context, tid, learnerID uuid.UUID) (*schoolApp.LearnerPlacement, error) {
	var best *schoolApp.LearnerPlacement
	var bestStart time.Time
	for key, member := range m.s.roster {
		if member.UserID != learnerID || member.Role != "learner" || member.State != "active" {
			continue
		}
		classID := uuid.MustParse(key[:36])
		class, ok := m.s.classes[classID]
		if !ok || class.TenantID != tid {
			continue
		}
		term, ok := m.s.terms[class.TermID]
		if !ok {
			continue
		}
		if best == nil || term.StartsAt.After(bestStart) {
			bestStart = term.StartsAt
			best = &schoolApp.LearnerPlacement{UserID: learnerID, DisplayName: m.s.name(learnerID), ClassID: classID, ClassName: class.Name}
		}
	}
	if best == nil {
		return nil, notFound("placement")
	}
	return best, nil
}

func (m memRoster) Upsert(_ context.Context, _ uuid.UUID, classID uuid.UUID, member *schoolDomain.RosterMember) error {
	copied := *member
	m.s.roster[rosterKey(classID, member.UserID)] = &copied
	return nil
}

func (m memRoster) SetState(_ context.Context, _ uuid.UUID, classID, userID uuid.UUID, state string, _ time.Time) error {
	member, ok := m.s.roster[rosterKey(classID, userID)]
	if !ok {
		return notFound("roster member")
	}
	member.State = state
	return nil
}

// Attendance

type memAttendance struct{ s *memStore }

func (m memAttendance) List(_ context.Context, tid, classID uuid.UUID, from, to time.Time) ([]schoolDomain.AttendanceRecord, error) {
	out := []schoolDomain.AttendanceRecord{}
	for _, a := range m.s.attendance {
		if a.ClassID != classID || a.SessionDate.Before(from) || a.SessionDate.After(to) {
			continue
		}
		out = append(out, *a)
	}
	return out, nil
}

func (m memAttendance) Insert(_ context.Context, _ uuid.UUID, a *schoolDomain.AttendanceRecord, _ uuid.UUID, _ time.Time) error {
	for _, existing := range m.s.attendance {
		if existing.ClassID == a.ClassID && existing.LearnerUserID == a.LearnerUserID && existing.SessionDate.Equal(a.SessionDate) {
			return errConflict("attendance already exists for this learner and date")
		}
	}
	copied := *a
	copied.LearnerName = m.s.name(a.LearnerUserID)
	m.s.attendance[a.ID.String()] = &copied
	return nil
}

func (m memAttendance) Get(_ context.Context, tid, id uuid.UUID) (*schoolDomain.AttendanceRecord, error) {
	a, ok := m.s.attendance[id.String()]
	if !ok {
		return nil, notFound("attendance")
	}
	copied := *a
	return &copied, nil
}

func (m memAttendance) Correct(
	_ context.Context, _ uuid.UUID, a *schoolDomain.AttendanceRecord,
	rev *schoolDomain.AttendanceRevision, _ time.Time,
) error {
	current, ok := m.s.attendance[a.ID.String()]
	if !ok {
		return notFound("attendance")
	}
	current.State = a.State
	current.Source = a.Source
	current.Minutes = a.Minutes
	current.CorrectionReason = a.CorrectionReason
	copied := *rev
	copied.ActorName = m.s.name(rev.ActorUserID)
	m.s.revisions = append(m.s.revisions, &copied)
	return nil
}

func (m memAttendance) Revisions(
	_ context.Context, _ uuid.UUID, attendanceID uuid.UUID,
) ([]schoolDomain.AttendanceRevision, error) {
	out := []schoolDomain.AttendanceRevision{}
	for _, rev := range m.s.revisions {
		if rev.AttendanceID == attendanceID {
			out = append(out, *rev)
		}
	}
	return out, nil
}

func (m memAttendance) Summary(_ context.Context, tid, termID, learnerID uuid.UUID) (schoolDomain.AttendanceSummary, error) {
	var s schoolDomain.AttendanceSummary
	for _, a := range m.s.attendance {
		if a.TermID != termID || a.LearnerUserID != learnerID {
			continue
		}
		s.Total++
		switch a.State {
		case schoolDomain.AttendancePresent:
			s.Present++
		case schoolDomain.AttendanceAbsent:
			s.Absent++
		case schoolDomain.AttendanceLate:
			s.Late++
		case schoolDomain.AttendanceExcused:
			s.Excused++
		}
	}
	return s, nil
}

// Reports

type memReports struct{ s *memStore }

func (m memReports) Get(_ context.Context, _, termID, learnerID uuid.UUID) (*schoolDomain.ReportCard, error) {
	card, ok := m.s.reports[reportKey(termID, learnerID)]
	if !ok {
		return nil, notFound("report card")
	}
	return card, nil
}

func (m memReports) ListByTerm(_ context.Context, _ uuid.UUID, termID uuid.UUID) ([]schoolDomain.ReportCard, error) {
	out := []schoolDomain.ReportCard{}
	for _, card := range m.s.reports {
		if card.TermID == termID {
			out = append(out, *card)
		}
	}
	return out, nil
}

func (m memReports) Publish(_ context.Context, _ uuid.UUID, card *schoolDomain.ReportCard, _ []byte, _ uuid.UUID, _ time.Time) error {
	copied := *card
	m.s.reports[reportKey(card.TermID, card.LearnerID)] = &copied
	return nil
}

// Results

type memResults struct{ s *memStore }

func (m memResults) Scores(_ context.Context, _ uuid.UUID, _ uuid.UUID) (map[uuid.UUID]int, error) {
	out := map[uuid.UUID]int{}
	for k, v := range m.s.scores {
		out[k] = v
	}
	return out, nil
}

// Promotions

type memPromotions struct{ s *memStore }

func (m memPromotions) Insert(_ context.Context, _, fromTermID, _ uuid.UUID, learnerID uuid.UUID, fromClassID, toClassID *uuid.UUID, state, reason string, _ uuid.UUID, _ time.Time) error {
	m.s.promotions = append(m.s.promotions, schoolApp.Promotion{
		LearnerID: learnerID, State: state, FromClassID: fromClassID, ToClassID: toClassID, Reason: reason,
	})
	return nil
}

func (m memPromotions) List(_ context.Context, _ uuid.UUID, _ uuid.UUID) ([]schoolApp.Promotion, error) {
	return m.s.promotions, nil
}

// ---------------------------------------------------------------------------
// Error helpers mirror the codes the real repositories return through db.MapError.
// ---------------------------------------------------------------------------

func notFound(what string) error   { return apperror.New(apperror.CodeNotFound, what+" not found") }
func errConflict(msg string) error { return apperror.New(apperror.CodeConflict, msg) }

// ---------------------------------------------------------------------------
// Harness
// ---------------------------------------------------------------------------

type harness struct {
	store *memStore
	svc   *schoolApp.Service
	h     *Handler
	now   time.Time
}

type fakeAttendanceMembership struct{ store *memStore }

func (m fakeAttendanceMembership) IsActiveMember(_ context.Context, _ db.Executor, _, userID uuid.UUID) (bool, error) {
	_, active := m.store.users[userID]
	return active, nil
}

func (m fakeAttendanceMembership) LockActiveMember(ctx context.Context, exec db.Executor, tenantID, userID uuid.UUID) (bool, error) {
	return m.IsActiveMember(ctx, exec, tenantID, userID)
}

func newHarness(t *testing.T, live schoolApp.LiveSessionPort, invoices schoolApp.InvoicePort) *harness {
	t.Helper()
	store := newStore()
	now := time.Date(2026, 8, 10, 9, 0, 0, 0, time.UTC)
	svc := schoolApp.NewService(memFactory{store}, fakeTx{}, fixedClock{now: now}, fakeGate{on: true},
		fakeAttendanceMembership{store}, nil, schoolApp.DefaultPolicy(), live, invoices)
	return &harness{store: store, svc: svc, h: NewHandler(svc, fakeAccessor{}), now: now}
}

func (h *harness) do(t *testing.T, method, path, role string, body any) *httptest.ResponseRecorder {
	t.Helper()
	return h.doAs(t, uuid.New(), method, path, role, body)
}

func (h *harness) doAs(t *testing.T, userID uuid.UUID, method, path, role string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	actor := authn.Actor{UserID: userID, Email: "user@example.com", DisplayName: role}
	req = req.WithContext(authn.WithActor(req.Context(), actor))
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

func TestAcademicRequiresStaffRole(t *testing.T) {
	h := newHarness(t, nil, nil)
	rec := h.do(t, http.MethodGet, "/tenants/acme/school/academic", "learner", nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("learner got %d, want 403", rec.Code)
	}
	rec = h.do(t, http.MethodGet, "/tenants/acme/school/academic", "admin", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin got %d, want 200: %s", rec.Code, rec.Body)
	}
}

func TestCreateYearValidatesInput(t *testing.T) {
	h := newHarness(t, nil, nil)
	rec := h.do(t, http.MethodPost, "/tenants/acme/school/academic-years", "admin", map[string]any{
		"name": "", "startsAt": "2026-07-01", "endsAt": "2027-06-30",
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("blank name got %d, want 400", rec.Code)
	}
	rec = h.do(t, http.MethodPost, "/tenants/acme/school/academic-years", "admin", map[string]any{
		"name": "2026/2027", "startsAt": "2026-07-01", "endsAt": "2027-06-30",
		"gradingScale": []map[string]any{{"min": 90, "label": "A"}, {"min": 75, "label": "B"}},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create year got %d, want 201: %s", rec.Code, rec.Body)
	}
	year := decode[yearDTO](t, rec)
	if year.State != schoolDomain.YearDraft || len(year.GradingScale) != 2 {
		t.Fatalf("unexpected year %#v", year)
	}
}

func TestAttendanceAcceptsOnlyCivilDates(t *testing.T) {
	h := newHarness(t, nil, nil)
	year := h.seedYear(t)
	term := h.seedTerm(t, year.ID)
	term.State = schoolDomain.TermActive
	class := h.seedClass(t, term.ID)
	learner := h.seedUser("Budi")
	h.store.roster[rosterKey(class.ID, learner)] = &schoolDomain.RosterMember{
		UserID: learner, Role: "learner", State: "active",
	}

	getPath := "/tenants/acme/school/classes/" + class.ID.String() + "/attendance"
	const postPath = "/tenants/acme/school/attendance"
	body := map[string]any{"classId": class.ID.String(), "learnerUserId": learner.String(), "state": "present"}
	for _, raw := range []string{
		"", "2026-08-1", "2026-8-10", "2026-08-10 ", " 2026-08-10",
		"2026-02-29", "2026-08-32", "2026-08-10T00:15:00+07:00", "0001-01-01",
	} {
		t.Run(raw, func(t *testing.T) {
			rec := h.do(t, http.MethodGet, getPath+"?date="+url.QueryEscape(raw), "admin", nil)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("GET date %q got %d: %s", raw, rec.Code, rec.Body)
			}
			body["sessionDate"] = raw
			rec = h.do(t, http.MethodPost, postPath, "admin", body)
			if rec.Code != http.StatusBadRequest || len(h.store.attendance) != 0 {
				t.Fatalf("POST date %q got %d, rows=%d: %s", raw, rec.Code, len(h.store.attendance), rec.Body)
			}
		})
	}

	for _, query := range []string{"?date=%ZZ", "?date=2026-08-10&date=2026-08-11"} {
		if rec := h.do(t, http.MethodGet, getPath+query, "admin", nil); rec.Code != http.StatusBadRequest {
			t.Fatalf("GET query %q got %d: %s", query, rec.Code, rec.Body)
		}
	}
	for _, tc := range []struct{ query, day string }{
		{"", "2026-08-10"},
		{"?date=2026-08-11", "2026-08-11"},
		{"?date=2024-02-29", "2024-02-29"},
	} {
		rec := h.do(t, http.MethodGet, getPath+tc.query, "admin", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET query %q got %d: %s", tc.query, rec.Code, rec.Body)
		}
		if got := decode[attendanceResponse](t, rec).Date; got != tc.day {
			t.Fatalf("GET query %q returned date %q, want %q", tc.query, got, tc.day)
		}
	}

	body["sessionDate"] = "2026-08-10"
	rec := h.do(t, http.MethodPost, postPath, "admin", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST civil date got %d: %s", rec.Code, rec.Body)
	}
	if got := decode[attendanceRecordDTO](t, rec).SessionDate; got != "2026-08-10" {
		t.Fatalf("POST returned date %q, want 2026-08-10", got)
	}

	// Decision S2: a future civil day is refused even though it is a valid date.
	body["sessionDate"] = "2026-08-11"
	rec = h.do(t, http.MethodPost, postPath, "admin", body)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("POST future date got %d, want 400: %s", rec.Code, rec.Body)
	}
}

// --- J08 decisions S1/S2/S3 -----------------------------------------------

type fixedZone struct {
	zone string
	err  error
}

func (z fixedZone) BranchTimeZone(context.Context, db.Executor, uuid.UUID, uuid.UUID) (string, error) {
	return z.zone, z.err
}

func (h *harness) seedAttendance(
	t *testing.T, class *schoolDomain.Class, learner uuid.UUID, day string, state string,
) string {
	t.Helper()
	rec := h.do(t, http.MethodPost, "/tenants/acme/school/attendance", "admin", map[string]any{
		"classId": class.ID.String(), "learnerUserId": learner.String(), "sessionDate": day, "state": state,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("seed attendance %s got %d: %s", day, rec.Code, rec.Body)
	}
	return decode[attendanceRecordDTO](t, rec).ID
}

func TestAttendanceEntryWindowUsesCivilDays(t *testing.T) {
	h := newHarness(t, nil, nil)
	year := h.seedYear(t)
	term := h.seedTerm(t, year.ID)
	term.State = schoolDomain.TermActive
	class := h.seedClass(t, term.ID)
	learner := h.seedUser("Budi")
	h.store.roster[rosterKey(class.ID, learner)] = &schoolDomain.RosterMember{
		UserID: learner, Role: "learner", State: "active",
	}
	post := "/tenants/acme/school/attendance"
	body := func(day string) map[string]any {
		return map[string]any{
			"classId": class.ID.String(), "learnerUserId": learner.String(),
			"sessionDate": day, "state": "present",
		}
	}

	// The harness clock is 2026-08-10 09:00Z; the default zone is Asia/Jakarta.
	if rec := h.do(t, http.MethodPost, post, "admin", body("2026-08-03")); rec.Code != http.StatusOK {
		t.Fatalf("7-day backfill got %d: %s", rec.Code, rec.Body)
	}
	rec := h.do(t, http.MethodPost, post, "admin", body("2026-08-02"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("8-day backfill got %d, want 400: %s", rec.Code, rec.Body)
	}
	rec = h.do(t, http.MethodPost, post, "admin", body("2026-08-11"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("future day got %d, want 400: %s", rec.Code, rec.Body)
	}
}

func TestAttendanceReadDefaultsToTheBranchCivilDay(t *testing.T) {
	// 09:00Z is the previous civil day in a UTC-11 branch and the same day in
	// Asia/Jakarta, so the default date must follow the branch, not the server.
	h := newHarness(t, nil, nil)
	h.svc = schoolApp.NewService(memFactory{h.store}, fakeTx{}, fixedClock{now: h.now}, fakeGate{on: true},
		fakeAttendanceMembership{h.store}, fixedZone{zone: "Pacific/Midway"}, schoolApp.DefaultPolicy(), nil, nil)
	h.h = NewHandler(h.svc, fakeAccessor{})

	year := h.seedYear(t)
	term := h.seedTerm(t, year.ID)
	term.State = schoolDomain.TermActive
	class := h.seedClass(t, term.ID)
	branchID := uuid.New()
	h.store.classes[class.ID].BranchID = &branchID
	learner := h.seedUser("Budi")
	h.store.roster[rosterKey(class.ID, learner)] = &schoolDomain.RosterMember{
		UserID: learner, Role: "learner", State: "active",
	}

	rec := h.do(t, http.MethodGet, "/tenants/acme/school/classes/"+class.ID.String()+"/attendance", "admin", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("attendance read got %d: %s", rec.Code, rec.Body)
	}
	if got := decode[attendanceResponse](t, rec).Date; got != "2026-08-09" {
		t.Fatalf("default date %q, want the branch civil day 2026-08-09", got)
	}
}

func TestAttendanceCorrectionAppendsAuditHistory(t *testing.T) {
	h := newHarness(t, nil, nil)
	year := h.seedYear(t)
	term := h.seedTerm(t, year.ID)
	term.State = schoolDomain.TermActive
	class := h.seedClass(t, term.ID)
	learner := h.seedUser("Budi")
	h.store.roster[rosterKey(class.ID, learner)] = &schoolDomain.RosterMember{
		UserID: learner, Role: "learner", State: "active",
	}
	attendanceID := h.seedAttendance(t, class, learner, "2026-08-10", "present")
	correct := "/tenants/acme/school/attendance/" + attendanceID + "/corrections"

	// A short reason is not evidence.
	rec := h.do(t, http.MethodPost, correct, "admin", map[string]any{"state": "absent", "reason": "fix"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("short reason got %d, want 400: %s", rec.Code, rec.Body)
	}
	if len(h.store.revisions) != 0 {
		t.Fatalf("rejected correction wrote %d revisions", len(h.store.revisions))
	}

	rec = h.do(t, http.MethodPost, correct, "admin", map[string]any{
		"state": "absent", "minutes": 0, "reason": "Parent confirmed a medical absence",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("correction got %d: %s", rec.Code, rec.Body)
	}
	if len(h.store.revisions) != 1 {
		t.Fatalf("revisions = %d, want 1", len(h.store.revisions))
	}
	revision := h.store.revisions[0]
	if revision.PreviousState != "present" || revision.State != "absent" {
		t.Fatalf("revision snapshot = %#v", revision)
	}

	// A second correction keeps the first one: the ledger is append-only.
	rec = h.do(t, http.MethodPost, correct, "admin", map[string]any{
		"state": "late", "minutes": 15, "reason": "Arrived after the register closed",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("second correction got %d: %s", rec.Code, rec.Body)
	}
	if len(h.store.revisions) != 2 || h.store.revisions[1].PreviousState != "absent" {
		t.Fatalf("second revision = %#v", h.store.revisions)
	}

	rec = h.do(t, http.MethodGet, correct, "admin", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("revision read got %d: %s", rec.Code, rec.Body)
	}
	history := decode[[]attendanceRevisionDTO](t, rec)
	if len(history) != 2 || history[1].State != "late" || history[1].Reason == "" {
		t.Fatalf("revision history = %#v", history)
	}
	if history[1].ActorUserID == "" || history[1].OccurredAt == "" {
		t.Fatalf("revision is missing its actor or time: %#v", history[1])
	}

	// A learner may not correct attendance.
	if rec := h.do(t, http.MethodPost, correct, "learner", map[string]any{
		"state": "present", "reason": "Learner self-service correction",
	}); rec.Code != http.StatusForbidden {
		t.Fatalf("learner correction got %d, want 403", rec.Code)
	}
}

func TestDelegatedTeacherCorrectionWindow(t *testing.T) {
	h := newHarness(t, nil, nil)
	year := h.seedYear(t)
	term := h.seedTerm(t, year.ID)
	term.State = schoolDomain.TermActive
	class := h.seedClass(t, term.ID)
	teacher := h.seedUser("Ibu Sari")
	learner := h.seedUser("Budi")
	h.store.roster[rosterKey(class.ID, teacher)] = &schoolDomain.RosterMember{
		UserID: teacher, Role: "teacher", State: "active",
	}
	h.store.roster[rosterKey(class.ID, learner)] = &schoolDomain.RosterMember{
		UserID: learner, Role: "learner", State: "active",
	}
	inside := h.seedAttendance(t, class, learner, "2026-08-10", "present")
	// Seeded directly: an entry nine days old is outside the entry window, which
	// is exactly why a correction (not a new entry) is the supported path.
	olderID := uuid.New()
	h.store.attendance[olderID.String()] = &schoolDomain.AttendanceRecord{
		ID: olderID, ClassID: class.ID, TermID: term.ID, LearnerUserID: learner,
		LearnerName: "Budi", SessionDate: time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC),
		State: schoolDomain.AttendancePresent, Source: schoolDomain.SourceManual,
	}
	older := olderID.String()

	rec := h.doAs(t, teacher, http.MethodPost,
		"/tenants/acme/school/attendance/"+inside+"/corrections", "instructor",
		map[string]any{"state": "late", "minutes": 10, "reason": "Traffic delay confirmed"})
	if rec.Code != http.StatusOK {
		t.Fatalf("teacher in-window correction got %d: %s", rec.Code, rec.Body)
	}

	rec = h.doAs(t, teacher, http.MethodPost,
		"/tenants/acme/school/attendance/"+older+"/corrections", "instructor",
		map[string]any{"state": "late", "minutes": 10, "reason": "Traffic delay confirmed"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("teacher out-of-window correction got %d, want 403: %s", rec.Code, rec.Body)
	}

	// An instructor who is not assigned to the class has no attendance scope.
	stranger := h.seedUser("Pak Joko")
	rec = h.doAs(t, stranger, http.MethodPost,
		"/tenants/acme/school/attendance/"+inside+"/corrections", "instructor",
		map[string]any{"state": "absent", "reason": "Unassigned teacher attempt"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("unassigned teacher correction got %d, want 403: %s", rec.Code, rec.Body)
	}
}

func TestManualAttendanceRejectsCorrectionReasonButReadsHistoricalReason(t *testing.T) {
	h := newHarness(t, nil, nil)
	year := h.seedYear(t)
	term := h.seedTerm(t, year.ID)
	term.State = schoolDomain.TermActive
	class := h.seedClass(t, term.ID)
	learner := h.seedUser("Budi")
	h.store.roster[rosterKey(class.ID, learner)] = &schoolDomain.RosterMember{
		UserID: learner, Role: "learner", State: "active",
	}

	const postPath = "/tenants/acme/school/attendance"
	body := map[string]any{
		"classId": class.ID.String(), "learnerUserId": learner.String(),
		"state": "present", "sessionDate": "2026-08-10",
	}
	const reason = "Arrival logged at reception"
	for _, value := range []any{reason, "", nil} {
		body["correctionReason"] = value
		rec := h.do(t, http.MethodPost, postPath, "admin", body)
		if rec.Code != http.StatusBadRequest || len(h.store.attendance) != 0 {
			t.Fatalf("POST correctionReason=%v got %d, rows=%d: %s", value, rec.Code, len(h.store.attendance), rec.Body)
		}
	}
	delete(body, "correctionReason")
	rec := h.do(t, http.MethodPost, postPath, "admin", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST without correctionReason got %d: %s", rec.Code, rec.Body)
	}
	if got := decode[map[string]any](t, rec)["correctionReason"]; got != "" {
		t.Fatalf("first entry correctionReason = %#v, want an empty string", got)
	}

	id := uuid.New()
	h.store.attendance[id.String()] = &schoolDomain.AttendanceRecord{
		ID: id, ClassID: class.ID, TermID: term.ID, LearnerUserID: learner,
		SessionDate: time.Date(2026, 8, 9, 0, 0, 0, 0, time.UTC), State: schoolDomain.AttendanceLate,
		Source: schoolDomain.SourceManual, CorrectionReason: reason,
	}
	getPath := "/tenants/acme/school/classes/" + class.ID.String() + "/attendance?date=2026-08-09"
	rec = h.do(t, http.MethodGet, getPath, "admin", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET historical entry got %d: %s", rec.Code, rec.Body)
	}
	rows := decode[attendanceResponse](t, rec).Records
	if len(rows) != 1 || rows[0].ID != id.String() || rows[0].CorrectionReason != reason {
		t.Fatalf("GET historical records = %+v, want %s with its stored reason", rows, id)
	}
}

func TestManualAttendanceRequiresActiveLearnerPlacementInSelectedClass(t *testing.T) {
	h := newHarness(t, nil, nil)
	year := h.seedYear(t)
	term := h.seedTerm(t, year.ID)
	class := h.seedClass(t, term.ID)
	otherClass := h.seedClass(t, term.ID)
	term.State = schoolDomain.TermActive
	learner := h.seedUser("Budi")
	otherLearner := h.seedUser("Sari")
	teacher := h.seedUser("Dewi")
	h.store.roster[rosterKey(class.ID, learner)] =
		&schoolDomain.RosterMember{UserID: learner, Role: "learner", State: "active"}
	h.store.roster[rosterKey(otherClass.ID, otherLearner)] = &schoolDomain.RosterMember{UserID: otherLearner, Role: "learner", State: "active"}
	h.store.roster[rosterKey(class.ID, teacher)] =
		&schoolDomain.RosterMember{UserID: teacher, Role: "teacher", State: "active"}

	const path = "/tenants/acme/school/attendance"
	body := map[string]any{"classId": class.ID.String(), "sessionDate": "2026-08-10", "state": "present"}
	for _, user := range []uuid.UUID{otherLearner, teacher} {
		body["learnerUserId"] = user.String()
		if rec := h.do(t, http.MethodPost, path, "admin", body); rec.Code != http.StatusForbidden {
			t.Fatalf("attendance without active learner placement got %d: %s", rec.Code, rec.Body)
		}
	}
	if len(h.store.attendance) != 0 {
		t.Fatal("denied writes changed attendance")
	}
	body["learnerUserId"] = learner.String()
	rec := h.do(t, http.MethodPost, path, "admin", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("record attendance got %d: %s", rec.Code, rec.Body)
	}
	saved := decode[attendanceRecordDTO](t, rec)
	body["state"] = "late"
	rec = h.do(t, http.MethodPost, path, "admin", body)
	if rec.Code != http.StatusConflict || len(h.store.attendance) != 1 {
		t.Fatalf("overwriting an existing record got %d: %s", rec.Code, rec.Body)
	}
	h.store.roster[rosterKey(class.ID, learner)].State = "transferred"
	body["state"] = "absent"
	if rec := h.do(t, http.MethodPost, path, "admin", body); rec.Code != http.StatusForbidden {
		t.Fatalf("write after transfer got %d: %s", rec.Code, rec.Body)
	}
	if got := h.store.attendance[saved.ID]; got.State != "present" {
		t.Fatalf("denied write changed stored state to %s", got.State)
	}
}

func TestDelegatedTeacherAttendanceBoundToClass(t *testing.T) {
	h := newHarness(t, nil, nil)
	year := h.seedYear(t)
	term := h.seedTerm(t, year.ID)
	class := h.seedClass(t, term.ID)
	otherClass := h.seedClass(t, term.ID)
	term.State = schoolDomain.TermActive
	learner := h.seedUser("Budi")
	teacher := h.seedUser("Dewi")
	homeroom := h.seedUser("Rina")
	unassigned := h.seedUser("Joko")
	h.store.roster[rosterKey(class.ID, learner)] = &schoolDomain.RosterMember{UserID: learner, Role: "learner", State: "active"}
	h.store.roster[rosterKey(class.ID, teacher)] = &schoolDomain.RosterMember{UserID: teacher, Role: "teacher", State: "active"}
	class.HomeroomTeacherID = &homeroom

	const postPath = "/tenants/acme/school/attendance"
	getPath := "/tenants/acme/school/classes/" + class.ID.String() + "/attendance?date=2026-08-10"
	body := map[string]any{
		"classId": class.ID.String(), "learnerUserId": learner.String(),
		"sessionDate": "2026-08-10", "state": "present", "minutes": 90,
	}

	// An instructor with no binding to this class is denied read and write.
	if rec := h.doAs(t, unassigned, http.MethodGet, getPath, "instructor", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("unassigned instructor read got %d, want 403: %s", rec.Code, rec.Body)
	}
	if rec := h.doAs(t, unassigned, http.MethodPost, postPath, "instructor", body); rec.Code != http.StatusForbidden {
		t.Fatalf("unassigned instructor write got %d, want 403: %s", rec.Code, rec.Body)
	}
	// A learner role is denied even for their own class.
	if rec := h.doAs(t, learner, http.MethodGet, getPath, "learner", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("learner read got %d, want 403: %s", rec.Code, rec.Body)
	}
	// branch_admin does not widen into attendance access (deliberate scope).
	if rec := h.doAs(t, teacher, http.MethodGet, getPath, "branch_admin", nil); rec.Code != http.StatusForbidden {
		t.Fatalf("branch_admin read got %d, want 403: %s", rec.Code, rec.Body)
	}
	if rec := h.doAs(t, teacher, http.MethodPost, postPath, "branch_admin", body); rec.Code != http.StatusForbidden {
		t.Fatalf("branch_admin write got %d, want 403: %s", rec.Code, rec.Body)
	}
	if len(h.store.attendance) != 0 {
		t.Fatal("denied delegated writes changed attendance")
	}

	// The active roster teacher reads and records for the assigned class.
	if rec := h.doAs(t, teacher, http.MethodGet, getPath, "instructor", nil); rec.Code != http.StatusOK {
		t.Fatalf("assigned teacher read got %d, want 200: %s", rec.Code, rec.Body)
	}
	if rec := h.doAs(t, teacher, http.MethodPost, postPath, "instructor", body); rec.Code != http.StatusOK {
		t.Fatalf("assigned teacher write got %d, want 200: %s", rec.Code, rec.Body)
	}
	if len(h.store.attendance) != 1 {
		t.Fatalf("assigned teacher write stored %d rows, want 1", len(h.store.attendance))
	}

	// The same teacher is not delegated to another class.
	otherBody := map[string]any{
		"classId": otherClass.ID.String(), "learnerUserId": learner.String(),
		"sessionDate": "2026-08-10", "state": "present", "minutes": 90,
	}
	if rec := h.doAs(t, teacher, http.MethodPost, postPath, "instructor", otherBody); rec.Code != http.StatusForbidden {
		t.Fatalf("teacher write to other class got %d, want 403: %s", rec.Code, rec.Body)
	}

	// Homeroom binding alone (no roster-teacher row) also authorizes the read.
	homeroomGet := "/tenants/acme/school/classes/" + class.ID.String() + "/attendance?date=2026-08-10"
	if rec := h.doAs(t, homeroom, http.MethodGet, homeroomGet, "instructor", nil); rec.Code != http.StatusOK {
		t.Fatalf("homeroom teacher read got %d, want 200: %s", rec.Code, rec.Body)
	}
}

func TestTermLifecycleAndClosedTermBlocksAttendance(t *testing.T) {
	h := newHarness(t, nil, nil)
	year := h.seedYear(t)
	term := h.seedTerm(t, year.ID)
	class := h.seedClass(t, term.ID)
	learner := h.seedUser("Budi")
	h.store.roster[rosterKey(class.ID, learner)] = &schoolDomain.RosterMember{UserID: learner, Role: "learner", State: "active"}

	rec := h.do(t, http.MethodPost, "/tenants/acme/school/terms/"+term.ID.String()+"/transition", "admin", map[string]any{"to": "active"})
	if rec.Code != http.StatusOK {
		t.Fatalf("activate term got %d: %s", rec.Code, rec.Body)
	}

	body := map[string]any{
		"classId": class.ID.String(), "learnerUserId": learner.String(),
		"sessionDate": "2026-08-10", "state": "present", "minutes": 90,
	}
	rec = h.do(t, http.MethodPost, "/tenants/acme/school/attendance", "admin", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("record attendance got %d: %s", rec.Code, rec.Body)
	}

	rec = h.do(t, http.MethodPost, "/tenants/acme/school/terms/"+term.ID.String()+"/transition", "admin", map[string]any{"to": "close"})
	if rec.Code != http.StatusOK {
		t.Fatalf("close term got %d: %s", rec.Code, rec.Body)
	}
	rec = h.do(t, http.MethodPost, "/tenants/acme/school/attendance", "admin", body)
	if rec.Code != http.StatusConflict {
		t.Fatalf("attendance in closed term got %d, want 409", rec.Code)
	}
	rec = h.do(t, http.MethodPost, "/tenants/acme/school/terms/"+term.ID.String()+"/transition", "admin", map[string]any{"to": "reopen", "reason": ""})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("reopen without reason got %d, want 400", rec.Code)
	}
	rec = h.do(t, http.MethodPost, "/tenants/acme/school/terms/"+term.ID.String()+"/transition", "admin", map[string]any{"to": "reopen", "reason": "correct a mark"})
	if rec.Code != http.StatusOK {
		t.Fatalf("reopen with reason got %d: %s", rec.Code, rec.Body)
	}
}

func TestReportCardPublishFreezesServerComputedSnapshot(t *testing.T) {
	h := newHarness(t, nil, nil)
	year := h.seedYear(t)
	term := h.seedTerm(t, year.ID)
	courseID := uuid.New()
	class := h.seedClassWithCourse(t, term.ID, courseID)
	learner := h.seedUser("Siti")
	h.store.roster[rosterKey(class.ID, learner)] = &schoolDomain.RosterMember{UserID: learner, Role: "learner", State: "active"}
	h.store.scores[courseID] = 92
	h.store.attendance[uuid.New().String()] = &schoolDomain.AttendanceRecord{
		ID: uuid.New(), ClassID: class.ID, TermID: term.ID, LearnerUserID: learner,
		SessionDate: h.now, State: schoolDomain.AttendancePresent,
	}

	rec := h.do(t, http.MethodGet, "/tenants/acme/school/terms/"+term.ID.String()+"/report-cards", "admin", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("report cards got %d: %s", rec.Code, rec.Body)
	}
	view := decode[reportCardsResponse](t, rec)
	if len(view.Cards) != 1 {
		t.Fatalf("expected one card, got %d", len(view.Cards))
	}
	card := view.Cards[0]
	if len(card.Subjects) != 1 || card.Subjects[0].ScorePercent == nil || *card.Subjects[0].ScorePercent != 92 {
		t.Fatalf("unexpected subject score %#v", card.Subjects)
	}
	if card.Subjects[0].Grade != "A" {
		t.Fatalf("expected configured grade A, got %q", card.Subjects[0].Grade)
	}

	rec = h.do(t, http.MethodPost, "/tenants/acme/school/terms/"+term.ID.String()+"/report-cards/"+learner.String()+"/publish", "admin", map[string]any{})
	if rec.Code != http.StatusOK {
		t.Fatalf("publish got %d: %s", rec.Code, rec.Body)
	}
	published := decode[reportCardDTO](t, rec)
	if published.State != "published" || published.Revision != 1 || published.PublishedAt == nil {
		t.Fatalf("unexpected published card %#v", published)
	}

	h.store.scores[courseID] = 40
	rec = h.do(t, http.MethodGet, "/tenants/acme/school/terms/"+term.ID.String()+"/report-cards", "admin", nil)
	view = decode[reportCardsResponse](t, rec)
	if *view.Cards[0].Subjects[0].ScorePercent != 92 {
		t.Fatal("published card must keep its frozen snapshot")
	}
}

func TestGuardianPortalRequiresVerifiedConsentAndOnlyShowsLinkedChild(t *testing.T) {
	h := newHarness(t, nil, nil)
	year := h.seedYear(t)
	term := h.seedTerm(t, year.ID)
	class := h.seedClass(t, term.ID)
	guardianID := h.seedUser("Ibu Ayu")
	learnerID := h.seedUser("Ayu")
	h.store.roster[rosterKey(class.ID, learnerID)] = &schoolDomain.RosterMember{UserID: learnerID, Role: "learner", State: "active"}

	rec := h.do(t, http.MethodPost, "/tenants/acme/school/guardians", "admin", map[string]any{
		"guardianUserId": guardianID.String(), "learnerUserId": learnerID.String(), "relationship": "mother",
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("add guardian got %d: %s", rec.Code, rec.Body)
	}
	g := decode[guardianDTO](t, rec)

	portal := func() guardianPortalResponse {
		rec := h.doAs(t, guardianID, http.MethodGet, "/tenants/acme/school/guardian-portal", "guardian", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("portal got %d: %s", rec.Code, rec.Body)
		}
		return decode[guardianPortalResponse](t, rec)
	}

	if got := portal(); len(got.Children) != 0 {
		t.Fatalf("unverified guardian must see no children, got %d", len(got.Children))
	}

	h.do(t, http.MethodPost, "/tenants/acme/school/guardians/"+g.ID+"/verify", "admin", map[string]any{})
	if got := portal(); len(got.Children) != 0 {
		t.Fatal("verified without consent must still see no children")
	}

	h.do(t, http.MethodPost, "/tenants/acme/school/guardians/"+g.ID+"/consent", "admin", map[string]any{"granted": true})
	got := portal()
	if len(got.Children) != 1 || got.Children[0].LearnerID != learnerID.String() {
		t.Fatalf("expected the linked child, got %#v", got.Children)
	}
	if got.TuitionReady || got.TuitionState != "unavailable" {
		t.Fatalf("tuition must fail closed without the commerce adapter, got %#v", got)
	}

	h.do(t, http.MethodPost, "/tenants/acme/school/guardians/"+g.ID+"/revoke", "admin", map[string]any{"reason": "court order"})
	if got := portal(); len(got.Children) != 0 {
		t.Fatal("revoked guardian must see no children")
	}
}

func TestGuardianConsentRequiresVerifiedRelationship(t *testing.T) {
	h := newHarness(t, nil, nil)
	guardianID := h.seedUser("Guardian")
	learnerID := h.seedUser("Learner")
	rec := h.do(t, http.MethodPost, "/tenants/acme/school/guardians", "admin", map[string]any{
		"guardianUserId": guardianID.String(), "learnerUserId": learnerID.String(),
	})
	g := decode[guardianDTO](t, rec)
	rec = h.do(t, http.MethodPost, "/tenants/acme/school/guardians/"+g.ID+"/consent", "admin", map[string]any{"granted": true})
	if rec.Code != http.StatusConflict {
		t.Fatalf("consent before verify got %d, want 409", rec.Code)
	}
}

func TestGuardianRoutesDenyLearner(t *testing.T) {
	h := newHarness(t, nil, nil)
	rec := h.do(t, http.MethodGet, "/tenants/acme/school/guardians", "learner", nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("learner reading guardian register got %d, want 403", rec.Code)
	}
}

func TestTuitionAndLiveFailClosedWithoutAdapters(t *testing.T) {
	h := newHarness(t, nil, nil)
	rec := h.do(t, http.MethodGet, "/tenants/acme/school/tuition", "finance", nil)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("tuition without invoice port got %d, want 503: %s", rec.Code, rec.Body)
	}
	classID := uuid.New()
	rec = h.do(t, http.MethodPost, "/tenants/acme/school/live-sessions", "instructor", map[string]any{
		"classId": classID.String(), "title": "Live", "startsAt": "2026-08-10T09:00:00Z", "endsAt": "2026-08-10T10:00:00Z",
	})
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("live without adapter got %d, want 503: %s", rec.Code, rec.Body)
	}
	rec = h.do(t, http.MethodPost, "/tenants/acme/school/tuition/invoices", "finance", map[string]any{
		"learnerUserId": uuid.New().String(), "period": "2026-08", "kind": "spp",
	})
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("invoice without adapter got %d, want 503: %s", rec.Code, rec.Body)
	}
}

func TestLiveSourcedAttendanceFailsClosed(t *testing.T) {
	h := newHarness(t, nil, nil)
	year := h.seedYear(t)
	term := h.seedTerm(t, year.ID)
	class := h.seedClass(t, term.ID)
	learner := h.seedUser("Citra")
	rec := h.do(t, http.MethodPost, "/tenants/acme/school/attendance", "admin", map[string]any{
		"classId": class.ID.String(), "learnerUserId": learner.String(),
		"sessionDate": "2026-08-10", "state": "present", "source": "live",
	})
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("live-sourced attendance got %d, want 503: %s", rec.Code, rec.Body)
	}
}

func TestDecodeRejectsUnknownFields(t *testing.T) {
	h := newHarness(t, nil, nil)
	rec := h.do(t, http.MethodPost, "/tenants/acme/school/academic-years", "admin", map[string]any{
		"name": "Year", "startsAt": "2026-07-01", "endsAt": "2027-06-30", "surprise": true,
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field got %d, want 400", rec.Code)
	}
}

func TestPromotionMovesActiveLearners(t *testing.T) {
	h := newHarness(t, nil, nil)
	year := h.seedYear(t)
	fromTerm := h.seedTerm(t, year.ID)
	toTerm := h.seedTerm(t, year.ID)
	fromClass := h.seedClass(t, fromTerm.ID)
	toClass := h.seedClass(t, toTerm.ID)
	learner := h.seedUser("Dewi")
	h.store.roster[rosterKey(fromClass.ID, learner)] = &schoolDomain.RosterMember{UserID: learner, Role: "learner", State: "active"}

	rec := h.do(t, http.MethodPost, "/tenants/acme/school/promotions", "admin", map[string]any{
		"fromClassId": fromClass.ID.String(), "toTermId": toTerm.ID.String(),
		"toClassId": toClass.ID.String(), "state": "promoted", "reason": "end of year",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("promotion got %d: %s", rec.Code, rec.Body)
	}
	result := decode[map[string]any](t, rec)
	if result["promoted"].(float64) != 1 {
		t.Fatalf("expected one promoted learner, got %#v", result)
	}
	if h.store.roster[rosterKey(fromClass.ID, learner)].State != "transferred" {
		t.Fatal("source placement must be preserved as transferred")
	}
	if h.store.roster[rosterKey(toClass.ID, learner)] == nil {
		t.Fatal("learner must be placed in the target class")
	}
}

// ---------------------------------------------------------------------------
// Seed helpers
// ---------------------------------------------------------------------------

func (h *harness) seedUser(name string) uuid.UUID {
	id := uuid.New()
	h.store.users[id] = name
	return id
}

func (h *harness) seedYear(t *testing.T) *schoolDomain.AcademicYear {
	t.Helper()
	year := &schoolDomain.AcademicYear{
		ID: uuid.New(), TenantID: tenantID, Name: "2026/2027",
		StartsAt:     time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC),
		EndsAt:       time.Date(2027, 6, 30, 0, 0, 0, 0, time.UTC),
		State:        schoolDomain.YearOpen,
		GradingScale: []schoolDomain.GradeBand{{Min: 90, Label: "A"}, {Min: 75, Label: "B"}},
		CreatedAt:    h.now,
	}
	h.store.years[year.ID] = year
	return year
}

func (h *harness) seedTerm(t *testing.T, yearID uuid.UUID) *schoolDomain.Term {
	t.Helper()
	term := &schoolDomain.Term{
		ID: uuid.New(), TenantID: tenantID, AcademicYearID: yearID, Name: "Semester 1",
		Sequence: 1, StartsAt: time.Date(2026, 7, 10, 0, 0, 0, 0, time.UTC),
		EndsAt: time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC), State: schoolDomain.TermPlanned,
		GradingScale: []schoolDomain.GradeBand{{Min: 90, Label: "A"}, {Min: 75, Label: "B"}},
		CreatedAt:    h.now,
	}
	h.store.terms[term.ID] = term
	return term
}

func (h *harness) seedClass(t *testing.T, termID uuid.UUID) *schoolDomain.Class {
	t.Helper()
	class := &schoolDomain.Class{
		ID: uuid.New(), TenantID: tenantID, TermID: termID, Name: "7A", Capacity: 30,
		Subjects: []schoolDomain.Subject{{Name: "Mathematics"}}, CreatedAt: h.now,
	}
	h.store.classes[class.ID] = class
	return class
}

func (h *harness) seedClassWithCourse(t *testing.T, termID, courseID uuid.UUID) *schoolDomain.Class {
	t.Helper()
	class := &schoolDomain.Class{
		ID: uuid.New(), TenantID: tenantID, TermID: termID, Name: "7B", Capacity: 30,
		Subjects: []schoolDomain.Subject{{Name: "Mathematics", CourseID: &courseID}}, CreatedAt: h.now,
	}
	h.store.classes[class.ID] = class
	return class
}
