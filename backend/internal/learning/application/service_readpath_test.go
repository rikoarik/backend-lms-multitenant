package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/learning/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// This file guards the property that read paths must not open a transaction
// while another one is open. every request that did that could hold one pooled
// connection while waiting for a second one, which starves a small pool under
// concurrency (see REPORT.md P-01).

// scopeGuard tracks whether a tenant transaction is currently open. The
// directory adapter opens its own pool transaction in production, so it must
// also refuse to run while the caller already holds one.
type scopeGuard struct {
	t     *testing.T
	depth int
}

func (g *scopeGuard) enter(what string) {
	if g.depth > 0 {
		g.t.Fatalf("%s opened a second transaction while one was already open (depth %d); "+
			"a request must never hold one pooled connection while waiting for another", what, g.depth)
	}
	g.depth++
}

func (g *scopeGuard) leave() { g.depth-- }

// countingTransactor counts the caller's transactions and guards nesting.
type countingTransactor struct {
	guard *scopeGuard
	calls int
}

func (x *countingTransactor) Do(ctx context.Context, _ db.Scope, fn func(db.Executor) error) error {
	x.guard.enter("service transaction")
	x.calls++
	err := fn(nil)
	x.guard.leave()
	return err
}

// batchDirectory records how the service resolved identities.
type batchDirectory struct {
	t          *testing.T
	guard      *scopeGuard
	singleHits int
	batchHits  int
	batchSizes []int
	names      map[uuid.UUID]string
}

func (d *batchDirectory) LookupByEmail(context.Context, uuid.UUID, string) (*UserRef, error) {
	d.t.Fatal("read path used LookupByEmail")
	return nil, nil
}

func (d *batchDirectory) LookupByID(_ context.Context, _ uuid.UUID, id uuid.UUID) (*UserRef, error) {
	d.singleHits++
	d.guard.enter("directory LookupByID")
	defer d.guard.leave()
	if name, ok := d.names[id]; ok {
		return &UserRef{ID: id, DisplayName: name}, nil
	}
	return nil, nil
}

func (d *batchDirectory) LookupByIDs(_ context.Context, _ uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]UserRef, error) {
	d.batchHits++
	d.guard.enter("directory batch lookup")
	defer d.guard.leave()
	d.batchSizes = append(d.batchSizes, len(ids))
	out := make(map[uuid.UUID]UserRef, len(ids))
	for _, id := range ids {
		if name, ok := d.names[id]; ok {
			out[id] = UserRef{ID: id, DisplayName: name}
		}
	}
	return out, nil
}

type openGate struct{}

func (openGate) LearningEnabled(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return true, nil
}

// stubRepos implements every repository port. Unused methods fail loudly so a
// test never silently depends on a method it did not configure.
type stubRepos struct {
	courses       []domain.Course
	offerings     []domain.Offering
	enrollments   []domain.Enrollment
	enrollmentErr error
}

func (s stubRepos) Courses() CourseRepo     { return stubCourses{s} }
func (s stubRepos) Versions() VersionRepo   { return stubVersions{} }
func (s stubRepos) Offerings() OfferingRepo { return stubOfferings{s} }
func (s stubRepos) Enrollments() EnrollmentRepo {
	return stubEnrollments{s}
}
func (s stubRepos) Progress() ProgressRepo { return stubProgress{} }

type stubCourses struct{ s stubRepos }

func (stubCourses) Create(context.Context, *domain.Course) error { panic("unused") }
func (c stubCourses) Get(_ context.Context, _, id uuid.UUID) (*domain.Course, error) {
	for i := range c.s.courses {
		if c.s.courses[i].ID == id {
			return &c.s.courses[i], nil
		}
	}
	panic("unused Get")
}
func (c stubCourses) GetForUpdate(ctx context.Context, tenantID, id uuid.UUID) (*domain.Course, error) {
	return c.Get(ctx, tenantID, id)
}
func (c stubCourses) List(context.Context, uuid.UUID, *uuid.UUID) ([]domain.Course, error) {
	return c.s.courses, nil
}
func (stubCourses) Update(context.Context, *domain.Course) error { panic("unused") }
func (stubCourses) UpdateMetadata(context.Context, uuid.UUID, uuid.UUID, string, string, time.Time) error {
	return nil
}
func (stubCourses) ReplaceDraft(context.Context, uuid.UUID, uuid.UUID, []domain.Section) error {
	panic("unused")
}
func (stubCourses) SetCurrentVersion(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, time.Time) error {
	panic("unused")
}
func (stubCourses) Archive(context.Context, uuid.UUID, uuid.UUID, time.Time) error { panic("unused") }

