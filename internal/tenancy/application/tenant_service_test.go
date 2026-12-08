package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
	tenancyDomain "github.com/dexotic/dexotic-lms/internal/tenancy/domain"

	orgDomain "github.com/dexotic/dexotic-lms/internal/organization/domain"
)

// --- fakes ------------------------------------------------------------------

type fakeTransactor struct{ calls int }

func (f *fakeTransactor) Do(_ context.Context, _ db.Scope, fn func(db.Executor) error) error {
	f.calls++
	return fn(nil)
}

type fakeTenantRepo struct {
	findBySlug func(ctx context.Context, slug string) (*tenancyDomain.Tenant, error)
	findByID   func(ctx context.Context, id uuid.UUID) (*tenancyDomain.Tenant, error)
}

func (f *fakeTenantRepo) FindByID(ctx context.Context, id uuid.UUID) (*tenancyDomain.Tenant, error) {
	if f.findByID != nil {
		return f.findByID(ctx, id)
	}
	return nil, apperror.New(apperror.CodeNotFound, "tenant not found")
}
func (f *fakeTenantRepo) FindBySlug(ctx context.Context, slug string) (*tenancyDomain.Tenant, error) {
	if f.findBySlug != nil {
		return f.findBySlug(ctx, slug)
	}
	return nil, apperror.New(apperror.CodeNotFound, "tenant not found")
}
func (f *fakeTenantRepo) Create(context.Context, *tenancyDomain.Tenant) error { return nil }
func (f *fakeTenantRepo) Update(context.Context, *tenancyDomain.Tenant) error { return nil }

type fakeMembershipRepo struct {
	find func(ctx context.Context, tenantID, userID uuid.UUID) (*tenancyDomain.Membership, error)
	list []tenancyDomain.Member
}

func (f *fakeMembershipRepo) FindByID(context.Context, uuid.UUID) (*tenancyDomain.Membership, error) {
	return nil, apperror.New(apperror.CodeNotFound, "membership not found")
}
func (f *fakeMembershipRepo) FindByTenantAndUser(ctx context.Context, tenantID, userID uuid.UUID) (*tenancyDomain.Membership, error) {
	if f.find != nil {
		return f.find(ctx, tenantID, userID)
	}
	return nil, apperror.New(apperror.CodeNotFound, "membership not found")
}
func (f *fakeMembershipRepo) Create(context.Context, *tenancyDomain.Membership) error { return nil }
func (f *fakeMembershipRepo) ListByUser(context.Context, uuid.UUID) ([]tenancyDomain.Membership, error) {
	return nil, nil
}
func (f *fakeMembershipRepo) ListByTenant(context.Context, uuid.UUID) ([]tenancyDomain.Member, error) {
	return f.list, nil
}

type fakeInvitationRepo struct {
	find        func(ctx context.Context, hash string) (*tenancyDomain.Invitation, error)
	findByID    func(ctx context.Context, id uuid.UUID) (*tenancyDomain.Invitation, error)
	listByEmail func(ctx context.Context, email string) ([]tenancyDomain.Invitation, error)
	declined    []uuid.UUID
	list        []tenancyDomain.Invitation
	created     []*tenancyDomain.Invitation
}

func (f *fakeInvitationRepo) FindByTokenHash(ctx context.Context, hash string) (*tenancyDomain.Invitation, error) {
	if f.find != nil {
		return f.find(ctx, hash)
	}
	return nil, apperror.New(apperror.CodeNotFound, "invitation not found")
}
func (f *fakeInvitationRepo) FindByID(ctx context.Context, id uuid.UUID) (*tenancyDomain.Invitation, error) {
	if f.findByID != nil {
		return f.findByID(ctx, id)
	}
	return nil, apperror.New(apperror.CodeNotFound, "invitation not found")
}
func (f *fakeInvitationRepo) ListByTenant(context.Context, uuid.UUID) ([]tenancyDomain.Invitation, error) {
	return f.list, nil
}
func (f *fakeInvitationRepo) Create(_ context.Context, inv *tenancyDomain.Invitation) error {
	f.created = append(f.created, inv)
	return nil
}
func (f *fakeInvitationRepo) ListByEmail(ctx context.Context, email string) ([]tenancyDomain.Invitation, error) {
	if f.listByEmail != nil {
		return f.listByEmail(ctx, email)
	}
	return nil, nil
}
func (f *fakeInvitationRepo) MarkAccepted(context.Context, uuid.UUID, time.Time) error { return nil }
func (f *fakeInvitationRepo) MarkDeclined(_ context.Context, id uuid.UUID, _ time.Time) error {
	f.declined = append(f.declined, id)
	return nil
}

