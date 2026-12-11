package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/google/uuid"

	orgDomain "github.com/dexotic/dexotic-lms/internal/organization/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
	tenancyDomain "github.com/dexotic/dexotic-lms/internal/tenancy/domain"
)

// InvitationTTL is the provisional invitation lifetime.
const InvitationTTL = 7 * 24 * time.Hour

// TenantService orchestrates provision, slug check, invite/accept and member
// and branch administration.
type TenantService struct {
	repos        RepoFactory
	tx           Transactor
	clock        Clock
	entitlements WorkspaceEntitlements
}

func NewTenantService(repos RepoFactory, tx Transactor, clock Clock, entitlements WorkspaceEntitlements) *TenantService {
	return &TenantService{repos: repos, tx: tx, clock: clock, entitlements: entitlements}
}

// CheckSlug checks availability without reservation. Repository failures other
// than not-found are propagated: a database outage must never look like an
// available slug.
func (s *TenantService) CheckSlug(ctx context.Context, raw string) (available bool, normalized string, err error) {
	normalized = tenancyDomain.NormalizeSlug(raw)
	if verr := tenancyDomain.ValidateSlug(normalized); verr != nil {
		return false, normalized, verr
	}
	available = true
	err = s.tx.Do(ctx, db.Scope{Platform: true}, func(exec db.Executor) error {
		_, ferr := s.repos.For(exec).Tenants().FindBySlug(ctx, normalized)
		if ferr == nil {
			available = false
			return nil
		}
		if ae, ok := apperror.As(ferr); ok && ae.Code == apperror.CodeNotFound {
			return nil
		}
		return ferr
	})
	return available, normalized, err
}

type ProvisionInput struct {
	Slug          string
	Name          string
	Preset        tenancyDomain.Preset
	BranchName    string
	OwnerEmail    string
	Actor         authn.Actor
	CorrelationID string
}

type ProvisionOutput struct {
	Tenant     *tenancyDomain.Tenant
	Branch     *orgDomain.Branch
	Membership *tenancyDomain.Membership
}

func CanProvision(actor authn.Actor) bool {
	return actor.UserID != uuid.Nil && actor.EmailVerified && strings.TrimSpace(actor.Email) != ""
}

// Provision creates a tenant, its owner membership and the first branch in a
// single transaction. The owner must be the authenticated, verified actor.
func (s *TenantService) Provision(ctx context.Context, in ProvisionInput) (*ProvisionOutput, error) {
	if !CanProvision(in.Actor) {
		return nil, apperror.New(apperror.CodeDenied, "verified email required to create a workspace")
	}
	if in.OwnerEmail != "" && !strings.EqualFold(strings.TrimSpace(in.OwnerEmail), in.Actor.Email) {
		return nil, apperror.New(apperror.CodeValidation, "owner email must match the signed-in account")
	}
	slug := tenancyDomain.NormalizeSlug(in.Slug)
	if err := tenancyDomain.ValidateSlug(slug); err != nil {
		return nil, err
	}
	if len(in.Name) < 2 || len(in.Name) > 200 {
		return nil, apperror.New(apperror.CodeValidation, "tenant name must be 2-200 chars")
	}

	now := s.clock.Now()
	tenant := &tenancyDomain.Tenant{
		ID:        uuid.New(),
		Slug:      slug,
		Name:      strings.TrimSpace(in.Name),
		Preset:    in.Preset,
		Lifecycle: tenancyDomain.LifecycleTrial,
		PlanName:  "starter",
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := tenancyDomain.ValidateTenant(tenant); err != nil {
		return nil, err
	}
	mem := &tenancyDomain.Membership{
		ID:        uuid.New(),
		TenantID:  tenant.ID,
		UserID:    in.Actor.UserID,
		Role:      tenancyDomain.RoleOwner,
		Status:    tenancyDomain.MembershipActive,
		CreatedAt: now,
	}
	if err := tenancyDomain.ValidateMembership(mem); err != nil {
		return nil, err
	}
	var branch *orgDomain.Branch
	if strings.TrimSpace(in.BranchName) != "" {
		branch = &orgDomain.Branch{
			ID:        uuid.New(),
			TenantID:  tenant.ID,
			Code:      "MAIN",
			Name:      strings.TrimSpace(in.BranchName),
			Status:    "active",
			Timezone:  "Asia/Jakarta",
			CreatedAt: now,
		}
		if err := orgDomain.ValidateBranch(branch); err != nil {
			return nil, err
		}
	}

	err := s.tx.Do(ctx, db.Scope{Platform: true, ActorID: in.Actor.UserID, ActorEmail: in.Actor.Email}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		if _, ferr := repos.Tenants().FindBySlug(ctx, slug); ferr == nil {
			return apperror.New(apperror.CodeConflict, "slug already taken")
		} else if ae, ok := apperror.As(ferr); !ok || ae.Code != apperror.CodeNotFound {
			return ferr
		}
		if cerr := repos.Tenants().Create(ctx, tenant); cerr != nil {
			return cerr
		}
		if cerr := repos.Memberships().Create(ctx, mem); cerr != nil {
			return cerr
		}
		if branch != nil {
			if cerr := repos.Branches().Create(ctx, branch); cerr != nil {
				return cerr
			}
		}
		return repos.Outbox().PublishTenantProvisioned(ctx, tenant.ID, tenant.Slug, in.Actor.UserID.String(), in.CorrelationID)
	})
	if err != nil {
		return nil, err
	}
	return &ProvisionOutput{Tenant: tenant, Branch: branch, Membership: mem}, nil
}

