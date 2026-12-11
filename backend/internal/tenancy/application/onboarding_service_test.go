package application

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	tenancyDomain "github.com/dexotic/dexotic-lms/backend/internal/tenancy/domain"
)

// fakeOnboardingRepo is an in-memory case store. It assigns the case reference
// exactly as the sequence-backed default does.
type fakeOnboardingRepo struct {
	cases  []*tenancyDomain.OnboardingCase
	events map[uuid.UUID][]tenancyDomain.OnboardingEvent
}

func (f *fakeOnboardingRepo) Create(_ context.Context, c *tenancyDomain.OnboardingCase) error {
	for _, existing := range f.cases {
		if existing.CaseRef == c.CaseRef {
			return apperror.New(apperror.CodeConflict, "record already exists")
		}
	}
	c.CaseRef = fmt.Sprintf("SUP-%06d", len(f.cases)+1)
	f.cases = append(f.cases, c)
	return nil
}

func (f *fakeOnboardingRepo) FindByRef(_ context.Context, ref string) (*tenancyDomain.OnboardingCase, error) {
	for _, existing := range f.cases {
		if existing.CaseRef == ref {
			return existing, nil
		}
	}
	return nil, apperror.New(apperror.CodeNotFound, "onboarding case not found")
}

func (f *fakeOnboardingRepo) FindOpenByTarget(_ context.Context, slug string) (*tenancyDomain.OnboardingCase, error) {
	for _, existing := range f.cases {
		if existing.TargetTenantSlug == slug && !existing.Status.IsTerminal() {
			return existing, nil
		}
	}
	return nil, apperror.New(apperror.CodeNotFound, "onboarding case not found")
}

func (f *fakeOnboardingRepo) List(context.Context, int) ([]*tenancyDomain.OnboardingCase, error) {
	return f.cases, nil
}

func (f *fakeOnboardingRepo) AppendEvent(_ context.Context, e *tenancyDomain.OnboardingEvent) error {
	if f.events == nil {
		f.events = map[uuid.UUID][]tenancyDomain.OnboardingEvent{}
	}
	f.events[e.CaseID] = append(f.events[e.CaseID], *e)
	return nil
}

func (f *fakeOnboardingRepo) ListEvents(_ context.Context, caseID uuid.UUID) ([]tenancyDomain.OnboardingEvent, error) {
	return f.events[caseID], nil
}

func newOnboardingService(onboarding *fakeOnboardingRepo, tenants *fakeTenantRepo) *OnboardingService {
	if tenants == nil {
		tenants = &fakeTenantRepo{}
	}
	repos := fakeRepos{tenants: tenants, memberships: &fakeMembershipRepo{}, invitations: &fakeInvitationRepo{}, onboarding: onboarding}
	return NewOnboardingService(fakeFactory{repos: repos}, &fakeTransactor{}, fixedClock{at: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)})
}

const validRoster = "name,email,role,branch\nAyu Lestari,ayu@example.org,instructor,Main\nBudi,budi@example.org,learner,Main\n"

func TestCreateCaseQueuesWithoutProvisioning(t *testing.T) {
	repo := &fakeOnboardingRepo{}
	svc := newOnboardingService(repo, &fakeTenantRepo{})

	view, err := svc.CreateCase(context.Background(), CreateOnboardingCaseInput{
		CustomerName: "Bina Cendekia Foundation",
		TargetTenant: "  Bina-Cendekia ",
		Preset:       tenancyDomain.PresetSchool,
		CSVFileName:  "roster.csv",
		CSV:          validRoster,
		Actor:        actor(),
	})
	if err != nil {
		t.Fatalf("CreateCase error: %v", err)
	}
	if view.Case.Status != tenancyDomain.OnboardingQueued {
		t.Fatalf("status = %q, want queued", view.Case.Status)
	}
	if view.Case.TargetTenantSlug != "bina-cendekia" {
		t.Fatalf("slug = %q, want normalized", view.Case.TargetTenantSlug)
	}
	if view.Case.CaseRef != "SUP-000001" {
		t.Fatalf("caseRef = %q", view.Case.CaseRef)
	}
	if len(view.Case.CSV.Rows) != 2 {
		t.Fatalf("preview rows = %d, want 2", len(view.Case.CSV.Rows))
	}
	if len(view.Case.Steps) == 0 {
		t.Fatal("case has no provisioning steps")
	}
	for _, step := range view.Case.Steps {
		if step.State != "pending" {
			t.Fatalf("step %q state = %q; a case with no worker must not report progress", step.Label, step.State)
		}
	}
	if view.Case.StartedAt != nil {
		t.Fatal("queued case reported a provisioning start time")
	}
	if len(view.Events) != 1 || view.Events[0].Action != "opened assisted onboarding case" {
		t.Fatalf("events = %+v", view.Events)
	}
}