type stubVersions struct{}

func (stubVersions) Create(context.Context, *domain.Version) error { panic("unused") }
func (stubVersions) Get(context.Context, uuid.UUID, uuid.UUID) (*domain.Version, error) {
	panic("unused")
}
func (stubVersions) ListForCourse(context.Context, uuid.UUID, uuid.UUID) ([]domain.Version, error) {
	return nil, nil
}
func (stubVersions) MaxVersion(context.Context, uuid.UUID, uuid.UUID) (int, error) { panic("unused") }
func (stubVersions) SupersedeOthers(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error {
	panic("unused")
}

type stubOfferings struct{ s stubRepos }

func (stubOfferings) Create(context.Context, *domain.Offering) error { panic("unused") }
func (stubOfferings) Update(context.Context, *domain.Offering) error { panic("unused") }
func (o stubOfferings) Get(_ context.Context, _, id uuid.UUID) (*domain.Offering, error) {
	for i := range o.s.offerings {
		if o.s.offerings[i].ID == id {
			return &o.s.offerings[i], nil
		}
	}
	panic("unused Get offering")
}
func (o stubOfferings) GetForUpdate(ctx context.Context, tenantID, id uuid.UUID) (*domain.Offering, error) {
	return o.Get(ctx, tenantID, id)
}
func (o stubOfferings) List(context.Context, uuid.UUID, *uuid.UUID) ([]domain.Offering, error) {
	return o.s.offerings, nil
}
func (stubOfferings) ListForLearner(context.Context, uuid.UUID, uuid.UUID) ([]domain.Offering, error) {
	return nil, nil
}

type stubEnrollments struct{ s stubRepos }

func (stubEnrollments) Create(context.Context, *domain.Enrollment) error { panic("unused") }
func (stubEnrollments) Update(context.Context, *domain.Enrollment) error { panic("unused") }
func (stubEnrollments) Get(context.Context, uuid.UUID, uuid.UUID) (*domain.Enrollment, error) {
	panic("unused")
}
func (stubEnrollments) GetByOfferingEmail(context.Context, uuid.UUID, uuid.UUID, string) (*domain.Enrollment, error) {
	panic("unused")
}
func (e stubEnrollments) GetByOfferingLearner(_ context.Context, _, offeringID, learnerID uuid.UUID) (*domain.Enrollment, error) {
	if e.s.enrollmentErr != nil {
		return nil, e.s.enrollmentErr
	}
	for i := range e.s.enrollments {
		enrollment := &e.s.enrollments[i]
		if enrollment.OfferingID == offeringID && enrollment.LearnerUserID != nil && *enrollment.LearnerUserID == learnerID {
			return enrollment, nil
		}
	}
	return nil, apperror.New(apperror.CodeNotFound, "enrollment not found")
}
func (e stubEnrollments) ListForOffering(context.Context, uuid.UUID, uuid.UUID) ([]domain.Enrollment, error) {
	return e.s.enrollments, nil
}
func (stubEnrollments) ListForLearner(context.Context, uuid.UUID, uuid.UUID) ([]domain.Enrollment, error) {
	return nil, nil
}
func (stubEnrollments) CountByState(context.Context, uuid.UUID, uuid.UUID, domain.EnrollmentState) (int, error) {
	return 0, nil
}
func (stubEnrollments) MaxWaitlistPosition(context.Context, uuid.UUID, uuid.UUID) (int, error) {
	panic("unused")
}

type stubProgress struct{}

func (stubProgress) Upsert(context.Context, *domain.ProgressRecord) error { panic("unused") }
func (stubProgress) Get(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*domain.ProgressRecord, error) {
	panic("unused")
}
func (stubProgress) ListForEnrollment(context.Context, uuid.UUID, uuid.UUID) ([]domain.ProgressRecord, error) {
	return nil, nil
}

type stubFactory struct{ repos stubRepos }

func (f stubFactory) For(db.Executor) Repos { return f.repos }

type fixedClock struct{}

func (fixedClock) Now() time.Time { return time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC) }

func newPerfService(t *testing.T, repos stubRepos) (*Service, *countingTransactor, *batchDirectory) {
	t.Helper()
	guard := &scopeGuard{t: t}
	tx := &countingTransactor{guard: guard}
	dir := &batchDirectory{t: t, guard: guard, names: map[uuid.UUID]string{}}
	svc := NewService(stubFactory{repos: repos}, tx, fixedClock{}, dir, nil, openGate{})
	return svc, tx, dir
}

