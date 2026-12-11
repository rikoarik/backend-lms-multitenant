package application

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	tenancyDomain "github.com/dexotic/dexotic-lms/backend/internal/tenancy/domain"
)

func verifiedInvitationActor() authn.Actor {
	who := actor()
	who.EmailVerified = true
	return who
}

func TestAccountInvitationsRequireVerifiedNonEmptyEmail(t *testing.T) {
	for _, tc := range []struct {
		name  string
		actor authn.Actor
	}{
		{"unverified", actor()},
		{"verified blank", authn.Actor{UserID: uuid.New(), Email: "  ", EmailVerified: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			invites := &fakeInvitationRepo{}
			svc, tx := newService(&fakeTenantRepo{}, &fakeMembershipRepo{}, invites)
			items, err := svc.ListInvitations(context.Background(), tc.actor)
			if ae, ok := apperror.As(err); !ok || ae.Code != apperror.CodeDenied || items != nil {
				t.Fatalf("list = %v, %v; want denied and no data", items, err)
			}
			inv, err := svc.DeclineInvitation(context.Background(), tc.actor, uuid.New())
			if ae, ok := apperror.As(err); !ok || ae.Code != apperror.CodeDenied || inv != nil {
				t.Fatalf("decline = %v, %v; want denied and no data", inv, err)
			}
			if tx.calls != 0 || len(invites.declined) != 0 {
				t.Fatalf("denied operations had side effects: transactions=%d declines=%v", tx.calls, invites.declined)
			}
		})
	}
}

// --- DeclineInvitation ------------------------------------------------------

func TestDeclineInvitationRecordsOwnInvitation(t *testing.T) {
	invitationID := uuid.New()
	invites := &fakeInvitationRepo{findByID: func(context.Context, uuid.UUID) (*tenancyDomain.Invitation, error) {
		return &tenancyDomain.Invitation{
			ID: invitationID, TenantID: uuid.New(), Email: "owner@example.com",
			Role: tenancyDomain.RoleLearner, ExpiresAt: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
		}, nil
	}}
	svc, _ := newService(&fakeTenantRepo{}, &fakeMembershipRepo{}, invites)
	out, err := svc.DeclineInvitation(context.Background(), verifiedInvitationActor(), invitationID)
	if err != nil {
		t.Fatalf("DeclineInvitation: %v", err)
	}
	if out.DeclinedAt == nil {
		t.Fatal("DeclinedAt was not set on the returned invitation")
	}
	if len(invites.declined) != 1 || invites.declined[0] != invitationID {
		t.Fatalf("declined = %v, want [%s]", invites.declined, invitationID)
	}
}

func TestDeclineInvitationRejectsAnotherRecipient(t *testing.T) {
	invite := &tenancyDomain.Invitation{
		ID: uuid.New(), TenantID: uuid.New(), Email: "other@example.com",
		Role: tenancyDomain.RoleLearner, ExpiresAt: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
	}
	invites := &fakeInvitationRepo{findByID: func(context.Context, uuid.UUID) (*tenancyDomain.Invitation, error) {
		return invite, nil
	}}
	svc, _ := newService(&fakeTenantRepo{}, &fakeMembershipRepo{}, invites)
	_, err := svc.DeclineInvitation(context.Background(), verifiedInvitationActor(), invite.ID)
	if err == nil {
		t.Fatal("DeclineInvitation accepted a stranger's invitation")
	}
	if ae, ok := apperror.As(err); !ok || ae.Code != apperror.CodeDenied {
		t.Fatalf("error = %v, want denied", err)
	}
	if len(invites.declined) != 0 {
		t.Fatal("a stranger's invitation was written")
	}
}

