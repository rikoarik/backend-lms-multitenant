package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	entDomain "github.com/dexotic/dexotic-lms/backend/internal/entitlements/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// publicPlansRepo serves a fixed catalogue so the test can prove which versions
// reach the unauthenticated endpoint.
type publicPlansRepo struct {
	plans []entDomain.PlanVersion
}

func (r publicPlansRepo) List(context.Context) ([]entDomain.PlanVersion, error) {
	return r.plans, nil
}
func (r publicPlansRepo) Get(_ context.Context, id uuid.UUID) (*entDomain.PlanVersion, error) {
	for _, plan := range r.plans {
		if plan.ID == id {
			return &plan, nil
		}
	}
	return nil, apperror.New(apperror.CodeNotFound, "plan not found")
}
func (r publicPlansRepo) Create(context.Context, *entDomain.PlanVersion) error       { return nil }
func (r publicPlansRepo) ReplaceDraft(context.Context, *entDomain.PlanVersion) error { return nil }
func (r publicPlansRepo) Publish(context.Context, uuid.UUID, time.Time) error        { return nil }
func (r publicPlansRepo) MaxVersion(context.Context, string) (int, error)            { return 0, nil }
func (r publicPlansRepo) CountPublishedUsing(context.Context, string) (int, error)   { return 0, nil }

// publicPlansRepos satisfies the minimum surface PublicPlans touches. Any other
// accessor panics, which is what makes the test meaningful: the public use case
// must not reach them.
type publicPlansRepos struct{ plans publicPlansRepo }

func (r publicPlansRepos) Plans() PlanRepo { return r.plans }

func (r publicPlansRepos) Modules() ModuleRepo { panic("Modules() must not be used by PublicPlans") }
func (r publicPlansRepos) Subscriptions() SubscriptionRepo {
	panic("Subscriptions() must not be used by PublicPlans")
}
func (r publicPlansRepos) TenantModules() TenantModuleRepo {
	panic("TenantModules() must not be used by PublicPlans")
}
func (r publicPlansRepos) Branding() BrandingRepo {
	panic("Branding() must not be used by PublicPlans")
}
func (r publicPlansRepos) Domains() DomainRepo { panic("Domains() must not be used by PublicPlans") }
func (r publicPlansRepos) Changes() ChangeRepo { panic("Changes() must not be used by PublicPlans") }
func (r publicPlansRepos) Tenants() TenantDirectory {
	panic("Tenants() must not be used by PublicPlans")
}
func (r publicPlansRepos) Outbox() OutboxPublisher { panic("Outbox() must not be used by PublicPlans") }
func (r publicPlansRepos) Audit() AuditRepo        { panic("Audit() must not be used by PublicPlans") }

type publicPlansFactory struct{ repos publicPlansRepos }

func (f publicPlansFactory) For(db.Executor) Repos { return f.repos }

type publicPlansTx struct{}

func (publicPlansTx) Do(_ context.Context, _ db.Scope, fn func(db.Executor) error) error {
	return fn(nil)
}

type publicPlansClock struct{}

func (publicPlansClock) Now() time.Time { return time.Unix(0, 0).UTC() }

func planVersion(key, name string, version int, status entDomain.PlanStatus) entDomain.PlanVersion {
	effective := publicPlansClock{}.Now()
	return entDomain.PlanVersion{
		EffectiveAt: &effective,
		PlanKey:     key,
		PlanName:    name,
		Version:     version,
		Status:      status,
		Currency:    "IDR",
	}
}

// TestPublicPlansServesOnlyLatestPublished is the contract the landing page
// depends on: drafts and superseded versions must never be public.
func TestPublicPlansServesOnlyLatestEffectivePublished(t *testing.T) {
	future := publicPlansClock{}.Now().Add(time.Hour)
	scheduled := planVersion("pro", "Pro", 4, entDomain.PlanStatusPublished)
	scheduled.EffectiveAt = &future
	futureOnly := planVersion("scheduled", "Scheduled", 1, entDomain.PlanStatusPublished)
	futureOnly.EffectiveAt = &future
	undated := planVersion("undated", "Undated", 1, entDomain.PlanStatusPublished)
	undated.EffectiveAt = nil
	repo := publicPlansRepo{plans: []entDomain.PlanVersion{
		scheduled, futureOnly, undated,
		planVersion("pro", "Pro", 1, entDomain.PlanStatusPublished),
		planVersion("pro", "Pro", 2, entDomain.PlanStatusPublished),
		planVersion("pro", "Pro", 3, entDomain.PlanStatusDraft),
		planVersion("basic", "Basic", 1, entDomain.PlanStatusPublished),
		planVersion("legacy", "Legacy", 1, entDomain.PlanStatusRetired),
	}}
	svc := NewService(
		publicPlansFactory{repos: publicPlansRepos{plans: repo}},
		publicPlansTx{},
		publicPlansClock{},
		nil,
	)

	got, err := svc.PublicPlans(context.Background())
	if err != nil {
		t.Fatalf("PublicPlans: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("plan count = %d, want 2 (one latest published per key)", len(got))
	}
	byKey := make(map[string]int, len(got))
	for _, plan := range got {
		byKey[plan.PlanKey] = plan.Version
		if plan.Status != entDomain.PlanStatusPublished {
			t.Fatalf("%s leaked a %s snapshot", plan.PlanKey, plan.Status)
		}
	}
	if byKey["pro"] != 2 {
		t.Fatalf("pro version = %d, want the newest published (2), not the draft (3)", byKey["pro"])
	}
	if _, ok := byKey["legacy"]; ok {
		t.Fatal("retired plan was published to the landing page")
	}
	if got[0].PlanKey != "basic" {
		t.Fatalf("plans are not ordered by key: first = %q", got[0].PlanKey)
	}
}

func TestAssignSubscriptionRejectsIneffectivePlanBeforeWrites(t *testing.T) {
	future := publicPlansClock{}.Now().Add(time.Hour)
	for _, tc := range []struct {
		name        string
		status      entDomain.PlanStatus
		effectiveAt *time.Time
	}{
		{name: "scheduled", status: entDomain.PlanStatusPublished, effectiveAt: &future},
		{name: "undated", status: entDomain.PlanStatusPublished},
		{name: "draft", status: entDomain.PlanStatusDraft},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan := planVersion("starter", "Starter", 1, tc.status)
			plan.ID, plan.EffectiveAt = uuid.New(), tc.effectiveAt
			svc := NewService(
				publicPlansFactory{repos: publicPlansRepos{plans: publicPlansRepo{plans: []entDomain.PlanVersion{plan}}}},
				publicPlansTx{}, publicPlansClock{}, nil,
			)
			_, err := svc.AssignSubscription(context.Background(), authn.Actor{UserID: uuid.New()}, uuid.New(), plan.ID)
			if ae, ok := apperror.As(err); !ok || ae.Code != apperror.CodeConflict {
				t.Fatalf("AssignSubscription error = %v, want conflict", err)
			}
		})
	}
}

// TestPublicPlansEmptyCatalogueIsNotAnError keeps the landing page renderable
// before an operator publishes anything.
func TestPublicPlansEmptyCatalogueIsNotAnError(t *testing.T) {
	svc := NewService(
		publicPlansFactory{repos: publicPlansRepos{plans: publicPlansRepo{}}},
		publicPlansTx{},
		publicPlansClock{},
		nil,
	)
	got, err := svc.PublicPlans(context.Background())
	if err != nil {
		t.Fatalf("PublicPlans: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("plan count = %d, want 0", len(got))
	}
}