func TestCreateCaseKeepsCsvErrorsVisible(t *testing.T) {
	repo := &fakeOnboardingRepo{}
	svc := newOnboardingService(repo, &fakeTenantRepo{})

	view, err := svc.CreateCase(context.Background(), CreateOnboardingCaseInput{
		CustomerName: "Bina Cendekia Foundation",
		TargetTenant: "bina-cendekia",
		Preset:       tenancyDomain.PresetSchool,
		CSVFileName:  "roster.csv",
		CSV:          "name,email,role,branch\nDadan,dadan.example.org,learner,Main\n",
		Actor:        actor(),
	})
	if err != nil {
		t.Fatalf("CreateCase error: %v", err)
	}
	if view.Case.CSV.Errors != 1 || view.Case.CSV.Valid != 0 {
		t.Fatalf("summary = %+v, want the real row error", view.Case.CSV)
	}
	if view.Case.Status != tenancyDomain.OnboardingQueued {
		t.Fatalf("status = %q; a CSV error must not be hidden as success", view.Case.Status)
	}
}

func TestCreateCaseRejectsTakenTarget(t *testing.T) {
	repo := &fakeOnboardingRepo{}
	tenants := &fakeTenantRepo{findBySlug: func(context.Context, string) (*tenancyDomain.Tenant, error) {
		return &tenancyDomain.Tenant{ID: uuid.New(), Slug: "bina-cendekia"}, nil
	}}
	svc := newOnboardingService(repo, tenants)

	_, err := svc.CreateCase(context.Background(), CreateOnboardingCaseInput{
		CustomerName: "Bina Cendekia Foundation",
		TargetTenant: "bina-cendekia",
		Preset:       tenancyDomain.PresetSchool,
		CSVFileName:  "roster.csv",
		CSV:          validRoster,
		Actor:        actor(),
	})
	if err == nil {
		t.Fatal("CreateCase accepted an already-provisioned target tenant")
	}
	if ae, ok := apperror.As(err); !ok || ae.Code != apperror.CodeConflict {
		t.Fatalf("error = %v, want conflict", err)
	}
}

func TestCreateCaseRejectsSecondOpenCase(t *testing.T) {
	repo := &fakeOnboardingRepo{}
	svc := newOnboardingService(repo, &fakeTenantRepo{})
	input := CreateOnboardingCaseInput{
		CustomerName: "Bina Cendekia Foundation",
		TargetTenant: "bina-cendekia",
		Preset:       tenancyDomain.PresetSchool,
		CSVFileName:  "roster.csv",
		CSV:          validRoster,
		Actor:        actor(),
	}
	if _, err := svc.CreateCase(context.Background(), input); err != nil {
		t.Fatalf("first CreateCase error: %v", err)
	}
	_, err := svc.CreateCase(context.Background(), input)
	if err == nil {
		t.Fatal("CreateCase opened a second case for the same target")
	}
	if ae, ok := apperror.As(err); !ok || ae.Code != apperror.CodeConflict {
		t.Fatalf("error = %v, want conflict", err)
	}
}