// Workspace is one tenant a user belongs to.
type Workspace struct {
	Tenant       *tenancyDomain.Tenant
	MembershipID uuid.UUID
	Role         string
	Modes        []string
	PlanName     string
	Modules      []string
	JoinedAt     time.Time
}

// ListWorkspaces returns every tenant the actor is an active member of.
func (s *TenantService) ListWorkspaces(ctx context.Context, actor authn.Actor) ([]Workspace, error) {
	var out []Workspace
	err := s.tx.Do(ctx, db.Scope{ActorID: actor.UserID, ActorEmail: actor.Email}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		mems, merr := repos.Memberships().ListByUser(ctx, actor.UserID)
		if merr != nil {
			return merr
		}
		for _, m := range mems {
			if m.Status != tenancyDomain.MembershipActive {
				continue
			}
			t, terr := repos.Tenants().FindByID(ctx, m.TenantID)
			if terr != nil {
				if ae, ok := apperror.As(terr); ok && ae.Code == apperror.CodeNotFound {
					continue
				}
				return terr
			}
			out = append(out, Workspace{Tenant: t, MembershipID: m.ID, Role: m.Role, Modes: tenancyDomain.ModesForRole(m.Role), JoinedAt: m.CreatedAt})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	// Entitlements are resolved after the membership transaction so a slow or
	// unavailable catalog cannot hold a database connection open. The resolver
	// is optional only for isolated unit tests; production wires it.
	if s.entitlements != nil {
		for i := range out {
			resolved, rerr := s.entitlements.ResolveWorkspace(ctx, actor.UserID, out[i].Tenant.ID)
			if rerr != nil {
				return nil, rerr
			}
			out[i].PlanName = resolved.PlanName
			out[i].Modules = resolved.Modules
			if out[i].Modules == nil {
				out[i].Modules = []string{}
			}
		}
	}
	return out, nil
}

// ActorCanAccessTenant verifies an active membership. It satisfies the
// identity module's TenantAccess port.
func (s *TenantService) ActorCanAccessTenant(ctx context.Context, actorID, tenantID uuid.UUID) error {
	if actorID == uuid.Nil || tenantID == uuid.Nil {
		return apperror.New(apperror.CodeDenied, "tenant access denied")
	}
	return s.tx.Do(ctx, db.Scope{ActorID: actorID, TenantID: tenantID}, func(exec db.Executor) error {
		m, err := s.repos.For(exec).Memberships().FindByTenantAndUser(ctx, tenantID, actorID)
		if err != nil || m.Status != tenancyDomain.MembershipActive {
			return apperror.New(apperror.CodeDenied, "tenant access denied")
		}
		return nil
	})
}

func (s *TenantService) requireManager(ctx context.Context, executor db.Executor, tenantID, actorID uuid.UUID) error {
	m, err := s.repos.For(executor).Memberships().FindByTenantAndUser(ctx, tenantID, actorID)
	if err != nil || !m.CanManage() {
		return apperror.New(apperror.CodeDenied, "tenant administrator role required")
	}
	return nil
}

type InviteInput struct {
	TenantID      uuid.UUID
	Email         string
	Role          string
	Actor         authn.Actor
	CorrelationID string
}

type InviteOutput struct {
	Invitation *tenancyDomain.Invitation
	RawToken   string
	ExpiresAt  time.Time
}

func generateInviteToken() (raw string, hash string, err error) {
	b := make([]byte, 24)
	if _, err = rand.Read(b); err != nil {
		return "", "", apperror.New(apperror.CodeInternal, "failed to generate token")
	}
	raw = hex.EncodeToString(b)
	return raw, hashToken(raw), nil
}

func hashToken(raw string) string {
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:])
}