type fakeBranchRepo struct{}

func (fakeBranchRepo) FindByTenantAndCode(context.Context, uuid.UUID, string) (*orgDomain.Branch, error) {
	return nil, apperror.New(apperror.CodeNotFound, "branch not found")
}
func (fakeBranchRepo) ListByTenant(context.Context, uuid.UUID) ([]orgDomain.Branch, error) {
	return nil, nil
}
func (fakeBranchRepo) Create(context.Context, *orgDomain.Branch) error { return nil }

type fakeOutbox struct{}

func (fakeOutbox) PublishTenantProvisioned(context.Context, uuid.UUID, string, string, string) error {
	return nil
}
func (fakeOutbox) PublishMemberInvited(context.Context, uuid.UUID, uuid.UUID, string, string, string) error {
	return nil
}
func (fakeOutbox) PublishMemberJoined(context.Context, uuid.UUID, uuid.UUID, string, string) error {
	return nil
}

type fakeWhiteLabelRepo struct {
	latest  *tenancyDomain.WhiteLabelRequest
	created []*tenancyDomain.WhiteLabelRequest
}

func (f *fakeWhiteLabelRepo) FindLatestByTenant(context.Context, uuid.UUID) (*tenancyDomain.WhiteLabelRequest, error) {
	if f.latest != nil {
		return f.latest, nil
	}
	return nil, apperror.New(apperror.CodeNotFound, "white-label request not found")
}

func (f *fakeWhiteLabelRepo) Create(_ context.Context, req *tenancyDomain.WhiteLabelRequest) error {
	f.created = append(f.created, req)
	return nil
}

type fakeRepos struct {
	tenants     *fakeTenantRepo
	memberships *fakeMembershipRepo
	invitations *fakeInvitationRepo
	onboarding  *fakeOnboardingRepo
	whiteLabel  *fakeWhiteLabelRepo
}

func (f fakeRepos) Tenants() TenantRepo         { return f.tenants }
func (f fakeRepos) Memberships() MembershipRepo { return f.memberships }
func (f fakeRepos) Invitations() InvitationRepo { return f.invitations }
func (f fakeRepos) Branches() BranchRepo        { return fakeBranchRepo{} }
func (f fakeRepos) Onboarding() OnboardingRepo {
	if f.onboarding != nil {
		return f.onboarding
	}
	return &fakeOnboardingRepo{}
}
func (f fakeRepos) WhiteLabel() WhiteLabelRepo {
	if f.whiteLabel != nil {
		return f.whiteLabel
	}
	return &fakeWhiteLabelRepo{}
}
func (f fakeRepos) Outbox() OutboxPublisher { return fakeOutbox{} }

type fakeFactory struct{ repos fakeRepos }

func (f fakeFactory) For(db.Executor) Repos { return f.repos }

type fixedClock struct{ at time.Time }

func (c fixedClock) Now() time.Time { return c.at }

func newService(tenants *fakeTenantRepo, memberships *fakeMembershipRepo, invitations *fakeInvitationRepo) (*TenantService, *fakeTransactor) {
	return newServiceWithWhiteLabel(tenants, memberships, invitations, &fakeWhiteLabelRepo{})
}

func newServiceWithWhiteLabel(
	tenants *fakeTenantRepo, memberships *fakeMembershipRepo,
	invitations *fakeInvitationRepo, whiteLabel *fakeWhiteLabelRepo,
) (*TenantService, *fakeTransactor) {
	tx := &fakeTransactor{}
	repos := fakeRepos{tenants: tenants, memberships: memberships, invitations: invitations, whiteLabel: whiteLabel}
	return NewTenantService(fakeFactory{repos: repos}, tx, fixedClock{at: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}, nil), tx
}

