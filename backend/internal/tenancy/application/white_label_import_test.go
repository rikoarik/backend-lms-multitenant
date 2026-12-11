package application

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	tenancyDomain "github.com/dexotic/dexotic-lms/backend/internal/tenancy/domain"
)

// membershipIn returns a fake repository holding exactly one active membership
// for tenantID. A lookup for any other tenant fails, which is the cross-tenant
// negative case every use case must reject.
func membershipIn(tenantID uuid.UUID, role string) *fakeMembershipRepo {
	return &fakeMembershipRepo{find: func(_ context.Context, tid, uid uuid.UUID) (*tenancyDomain.Membership, error) {
		if tid != tenantID {
			return nil, apperror.New(apperror.CodeNotFound, "membership not found")
		}
		return &tenancyDomain.Membership{
			ID: uuid.New(), TenantID: tenantID, UserID: uid, Role: role, Status: tenancyDomain.MembershipActive,
		}, nil
	}}
}

func validWhiteLabelInput(tenantID uuid.UUID, who authn.Actor) SubmitWhiteLabelInput {
	return SubmitWhiteLabelInput{
		TenantID: tenantID, PackageName: "  Nusantara Learning ", AppName: "Nusantara",
		BundleID: "id.example.nusantara", Domain: " App.Nusantara.Example ",
		ThemeAccent: "#1767c5", IconRef: "nusantara-icon-1024.png", Note: "Pilot request",
		Actor: who,
	}
}

// --- white-label -------------------------------------------------------------

func TestWhiteLabelGetDeniesNonManager(t *testing.T) {
	tenantID := uuid.New()
	svc, _ := newServiceWithWhiteLabel(
		&fakeTenantRepo{}, membershipIn(tenantID, tenancyDomain.RoleInstructor),
		&fakeInvitationRepo{}, &fakeWhiteLabelRepo{},
	)
	_, err := svc.GetWhiteLabel(context.Background(), actor(), tenantID)
	if err == nil {
		t.Fatal("GetWhiteLabel allowed an instructor")
	}
	if ae, ok := apperror.As(err); !ok || ae.Code != apperror.CodeDenied {
		t.Fatalf("error = %v, want denied", err)
	}
}

// A user who is a member of tenant A must not read tenant B's request even when
// they hold the owner role in A.
func TestWhiteLabelGetRejectsCrossTenantMembership(t *testing.T) {
	tenantA, tenantB := uuid.New(), uuid.New()
	repo := &fakeWhiteLabelRepo{latest: &tenancyDomain.WhiteLabelRequest{
		ID: uuid.New(), TenantID: tenantB, Status: tenancyDomain.WhiteLabelRequested,
		PackageName: "B", AppName: "B", BundleID: "id.example.b",
	}}
	svc, _ := newServiceWithWhiteLabel(
		&fakeTenantRepo{}, membershipIn(tenantA, tenancyDomain.RoleOwner),
		&fakeInvitationRepo{}, repo,
	)
	_, err := svc.GetWhiteLabel(context.Background(), actor(), tenantB)
	if err == nil {
		t.Fatal("GetWhiteLabel returned another tenant's request")
	}
	if ae, ok := apperror.As(err); !ok || ae.Code != apperror.CodeDenied {
		t.Fatalf("error = %v, want denied", err)
	}
}

func TestWhiteLabelGetReportsNoRequest(t *testing.T) {
	tenantID := uuid.New()
	svc, _ := newServiceWithWhiteLabel(
		&fakeTenantRepo{}, membershipIn(tenantID, tenancyDomain.RoleOwner),
		&fakeInvitationRepo{}, &fakeWhiteLabelRepo{},
	)
	view, err := svc.GetWhiteLabel(context.Background(), actor(), tenantID)
	if err != nil {
		t.Fatalf("GetWhiteLabel returned error: %v", err)
	}
	if view.Request != nil {
		t.Fatal("GetWhiteLabel invented a request")
	}
	if !view.SubmitAllowed {
		t.Fatalf("submit should be allowed when nothing was requested, reason=%q", view.SubmitReason)
	}
}