// InviteMember creates a single-use invitation. The caller must hold owner or
// admin in the tenant, and only invitable tenant roles are accepted.
func (s *TenantService) InviteMember(ctx context.Context, in InviteInput) (*InviteOutput, error) {
	if in.Actor.UserID == uuid.Nil {
		return nil, apperror.New(apperror.CodeDenied, "authentication required")
	}
	if in.TenantID == uuid.Nil {
		return nil, apperror.New(apperror.CodeValidation, "tenant_id required")
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if err := validateInviteEmail(email); err != nil {
		return nil, err
	}
	role := strings.TrimSpace(in.Role)
	if err := tenancyDomain.ValidateInvitableRole(role); err != nil {
		return nil, err
	}
	raw, hash, err := generateInviteToken()
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	inv := &tenancyDomain.Invitation{
		ID:        uuid.New(),
		TenantID:  in.TenantID,
		Email:     email,
		Role:      role,
		TokenHash: hash,
		ExpiresAt: now.Add(InvitationTTL),
		CreatedBy: &in.Actor.UserID,
		CreatedAt: now,
	}
	if err := tenancyDomain.ValidateInvitation(inv); err != nil {
		return nil, err
	}
	err = s.tx.Do(ctx, db.Scope{TenantID: in.TenantID, ActorID: in.Actor.UserID, ActorEmail: in.Actor.Email}, func(exec db.Executor) error {
		if err := s.requireManager(ctx, exec, in.TenantID, in.Actor.UserID); err != nil {
			return err
		}
		repos := s.repos.For(exec)
		if cerr := repos.Invitations().Create(ctx, inv); cerr != nil {
			return cerr
		}
		return repos.Outbox().PublishMemberInvited(ctx, in.TenantID, inv.ID, email, in.Actor.UserID.String(), in.CorrelationID)
	})
	if err != nil {
		return nil, err
	}
	return &InviteOutput{Invitation: inv, RawToken: raw, ExpiresAt: inv.ExpiresAt}, nil
}

type AcceptInput struct {
	RawToken      string
	InvitationID  *uuid.UUID
	Actor         authn.Actor
	CorrelationID string
}

type AcceptOutput struct {
	Tenant     *tenancyDomain.Tenant
	Membership *tenancyDomain.Membership
}

// AcceptInvitation redeems a token bound to the actor's email and creates the
// membership. Both steps run in a tenant-scoped transaction; the conditional
// MarkAccepted makes double redemption fail safely.
func (s *TenantService) AcceptInvitation(ctx context.Context, in AcceptInput) (*AcceptOutput, error) {
	if in.Actor.UserID == uuid.Nil {
		return nil, apperror.New(apperror.CodeDenied, "authentication required")
	}
	raw := strings.TrimSpace(in.RawToken)
	byID := in.InvitationID != nil && *in.InvitationID != uuid.Nil
	if raw == "" && !byID {
		return nil, apperror.New(apperror.CodeValidation, "token or invitationId required")
	}
	if raw == "" && !in.Actor.EmailVerified {
		return nil, apperror.New(apperror.CodeDenied, "verified email required to accept an invitation by ID")
	}
	hash := ""
	if raw != "" {
		hash = hashToken(raw)
	}
	now := s.clock.Now()

	var tenantID uuid.UUID
	var role string
	var invitationID uuid.UUID
	err := s.tx.Do(ctx, db.Scope{ActorID: in.Actor.UserID, ActorEmail: in.Actor.Email}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		var inv *tenancyDomain.Invitation
		var ferr error
		if raw != "" {
			inv, ferr = repos.Invitations().FindByTokenHash(ctx, hash)
		} else {
			inv, ferr = repos.Invitations().FindByID(ctx, *in.InvitationID)
		}
		if ferr != nil || inv == nil {
			return apperror.New(apperror.CodeNotFound, "invitation not found")
		}
		if inv.IsAccepted() {
			return apperror.New(apperror.CodeConflict, "invitation already accepted")
		}
		if inv.IsDeclined() {
			return apperror.New(apperror.CodeConflict, "invitation was declined")
		}
		if inv.IsExpired(now) {
			return apperror.New(apperror.CodeValidation, "invitation expired")
		}
		if !strings.EqualFold(inv.Email, in.Actor.Email) {
			return apperror.New(apperror.CodeDenied, "invitation is bound to another email address")
		}
		tenantID, role, invitationID = inv.TenantID, inv.Role, inv.ID
		return nil
	})
	if err != nil {
		return nil, err
	}

	mem := &tenancyDomain.Membership{
		ID:        uuid.New(),
		TenantID:  tenantID,
		UserID:    in.Actor.UserID,
		Role:      role,
		Status:    tenancyDomain.MembershipActive,
		CreatedAt: now,
	}
	if err := tenancyDomain.ValidateMembership(mem); err != nil {
		return nil, err
	}
	var tenant *tenancyDomain.Tenant
	err = s.tx.Do(ctx, db.Scope{TenantID: tenantID, ActorID: in.Actor.UserID, ActorEmail: in.Actor.Email}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		if _, ferr := repos.Memberships().FindByTenantAndUser(ctx, tenantID, in.Actor.UserID); ferr == nil {
			return apperror.New(apperror.CodeConflict, "already a member")
		} else if ae, ok := apperror.As(ferr); !ok || ae.Code != apperror.CodeNotFound {
			return ferr
		}
		if cerr := repos.Memberships().Create(ctx, mem); cerr != nil {
			return cerr
		}
		if merr := repos.Invitations().MarkAccepted(ctx, invitationID, now); merr != nil {
			return merr
		}
		t, terr := repos.Tenants().FindByID(ctx, tenantID)
		if terr != nil {
			return terr
		}
		tenant = t
		return repos.Outbox().PublishMemberJoined(ctx, tenantID, in.Actor.UserID, in.Actor.UserID.String(), in.CorrelationID)
	})
	if err != nil {
		return nil, err
	}
	return &AcceptOutput{Tenant: tenant, Membership: mem}, nil
}