func TestDeclineInvitationRejectsAcceptedDeclinedAndExpired(t *testing.T) {
	acceptedAt := time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC)
	declinedAt := time.Date(2025, 12, 2, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		inv  *tenancyDomain.Invitation
	}{
		{"accepted", &tenancyDomain.Invitation{ID: uuid.New(), TenantID: uuid.New(), Email: "owner@example.com", Role: "learner", ExpiresAt: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), AcceptedAt: &acceptedAt}},
		{"declined", &tenancyDomain.Invitation{ID: uuid.New(), TenantID: uuid.New(), Email: "owner@example.com", Role: "learner", ExpiresAt: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), DeclinedAt: &declinedAt}},
		{"expired", &tenancyDomain.Invitation{ID: uuid.New(), TenantID: uuid.New(), Email: "owner@example.com", Role: "learner", ExpiresAt: time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC)}},
	}
	for _, tc := range cases {
		inv := tc.inv
		invites := &fakeInvitationRepo{findByID: func(context.Context, uuid.UUID) (*tenancyDomain.Invitation, error) {
			return inv, nil
		}}
		svc, _ := newService(&fakeTenantRepo{}, &fakeMembershipRepo{}, invites)
		if _, err := svc.DeclineInvitation(context.Background(), verifiedInvitationActor(), inv.ID); err == nil {
			t.Fatalf("%s: DeclineInvitation succeeded when it must not", tc.name)
		}
		if len(invites.declined) != 0 {
			t.Fatalf("%s: invitation was written", tc.name)
		}
	}
}

func TestDeclineInvitationRequiresID(t *testing.T) {
	svc, tx := newService(&fakeTenantRepo{}, &fakeMembershipRepo{}, &fakeInvitationRepo{})
	if _, err := svc.DeclineInvitation(context.Background(), verifiedInvitationActor(), uuid.Nil); err == nil {
		t.Fatal("DeclineInvitation accepted an empty invitation id")
	}
	if tx.calls != 0 {
		t.Fatalf("DeclineInvitation opened %d transactions for an empty id, want 0", tx.calls)
	}
}

// --- ListInvitations --------------------------------------------------------

func TestListInvitationsMapsTenantAndExpiry(t *testing.T) {
	liveTenantID := uuid.New()
	expiredTenantID := uuid.New()
	missingTenantID := uuid.New()
	invites := &fakeInvitationRepo{listByEmail: func(context.Context, string) ([]tenancyDomain.Invitation, error) {
		return []tenancyDomain.Invitation{
			{ID: uuid.New(), TenantID: liveTenantID, Email: "owner@example.com", Role: "instructor", ExpiresAt: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)},
			{ID: uuid.New(), TenantID: expiredTenantID, Email: "owner@example.com", Role: "learner", ExpiresAt: time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC)},
			{ID: uuid.New(), TenantID: missingTenantID, Email: "owner@example.com", Role: "learner", ExpiresAt: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)},
		}, nil
	}}
	tenants := &fakeTenantRepo{findByID: func(_ context.Context, id uuid.UUID) (*tenancyDomain.Tenant, error) {
		switch id {
		case liveTenantID:
			return &tenancyDomain.Tenant{ID: id, Slug: "akademi", Name: "Akademi", Preset: tenancyDomain.PresetSchool}, nil
		case expiredTenantID:
			return &tenancyDomain.Tenant{ID: id, Slug: "lama", Name: "Lama", Preset: tenancyDomain.PresetSchool}, nil
		default:
			return nil, apperror.New(apperror.CodeNotFound, "tenant not found")
		}
	}}
	svc, _ := newService(tenants, &fakeMembershipRepo{}, invites)
	items, err := svc.ListInvitations(context.Background(), verifiedInvitationActor())
	if err != nil {
		t.Fatalf("ListInvitations: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("ListInvitations returned %d items, want 2 (dangling invite skipped)", len(items))
	}
	if items[0].Tenant == nil || items[0].Tenant.Slug != "akademi" || items[0].Expired {
		t.Fatalf("first item = %+v, want akademia and not expired", items[0])
	}
	if !items[1].Expired {
		t.Fatal("expired invitation was not marked expired")
	}
}