func TestSubmitWhiteLabelRecordsNormalizedRequest(t *testing.T) {
	tenantID := uuid.New()
	repo := &fakeWhiteLabelRepo{}
	svc, _ := newServiceWithWhiteLabel(
		&fakeTenantRepo{}, membershipIn(tenantID, tenancyDomain.RoleOwner),
		&fakeInvitationRepo{}, repo,
	)
	who := actor()
	req, err := svc.SubmitWhiteLabel(context.Background(), validWhiteLabelInput(tenantID, who))
	if err != nil {
		t.Fatalf("SubmitWhiteLabel returned error: %v", err)
	}
	if req.Status != tenancyDomain.WhiteLabelRequested || req.SubmittedAt == nil {
		t.Fatalf("status=%q submittedAt=%v, want requested with a timestamp", req.Status, req.SubmittedAt)
	}
	if req.PackageName != "Nusantara Learning" || req.Domain != "app.nusantara.example" {
		t.Fatalf("normalization failed: package=%q domain=%q", req.PackageName, req.Domain)
	}
	if req.ThemeAccent == nil || *req.ThemeAccent != "#1767C5" {
		t.Fatalf("theme accent = %v, want upper-cased hex", req.ThemeAccent)
	}
	if req.SubmittedBy == nil || *req.SubmittedBy != who.UserID {
		t.Fatal("submission was not attributed to the actor")
	}
	if len(repo.created) != 1 {
		t.Fatalf("created %d rows, want 1", len(repo.created))
	}
}

func TestSubmitWhiteLabelRejectsInvalidBeforeTransaction(t *testing.T) {
	tenantID := uuid.New()
	svc, tx := newServiceWithWhiteLabel(
		&fakeTenantRepo{}, membershipIn(tenantID, tenancyDomain.RoleOwner),
		&fakeInvitationRepo{}, &fakeWhiteLabelRepo{},
	)
	in := validWhiteLabelInput(tenantID, actor())
	in.BundleID = "not a bundle id"
	if _, err := svc.SubmitWhiteLabel(context.Background(), in); err == nil {
		t.Fatal("SubmitWhiteLabel accepted an invalid bundle id")
	}
	if tx.calls != 0 {
		t.Fatalf("ran %d transactions for invalid input, want 0", tx.calls)
	}
}

func TestSubmitWhiteLabelBlocksOpenRequest(t *testing.T) {
	tenantID := uuid.New()
	repo := &fakeWhiteLabelRepo{latest: &tenancyDomain.WhiteLabelRequest{
		ID: uuid.New(), TenantID: tenantID, Status: tenancyDomain.WhiteLabelInReview,
	}}
	svc, _ := newServiceWithWhiteLabel(
		&fakeTenantRepo{}, membershipIn(tenantID, tenancyDomain.RoleOwner),
		&fakeInvitationRepo{}, repo,
	)
	_, err := svc.SubmitWhiteLabel(context.Background(), validWhiteLabelInput(tenantID, actor()))
	if err == nil {
		t.Fatal("SubmitWhiteLabel allowed a second open request")
	}
	if ae, ok := apperror.As(err); !ok || ae.Code != apperror.CodeConflict {
		t.Fatalf("error = %v, want conflict", err)
	}
	if len(repo.created) != 0 {
		t.Fatal("SubmitWhiteLabel wrote a row while another request was open")
	}
}

func TestSubmitWhiteLabelAllowsResubmissionAfterRejection(t *testing.T) {
	tenantID := uuid.New()
	repo := &fakeWhiteLabelRepo{latest: &tenancyDomain.WhiteLabelRequest{
		ID: uuid.New(), TenantID: tenantID, Status: tenancyDomain.WhiteLabelRejected,
	}}
	svc, _ := newServiceWithWhiteLabel(
		&fakeTenantRepo{}, membershipIn(tenantID, tenancyDomain.RoleOwner),
		&fakeInvitationRepo{}, repo,
	)
	req, err := svc.SubmitWhiteLabel(context.Background(), validWhiteLabelInput(tenantID, actor()))
	if err != nil {
		t.Fatalf("SubmitWhiteLabel returned error: %v", err)
	}
	if req.Status != tenancyDomain.WhiteLabelRequested {
		t.Fatalf("status = %q, want requested", req.Status)
	}
}

