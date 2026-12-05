package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/tenancy/domain"
)

type slugRepo struct {
	TenantRepo
	tenant *domain.Tenant
	err    error
}

func (r slugRepo) SlugExists(context.Context, string) (bool, error) {
	return r.tenant != nil, r.err
}

func TestCheckSlugDistinguishesMissingTenantFromDatabaseFailure(t *testing.T) {
	unavailable := errors.New("database unavailable")
	tests := []struct {
		name      string
		repo      slugRepo
		available bool
		wantErr   error
	}{
		{name: "available", repo: slugRepo{}, available: true},
		{name: "taken", repo: slugRepo{tenant: &domain.Tenant{}}},
		{name: "database error", repo: slugRepo{err: unavailable}, wantErr: unavailable},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			service := NewTenantService(tc.repo, nil, nil, nil, nil, nil, nil)
			available, normalized, err := service.CheckSlug(context.Background(), "Example")
			if available != tc.available || normalized != "example" || !errors.Is(err, tc.wantErr) {
				t.Fatalf("CheckSlug = %v, %q, %v", available, normalized, err)
			}
		})
	}
}

type invitationLookupStub struct {
	InvitationRepo
	invitation *domain.Invitation
	err        error
}

func (s invitationLookupStub) FindByTokenHash(context.Context, string) (*domain.Invitation, error) {
	return s.invitation, s.err
}

type membershipLookupStub struct {
	MembershipRepo
	err error
}

func (s membershipLookupStub) FindByTenantAndUser(context.Context, uuid.UUID, uuid.UUID) (*domain.Membership, error) {
	return nil, s.err
}

type fixedClock struct{}

func (fixedClock) Now() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }

type initialPlanStub struct {
	plan string
	err  error
}

func (s initialPlanStub) InitialPlan(_ context.Context, _ domain.Preset) (string, error) {
	return s.plan, s.err
}

type provisionerStub struct{ tenant *domain.Tenant }

func (s *provisionerStub) WithinTransaction(_ context.Context, fn func(ProvisioningTransaction) error) error {
	return fn(s)
}
func (s *provisionerStub) VerifyOwner(context.Context, uuid.UUID, string) error { return nil }
func (s *provisionerStub) ClaimRequest(context.Context, uuid.UUID, string, string) (*ProvisionReceipt, error) {
	return nil, nil
}
func (s *provisionerStub) CompleteRequest(context.Context, uuid.UUID, string, *domain.Tenant) error {
	return nil
}
func (s *provisionerStub) CreateTenant(_ context.Context, tenant *domain.Tenant, _ uuid.UUID, _, _ string) error {
	s.tenant = tenant
	return nil
}
func (s *provisionerStub) SetTenantScope(context.Context, uuid.UUID) error            { return nil }
func (s *provisionerStub) CreateMembership(context.Context, *domain.Membership) error { return nil }
func (s *provisionerStub) InitializeOrganization(context.Context, *domain.Tenant, *domain.Membership, string) error {
	return nil
}
func (s *provisionerStub) AppendProvisioned(context.Context, *domain.Tenant, string, string) error {
	return nil
}

func TestProvisionUsesAuthoritativeInitialPlan(t *testing.T) {
	failure := errors.New("plan policy unavailable")
	for _, tc := range []struct {
		name     string
		selector InitialPlanSelector
		wantPlan string
		wantErr  error
	}{
		{name: "selected plan", selector: initialPlanStub{plan: "configured-plan"}, wantPlan: "configured-plan"},
		{name: "missing policy"},
		{name: "empty selection", selector: initialPlanStub{plan: " "}},
		{name: "policy failure", selector: initialPlanStub{err: failure}, wantErr: failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writer := &provisionerStub{}
			service := NewTenantService(slugRepo{}, nil, nil, nil, fixedClock{}, writer, tc.selector)
			out, err := service.Provision(context.Background(), ProvisionInput{Slug: "example", Name: "Example", InitialBranchName: "Campus", OwnerEmail: "owner@example.org", IdempotencyKey: "test-key", Preset: domain.PresetSchool, ActorID: uuid.New()})
			if tc.wantPlan != "" {
				if err != nil || out == nil || writer.tenant == nil || writer.tenant.PlanName != tc.wantPlan {
					t.Fatalf("Provision = %#v, %v; saved = %#v", out, err, writer.tenant)
				}
				return
			}
			if err == nil || writer.tenant != nil || (tc.wantErr != nil && !errors.Is(err, tc.wantErr)) {
				t.Fatalf("Provision = %#v, %v; saved = %#v", out, err, writer.tenant)
			}
			if tc.wantErr == nil {
				var appErr *apperror.Error
				if !errors.As(err, &appErr) || appErr.Code != apperror.CodeUnavailable {
					t.Fatalf("expected unavailable, got %v", err)
				}
			}
		})
	}
}

func TestAcceptInvitationPropagatesLookupFailure(t *testing.T) {
	failure := errors.New("database unavailable")
	input := AcceptInput{RawToken: "token", UserID: uuid.New()}
	inv := &domain.Invitation{TenantID: uuid.New(), ExpiresAt: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)}
	for _, tc := range []struct {
		name        string
		invitations invitationLookupStub
		members     membershipLookupStub
	}{
		{name: "invitation lookup", invitations: invitationLookupStub{err: failure}},
		{name: "membership lookup", invitations: invitationLookupStub{invitation: inv}, members: membershipLookupStub{err: failure}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewTenantService(nil, tc.members, tc.invitations, nil, fixedClock{}, nil, nil)
			if _, err := s.AcceptInvitation(context.Background(), input); !errors.Is(err, failure) {
				t.Fatalf("error = %v, want database error", err)
			}
		})
	}
}