func actor() authn.Actor {
	return authn.Actor{UserID: uuid.New(), Email: "owner@example.com", DisplayName: "Owner"}
}

// --- CheckSlug --------------------------------------------------------------

func TestCheckSlugNotFoundIsAvailable(t *testing.T) {
	svc, _ := newService(&fakeTenantRepo{}, &fakeMembershipRepo{}, &fakeInvitationRepo{})
	available, normalized, err := svc.CheckSlug(context.Background(), "  Acme-School ")
	if err != nil {
		t.Fatalf("CheckSlug returned error: %v", err)
	}
	if !available || normalized != "acme-school" {
		t.Fatalf("available=%v normalized=%q, want true/acme-school", available, normalized)
	}
}

func TestCheckSlugTaken(t *testing.T) {
	tenantID := uuid.New()
	tenants := &fakeTenantRepo{findBySlug: func(context.Context, string) (*tenancyDomain.Tenant, error) {
		return &tenancyDomain.Tenant{ID: tenantID, Slug: "acme"}, nil
	}}
	svc, _ := newService(tenants, &fakeMembershipRepo{}, &fakeInvitationRepo{})
	available, _, err := svc.CheckSlug(context.Background(), "acme")
	if err != nil {
		t.Fatalf("CheckSlug returned error: %v", err)
	}
	if available {
		t.Fatal("CheckSlug reported a taken slug as available")
	}
}

// A repository failure must never be reported as "available": an outage is not
// a free slug.
func TestCheckSlugPropagatesRepositoryFailure(t *testing.T) {
	tenants := &fakeTenantRepo{findBySlug: func(context.Context, string) (*tenancyDomain.Tenant, error) {
		return nil, apperror.New(apperror.CodeInternal, "database operation failed")
	}}
	svc, _ := newService(tenants, &fakeMembershipRepo{}, &fakeInvitationRepo{})
	available, _, err := svc.CheckSlug(context.Background(), "acme")
	if err == nil {
		t.Fatal("CheckSlug swallowed a repository failure")
	}
	if ae, ok := apperror.As(err); !ok || ae.Code != apperror.CodeInternal {
		t.Fatalf("CheckSlug error = %v, want internal", err)
	}
	_ = available // callers must gate on err, never on this value
}

func TestCheckSlugRejectsReservedBeforeQuery(t *testing.T) {
	tenants := &fakeTenantRepo{findBySlug: func(context.Context, string) (*tenancyDomain.Tenant, error) {
		t.Fatal("repository must not be queried for a reserved slug")
		return nil, nil
	}}
	svc, tx := newService(tenants, &fakeMembershipRepo{}, &fakeInvitationRepo{})
	_, _, err := svc.CheckSlug(context.Background(), "admin")
	if err == nil {
		t.Fatal("CheckSlug accepted a reserved slug")
	}
	if tx.calls != 0 {
		t.Fatalf("CheckSlug ran %d transactions for an invalid slug, want 0", tx.calls)
	}
}

// --- InviteMember -----------------------------------------------------------

func TestInviteRejectsOwnerRole(t *testing.T) {
	svc, tx := newService(&fakeTenantRepo{}, &fakeMembershipRepo{}, &fakeInvitationRepo{})
	_, err := svc.InviteMember(context.Background(), InviteInput{
		TenantID: uuid.New(), Email: "person@example.com", Role: tenancyDomain.RoleOwner, Actor: actor(),
	})
	if err == nil {
		t.Fatal("InviteMember allowed the owner role")
	}
	if tx.calls != 0 {
		t.Fatalf("InviteMember ran %d transactions for a rejected role, want 0", tx.calls)
	}
}

func TestInviteRequiresManager(t *testing.T) {
	tenantID := uuid.New()
	members := &fakeMembershipRepo{find: func(context.Context, uuid.UUID, uuid.UUID) (*tenancyDomain.Membership, error) {
		return &tenancyDomain.Membership{ID: uuid.New(), TenantID: tenantID, Role: tenancyDomain.RoleLearner, Status: tenancyDomain.MembershipActive}, nil
	}}
	svc, _ := newService(&fakeTenantRepo{}, members, &fakeInvitationRepo{})
	_, err := svc.InviteMember(context.Background(), InviteInput{
		TenantID: tenantID, Email: "person@example.com", Role: tenancyDomain.RoleLearner, Actor: actor(),
	})
	if err == nil {
		t.Fatal("InviteMember allowed a learner to invite")
	}
}