func TestSubmitWhiteLabelDeniesNonManager(t *testing.T) {
	tenantID := uuid.New()
	repo := &fakeWhiteLabelRepo{}
	svc, _ := newServiceWithWhiteLabel(
		&fakeTenantRepo{}, membershipIn(tenantID, tenancyDomain.RoleLearner),
		&fakeInvitationRepo{}, repo,
	)
	_, err := svc.SubmitWhiteLabel(context.Background(), validWhiteLabelInput(tenantID, actor()))
	if err == nil {
		t.Fatal("SubmitWhiteLabel allowed a learner")
	}
	if len(repo.created) != 0 {
		t.Fatal("SubmitWhiteLabel wrote a request for a denied caller")
	}
}

// --- bulk import -------------------------------------------------------------

func importInput(tenantID uuid.UUID, rows ...ImportMemberRow) ImportMembersInput {
	return ImportMembersInput{TenantID: tenantID, FileName: "members.csv", Rows: rows, Actor: actor()}
}

func TestImportMembersDeniesRolesOutsidePolicy(t *testing.T) {
	tenantID := uuid.New()
	invites := &fakeInvitationRepo{}
	svc, _ := newServiceWithWhiteLabel(
		&fakeTenantRepo{}, membershipIn(tenantID, tenancyDomain.RoleInstructor),
		invites, &fakeWhiteLabelRepo{},
	)
	_, err := svc.ImportMembers(context.Background(), importInput(tenantID, ImportMemberRow{Email: "a@example.com", Role: "learner"}))
	if err == nil {
		t.Fatal("import allowed an instructor")
	}
	if len(invites.created) != 0 {
		t.Fatal("import wrote invitations for a denied caller")
	}
}

func TestImportMembersDeniesBranchAdminBeforeTenantWideReadsOrWrites(t *testing.T) {
	tenantID := uuid.New()
	members := membershipIn(tenantID, tenancyDomain.RoleBranchAdmin)
	invites := &fakeInvitationRepo{}
	invited := 0
	repos := fakeRepos{tenants: &fakeTenantRepo{}, memberships: members, invitations: invites, invited: &invited}
	svc := NewTenantService(fakeFactory{repos: repos}, &fakeTransactor{}, fixedClock{at: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}, nil)
	out, err := svc.ImportMembers(context.Background(), importInput(tenantID, ImportMemberRow{Email: "a@example.com", Role: "learner"}))
	if ae, ok := apperror.As(err); !ok || ae.Code != apperror.CodeDenied || out != nil {
		t.Fatalf("import = %v, %v; want denied and no report", out, err)
	}
	if members.listCalls != 0 || invites.listCalls != 0 || len(invites.created) != 0 || invited != 0 {
		t.Fatalf("denied import accessed tenant-wide data or wrote invitations/events: members=%d invites=%d created=%d events=%d", members.listCalls, invites.listCalls, len(invites.created), invited)
	}
}

func TestImportMembersDeniesNilMembershipWithoutSideEffects(t *testing.T) {
	tenantID := uuid.New()
	members := &fakeMembershipRepo{find: func(context.Context, uuid.UUID, uuid.UUID) (*tenancyDomain.Membership, error) {
		return nil, nil
	}}
	invites := &fakeInvitationRepo{}
	invited := 0
	repos := fakeRepos{tenants: &fakeTenantRepo{}, memberships: members, invitations: invites, invited: &invited}
	svc := NewTenantService(fakeFactory{repos: repos}, &fakeTransactor{}, fixedClock{at: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}, nil)
	out, err := svc.ImportMembers(context.Background(), importInput(tenantID, ImportMemberRow{Email: "a@example.com", Role: "learner"}))
	if ae, ok := apperror.As(err); !ok || ae.Code != apperror.CodeDenied || out != nil {
		t.Fatalf("import = %v, %v; want denied and no report", out, err)
	}
	if members.listCalls != 0 || invites.listCalls != 0 || len(invites.created) != 0 || invited != 0 {
		t.Fatalf("denied import accessed tenant-wide data or wrote invitations/events: members=%d invites=%d created=%d events=%d", members.listCalls, invites.listCalls, len(invites.created), invited)
	}
}

func TestImportMembersRejectsCrossTenantMembership(t *testing.T) {
	tenantA, tenantB := uuid.New(), uuid.New()
	invites := &fakeInvitationRepo{}
	svc, _ := newServiceWithWhiteLabel(
		&fakeTenantRepo{}, membershipIn(tenantA, tenancyDomain.RoleOwner),
		invites, &fakeWhiteLabelRepo{},
	)
	_, err := svc.ImportMembers(context.Background(), importInput(tenantB, ImportMemberRow{Email: "a@example.com", Role: "learner"}))
	if err == nil {
		t.Fatal("import into another tenant succeeded")
	}
	if len(invites.created) != 0 {
		t.Fatal("import wrote into a tenant the caller does not belong to")
	}
}