func ownerAccess() (authn.Actor, WorkspaceAccess) {
	tenantID := uuid.New()
	actor := authn.Actor{UserID: uuid.New(), Email: "owner@example.com", DisplayName: "Owner"}
	return actor, WorkspaceAccess{TenantID: tenantID, TenantSlug: "t", Role: "owner"}
}

// TestListCoursesResolvesOwnersInOneBatch is the regression for P-01/P-02: one
// transaction for the read, one batch for every owner name, and no nested scope.
func TestListCoursesResolvesOwnersInOneBatch(t *testing.T) {
	o1, o2 := uuid.New(), uuid.New()
	repos := stubRepos{courses: []domain.Course{
		{ID: uuid.New(), OwnerUserID: &o1},
		{ID: uuid.New(), OwnerUserID: &o2},
		{ID: uuid.New()}, // no owner must not be looked up
	}}
	svc, tx, dir := newPerfService(t, repos)
	dir.names[o1] = "Ada"
	dir.names[o2] = "Grace"

	actor, access := ownerAccess()
	views, err := svc.ListCourses(context.Background(), actor, access, nil)
	if err != nil {
		t.Fatalf("ListCourses: %v", err)
	}
	if len(views) != 3 {
		t.Fatalf("got %d views, want 3", len(views))
	}
	if views[0].OwnerName != "Ada" || views[1].OwnerName != "Grace" || views[2].OwnerName != "" {
		t.Fatalf("owner names = %q/%q/%q", views[0].OwnerName, views[1].OwnerName, views[2].OwnerName)
	}
	if dir.singleHits != 0 {
		t.Fatalf("per-owner lookups = %d, want 0 (batch only)", dir.singleHits)
	}
	if dir.batchHits != 1 || len(dir.batchSizes) != 1 || dir.batchSizes[0] != 2 {
		t.Fatalf("batch lookups = %v (sizes %v), want one call with 2 ids", dir.batchHits, dir.batchSizes)
	}
	if tx.calls != 1 {
		t.Fatalf("transactions = %d, want 1", tx.calls)
	}
}

// TestEnrollmentsResolvesRosterInOneBatch covers the worst case: one lookup per
// learner inside the roster transaction.
func TestEnrollmentsResolvesRosterInOneBatch(t *testing.T) {
	learnerA, learnerB := uuid.New(), uuid.New()
	offeringID := uuid.New()
	repos := stubRepos{
		courses:   []domain.Course{{ID: uuid.New()}},
		offerings: []domain.Offering{{ID: offeringID, CourseID: uuid.New()}},
	}
	repos.offerings[0].CourseID = repos.courses[0].ID
	repos.enrollments = []domain.Enrollment{
		{ID: uuid.New(), OfferingID: offeringID, LearnerUserID: &learnerA},
		{ID: uuid.New(), OfferingID: offeringID, LearnerUserID: &learnerB},
		{ID: uuid.New(), OfferingID: offeringID, LearnerUserID: &learnerA},
	}
	svc, tx, dir := newPerfService(t, repos)
	dir.names[learnerA] = "A"
	dir.names[learnerB] = "B"

	actor, access := ownerAccess()
	_, views, err := svc.Enrollments(context.Background(), actor, access, offeringID)
	if err != nil {
		t.Fatalf("Enrollments: %v", err)
	}
	if len(views) != 3 || views[0].LearnerName != "A" || views[1].LearnerName != "B" {
		t.Fatalf("roster names = %+v", views)
	}
	if dir.singleHits != 0 {
		t.Fatalf("per-learner lookups = %d, want 0", dir.singleHits)
	}
	if dir.batchSizes[0] != 2 {
		t.Fatalf("batch size = %v, want 2 distinct learners", dir.batchSizes)
	}
	if tx.calls != 1 {
		t.Fatalf("transactions = %d, want 1", tx.calls)
	}
}

// TestGetCourseDoesNotNestTransaction pins the single-row read path.
func TestGetCourseDoesNotNestTransaction(t *testing.T) {
	owner := uuid.New()
	course := domain.Course{ID: uuid.New(), OwnerUserID: &owner}
	svc, tx, dir := newPerfService(t, stubRepos{courses: []domain.Course{course}})
	dir.names[owner] = "Ada"

	actor, access := ownerAccess()
	view, err := svc.GetCourse(context.Background(), actor, access, course.ID)
	if err != nil {
		t.Fatalf("GetCourse: %v", err)
	}
	if view.OwnerName != "Ada" {
		t.Fatalf("OwnerName = %q", view.OwnerName)
	}
	if tx.calls != 1 {
		t.Fatalf("transactions = %d, want 1", tx.calls)
	}
}