func TestInviteAllowsManager(t *testing.T) {
	tenantID := uuid.New()
	members := &fakeMembershipRepo{find: func(context.Context, uuid.UUID, uuid.UUID) (*tenancyDomain.Membership, error) {
		return &tenancyDomain.Membership{ID: uuid.New(), TenantID: tenantID, Role: tenancyDomain.RoleAdmin, Status: tenancyDomain.MembershipActive}, nil
	}}
	svc, _ := newService(&fakeTenantRepo{}, members, &fakeInvitationRepo{})
	out, err := svc.InviteMember(context.Background(), InviteInput{
		TenantID: tenantID, Email: "Person@Example.com", Role: tenancyDomain.RoleInstructor, Actor: actor(),
	})
	if err != nil {
		t.Fatalf("InviteMember returned error: %v", err)
	}
	if out.RawToken == "" || out.Invitation.TokenHash == "" {
		t.Fatal("InviteMember did not issue a token and hash")
	}
	if out.Invitation.Email != "person@example.com" {
		t.Fatalf("invitation email = %q, want lowercased", out.Invitation.Email)
	}
}

// --- AcceptInvitation -------------------------------------------------------

func TestAcceptRejectsEmailMismatch(t *testing.T) {
	invites := &fakeInvitationRepo{find: func(context.Context, string) (*tenancyDomain.Invitation, error) {
		return &tenancyDomain.Invitation{
			ID: uuid.New(), TenantID: uuid.New(), Email: "other@example.com", Role: tenancyDomain.RoleLearner,
			TokenHash: "hash", ExpiresAt: time.Now().Add(time.Hour),
		}, nil
	}}
	svc, _ := newService(&fakeTenantRepo{}, &fakeMembershipRepo{}, invites)
	_, err := svc.AcceptInvitation(context.Background(), AcceptInput{RawToken: "token", Actor: actor()})
	if err == nil {
		t.Fatal("AcceptInvitation accepted a token bound to another email")
	}
}

func TestAcceptRejectsExpired(t *testing.T) {
	invites := &fakeInvitationRepo{find: func(context.Context, string) (*tenancyDomain.Invitation, error) {
		return &tenancyDomain.Invitation{
			ID: uuid.New(), TenantID: uuid.New(), Email: "owner@example.com", Role: tenancyDomain.RoleLearner,
			TokenHash: "hash", ExpiresAt: time.Now().Add(-time.Hour),
		}, nil
	}}
	svc, _ := newService(&fakeTenantRepo{}, &fakeMembershipRepo{}, invites)
	_, err := svc.AcceptInvitation(context.Background(), AcceptInput{RawToken: "token", Actor: actor()})
	if err == nil {
		t.Fatal("AcceptInvitation accepted an expired invitation")
	}
}

func TestAcceptRequiresTokenOrID(t *testing.T) {
	svc, tx := newService(&fakeTenantRepo{}, &fakeMembershipRepo{}, &fakeInvitationRepo{})
	_, err := svc.AcceptInvitation(context.Background(), AcceptInput{Actor: actor()})
	if err == nil {
		t.Fatal("AcceptInvitation accepted an empty request")
	}
	if tx.calls != 0 {
		t.Fatalf("AcceptInvitation ran %d transactions without a token, want 0", tx.calls)
	}
}

func TestAcceptByIDRequiresVerifiedEmail(t *testing.T) {
	svc, tx := newService(&fakeTenantRepo{}, &fakeMembershipRepo{}, &fakeInvitationRepo{})
	id := uuid.New()
	_, err := svc.AcceptInvitation(context.Background(), AcceptInput{InvitationID: &id, Actor: actor()})
	if err == nil {
		t.Fatal("AcceptInvitation accepted an ID for an unverified email")
	}
	if tx.calls != 0 {
		t.Fatalf("unverified ID acceptance ran %d transactions", tx.calls)
	}
}