func TestImportMembersRequiresRows(t *testing.T) {
	tenantID := uuid.New()
	svc, tx := newServiceWithWhiteLabel(
		&fakeTenantRepo{}, membershipIn(tenantID, tenancyDomain.RoleOwner),
		&fakeInvitationRepo{}, &fakeWhiteLabelRepo{},
	)
	_, err := svc.ImportMembers(context.Background(), importInput(tenantID))
	if err == nil {
		t.Fatal("import accepted an empty batch")
	}
	if tx.calls != 0 {
		t.Fatalf("ran %d transactions for an empty batch, want 0", tx.calls)
	}
}

func TestImportMembersReportsEveryRow(t *testing.T) {
	tenantID := uuid.New()
	existing := uuid.New()
	members := membershipIn(tenantID, tenancyDomain.RoleAdmin)
	members.list = []tenancyDomain.Member{{
		MembershipID: existing, UserID: uuid.New(), Email: "member@example.com",
		Role: "learner", Status: tenancyDomain.MembershipActive,
	}}
	invites := &fakeInvitationRepo{list: []tenancyDomain.Invitation{{
		ID: uuid.New(), TenantID: tenantID, Email: "pending@example.com", Role: "learner",
		TokenHash: "hash", ExpiresAt: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
	}}}
	svc, _ := newServiceWithWhiteLabel(&fakeTenantRepo{}, members, invites, &fakeWhiteLabelRepo{})

	rows := []ImportMemberRow{
		{Name: "Indra", Email: " Indra@Example.com ", Role: "learner"},
		{Name: "Broken", Email: "kartika.student.example", Role: "learner"},
		{Name: "Indra again", Email: "indra@example.com", Role: "learner"},
		{Name: "Existing", Email: "member@example.com", Role: "learner"},
		{Name: "Pending", Email: "pending@example.com", Role: "learner"},
		{Name: "Branch", Email: "branch@example.com", Role: "learner", Branch: "Main Campus"},
		{Name: "Escalation", Email: "escalate@example.com", Role: "owner"},
		{Name: "Owner attempt", Email: "owner2@example.com", Role: "owner"},
	}
	out, err := svc.ImportMembers(context.Background(), importInput(tenantID, rows...))
	if err != nil {
		t.Fatalf("ImportMembers returned error: %v", err)
	}
	if out.Created != 1 || out.Skipped != 3 || out.Failed != 4 {
		t.Fatalf("summary = created %d skipped %d failed %d, want 1/3/4", out.Created, out.Skipped, out.Failed)
	}
	if len(out.Rows) != len(rows) {
		t.Fatalf("report has %d rows, want %d", len(out.Rows), len(rows))
	}
	wantCodes := []string{"", codeInvalidEmail, codeDuplicateInFile, codeAlreadyMember, codeInvitationPending, codeBranchNotSupported, codeInvalidRole, codeInvalidRole}
	for i, want := range wantCodes {
		if out.Rows[i].Row != i+1 {
			t.Fatalf("row %d reports row number %d", i, out.Rows[i].Row)
		}
		if out.Rows[i].Code != want {
			t.Fatalf("row %d code = %q, want %q (message %q)", i+1, out.Rows[i].Code, want, out.Rows[i].Message)
		}
	}
	if out.Rows[0].Status != ImportCreated {
		t.Fatalf("valid row status = %q, want created", out.Rows[0].Status)
	}
	if out.Rows[0].Email != "indra@example.com" {
		t.Fatalf("created email = %q, want lower-cased", out.Rows[0].Email)
	}
	if len(invites.created) != 1 {
		t.Fatalf("wrote %d invitations, want 1", len(invites.created))
	}
	if invites.created[0].Role != "learner" {
		t.Fatalf("invitation role = %q", invites.created[0].Role)
	}
	if out.Rows[0].InvitationID == nil {
		t.Fatal("created row is missing its invitation id")
	}
	if len(out.Notes) == 0 || !strings.Contains(out.Notes[0], "No email was sent") {
		t.Fatalf("notes do not disclose that no email was sent: %v", out.Notes)
	}
}