func TestCreateCaseRejectsInvalidInput(t *testing.T) {
	svc := newOnboardingService(&fakeOnboardingRepo{}, &fakeTenantRepo{})
	base := CreateOnboardingCaseInput{
		CustomerName: "Bina Cendekia Foundation",
		TargetTenant: "bina-cendekia",
		Preset:       tenancyDomain.PresetSchool,
		CSVFileName:  "roster.csv",
		CSV:          validRoster,
		Actor:        actor(),
	}
	cases := map[string]func(*CreateOnboardingCaseInput){
		"empty customer":  func(in *CreateOnboardingCaseInput) { in.CustomerName = " " },
		"invalid preset":  func(in *CreateOnboardingCaseInput) { in.Preset = "unknown" },
		"invalid slug":    func(in *CreateOnboardingCaseInput) { in.TargetTenant = "Not A Slug" },
		"traversal name":  func(in *CreateOnboardingCaseInput) { in.CSVFileName = "../roster.csv" },
		"empty csv":       func(in *CreateOnboardingCaseInput) { in.CSV = " " },
		"missing columns": func(in *CreateOnboardingCaseInput) { in.CSV = "name,role\nAyu,learner\n" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			in := base
			mutate(&in)
			_, err := svc.CreateCase(context.Background(), in)
			if err == nil {
				t.Fatal("CreateCase accepted invalid input")
			}
			if ae, ok := apperror.As(err); !ok || (ae.Code != apperror.CodeValidation && ae.Code != apperror.CodeConflict) {
				t.Fatalf("error = %v, want validation", err)
			}
		})
	}
}

func TestRequestProvisionDoesNotFakeSuccess(t *testing.T) {
	repo := &fakeOnboardingRepo{}
	svc := newOnboardingService(repo, &fakeTenantRepo{})
	view, err := svc.CreateCase(context.Background(), CreateOnboardingCaseInput{
		CustomerName: "Bina Cendekia Foundation",
		TargetTenant: "bina-cendekia",
		Preset:       tenancyDomain.PresetSchool,
		CSVFileName:  "roster.csv",
		CSV:          validRoster,
		Actor:        actor(),
	})
	if err != nil {
		t.Fatalf("CreateCase error: %v", err)
	}

	provisioned, err := svc.RequestProvision(context.Background(), actor(), strings.ToLower(view.Case.CaseRef))
	if err != nil {
		t.Fatalf("RequestProvision error: %v", err)
	}
	if provisioned.Case.Status != tenancyDomain.OnboardingQueued {
		t.Fatalf("status = %q; a request must not report success", provisioned.Case.Status)
	}
	for _, step := range provisioned.Case.Steps {
		if step.State == "done" || step.State == "active" {
			t.Fatalf("step %q advanced without a worker", step.Label)
		}
	}
	last := provisioned.Events[len(provisioned.Events)-1]
	if last.Action != "requested provisioning run" || !strings.Contains(last.Reason, "No provisioning worker") {
		t.Fatalf("last event = %+v", last)
	}
}

func TestGetCaseIsScopedToCaseReference(t *testing.T) {
	repo := &fakeOnboardingRepo{}
	svc := newOnboardingService(repo, &fakeTenantRepo{})
	if _, err := svc.CreateCase(context.Background(), CreateOnboardingCaseInput{
		CustomerName: "Bina Cendekia Foundation",
		TargetTenant: "bina-cendekia",
		Preset:       tenancyDomain.PresetSchool,
		CSVFileName:  "roster.csv",
		CSV:          validRoster,
		Actor:        actor(),
	}); err != nil {
		t.Fatalf("CreateCase error: %v", err)
	}
	if _, err := svc.GetCase(context.Background(), "SUP-999999"); err == nil {
		t.Fatal("GetCase returned a case that does not exist")
	}
	view, err := svc.GetCase(context.Background(), "sup-000001")
	if err != nil {
		t.Fatalf("GetCase error: %v", err)
	}
	if view.Case.CaseRef != "SUP-000001" {
		t.Fatalf("caseRef = %q", view.Case.CaseRef)
	}
}