// ListMembers returns the tenant roster. Any active member may read it. Pending
// invitations are appended as `invited` rows for managers only: an invitee is
// not a member yet, and their address is not shown to every member.
func (s *TenantService) ListMembers(ctx context.Context, actor authn.Actor, tenantID uuid.UUID) ([]tenancyDomain.Member, error) {
	if err := s.ActorCanAccessTenant(ctx, actor.UserID, tenantID); err != nil {
		return nil, err
	}
	var out []tenancyDomain.Member
	err := s.tx.Do(ctx, db.Scope{TenantID: tenantID, ActorID: actor.UserID, ActorEmail: actor.Email}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		members, merr := repos.Memberships().ListByTenant(ctx, tenantID)
		if merr != nil {
			return merr
		}
		out = members
		reader, rerr := repos.Memberships().FindByTenantAndUser(ctx, tenantID, actor.UserID)
		if rerr != nil {
			return rerr
		}
		if !reader.CanManage() {
			return nil
		}
		invites, ierr := repos.Invitations().ListByTenant(ctx, tenantID)
		if ierr != nil {
			return ierr
		}
		memberEmails := make(map[string]bool, len(members))
		for _, member := range members {
			memberEmails[strings.ToLower(member.Email)] = true
		}
		now := s.clock.Now()
		for _, inv := range invites {
			if !inv.IsPending(now) || memberEmails[strings.ToLower(inv.Email)] {
				continue
			}
			out = append(out, tenancyDomain.Member{
				MembershipID: inv.ID,
				Email:        inv.Email,
				DisplayName:  inv.Email,
				Role:         inv.Role,
				Status:       tenancyDomain.MembershipInvited,
				CreatedAt:    inv.CreatedAt,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

type CreateBranchInput struct {
	TenantID uuid.UUID
	Code     string
	Name     string
	Timezone string
	Address  string
	Actor    authn.Actor
}

// CreateBranch adds a branch. Owner/admin role is required.
func (s *TenantService) CreateBranch(ctx context.Context, in CreateBranchInput) (*orgDomain.Branch, error) {
	if in.Actor.UserID == uuid.Nil {
		return nil, apperror.New(apperror.CodeDenied, "authentication required")
	}
	now := s.clock.Now()
	b := &orgDomain.Branch{
		ID:        uuid.New(),
		TenantID:  in.TenantID,
		Code:      strings.ToUpper(strings.TrimSpace(in.Code)),
		Name:      strings.TrimSpace(in.Name),
		Status:    "active",
		Timezone:  strings.TrimSpace(in.Timezone),
		Address:   strings.TrimSpace(in.Address),
		CreatedAt: now,
	}
	if b.Timezone == "" {
		b.Timezone = "Asia/Jakarta"
	}
	if err := orgDomain.ValidateBranch(b); err != nil {
		return nil, err
	}
	err := s.tx.Do(ctx, db.Scope{TenantID: in.TenantID, ActorID: in.Actor.UserID, ActorEmail: in.Actor.Email}, func(exec db.Executor) error {
		if err := s.requireManager(ctx, exec, in.TenantID, in.Actor.UserID); err != nil {
			return err
		}
		return s.repos.For(exec).Branches().Create(ctx, b)
	})
	if err != nil {
		return nil, err
	}
	return b, nil
}

// ListBranches returns the branches of a tenant the actor may access.
// Owners/admins see all tenant branches; other roles see only their explicit
// grants (L1), so branch existence is never disclosed beyond grant scope.
func (s *TenantService) ListBranches(ctx context.Context, actor authn.Actor, tenantID uuid.UUID) ([]orgDomain.Branch, error) {
	if err := s.ActorCanAccessTenant(ctx, actor.UserID, tenantID); err != nil {
		return nil, err
	}
	var out []orgDomain.Branch
	err := s.tx.Do(ctx, db.Scope{TenantID: tenantID, ActorID: actor.UserID, ActorEmail: actor.Email}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		branches, berr := repos.Branches().ListByTenant(ctx, tenantID)
		if berr != nil {
			return berr
		}
		m, merr := repos.Memberships().FindByTenantAndUser(ctx, tenantID, actor.UserID)
		if merr != nil {
			return merr
		}
		if m.Role == tenancyDomain.RoleOwner || m.Role == tenancyDomain.RoleAdmin {
			out = branches
			return nil
		}
		scopes, serr := repos.MembershipBranches().ListForMembership(ctx, tenantID, m.ID)
		if serr != nil {
			return serr
		}
		granted := make(map[uuid.UUID]bool, len(scopes))
		for _, sc := range scopes {
			granted[sc.BranchID] = true
		}
		out = []orgDomain.Branch{}
		for _, b := range branches {
			if granted[b.ID] {
				out = append(out, b)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// GetWorkspaceAccess resolves a tenant and the actor's active membership. It
// is the single authorization point for tenant-slug routes, so an entitlements
// handler can use the verified role without trusting a client claim.
func (s *TenantService) GetWorkspaceAccess(ctx context.Context, actor authn.Actor, slug string) (*tenancyDomain.Tenant, *tenancyDomain.Membership, error) {
	normalized := tenancyDomain.NormalizeSlug(slug)
	if err := tenancyDomain.ValidateSlug(normalized); err != nil {
		return nil, nil, err
	}
	var tenant *tenancyDomain.Tenant
	var membership *tenancyDomain.Membership
	err := s.tx.Do(ctx, db.Scope{ActorID: actor.UserID, ActorEmail: actor.Email}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		t, ferr := repos.Tenants().FindBySlug(ctx, normalized)
		if ferr != nil {
			return ferr
		}
		m, mErr := repos.Memberships().FindByTenantAndUser(ctx, t.ID, actor.UserID)
		if mErr != nil || m.Status != tenancyDomain.MembershipActive {
			return apperror.New(apperror.CodeDenied, "tenant access denied")
		}
		tenant, membership = t, m
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return tenant, membership, nil
}

// GetTenantBySlug resolves a tenant the actor belongs to (used for switch/read).
func (s *TenantService) GetTenantBySlug(ctx context.Context, actor authn.Actor, slug string) (*tenancyDomain.Tenant, error) {
	t, _, err := s.GetWorkspaceAccess(ctx, actor, slug)
	return t, err
}

func validateInviteEmail(email string) error {
	if email == "" {
		return apperror.New(apperror.CodeValidation, "email required")
	}
	at := strings.LastIndex(email, "@")
	if at <= 0 || at == len(email)-1 || !strings.Contains(email[at+1:], ".") {
		return apperror.New(apperror.CodeValidation, "email is invalid")
	}
	return nil
}
