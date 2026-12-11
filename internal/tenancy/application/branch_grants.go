package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
	tenancyDomain "github.com/dexotic/dexotic-lms/internal/tenancy/domain"
)

// ResolvedWorkspaceAccess is the verified tenant access used by adapters.
type ResolvedWorkspaceAccess struct {
	Tenant     *tenancyDomain.Tenant
	Membership *tenancyDomain.Membership
	Branches   []tenancyDomain.BranchScope
}

func (a ResolvedWorkspaceAccess) HasTenantWideBranchAccess() bool {
	return a.Membership != nil &&
		(a.Membership.Role == tenancyDomain.RoleOwner || a.Membership.Role == tenancyDomain.RoleAdmin)
}

// BranchGrantInput assigns or removes membership branch access.
type BranchGrantInput struct {
	TenantID     uuid.UUID
	MembershipID uuid.UUID
	BranchID     uuid.UUID
	Granted      bool
}

// ListBranchGrants is owner/admin only. Branch administrators and supervisors
// never enumerate grants for other members through this endpoint.
func (s *TenantService) ListBranchGrants(
	ctx context.Context, actor authn.Actor, tenantID uuid.UUID,
) ([]tenancyDomain.BranchGrant, error) {
	out := []tenancyDomain.BranchGrant{}
	scope := db.Scope{TenantID: tenantID, ActorID: actor.UserID, ActorEmail: actor.Email}
	err := s.tx.Do(ctx, scope, func(exec db.Executor) error {
		if err := s.requireManager(ctx, exec, tenantID, actor.UserID); err != nil {
			return err
		}
		grants, err := s.repos.For(exec).MembershipBranches().GrantsForTenant(ctx, tenantID)
		out = grants
		return err
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []tenancyDomain.BranchGrant{}
	}
	return out, nil
}

// SetBranchGrant assigns or revokes one branch for one membership. Delegation
// is limited to owner/admin; a caller can never grant beyond that authority.
func (s *TenantService) SetBranchGrant(ctx context.Context, actor authn.Actor, in BranchGrantInput) error {
	if in.TenantID == uuid.Nil || in.MembershipID == uuid.Nil || in.BranchID == uuid.Nil {
		return apperror.New(apperror.CodeValidation, "tenant, membership and branch are required")
	}
	scope := db.Scope{TenantID: in.TenantID, ActorID: actor.UserID, ActorEmail: actor.Email}
	return s.tx.Do(ctx, scope, func(exec db.Executor) error {
		if err := s.requireManager(ctx, exec, in.TenantID, actor.UserID); err != nil {
			return err
		}
		repos := s.repos.For(exec)
		target, err := repos.Memberships().FindByID(ctx, in.MembershipID)
		if err != nil {
			return err
		}
		if target.TenantID != in.TenantID {
			return apperror.New(apperror.CodeNotFound, "membership not found in this tenant")
		}
		branches, err := repos.Branches().ListByTenant(ctx, in.TenantID)
		if err != nil {
			return err
		}
		found := false
		for _, branch := range branches {
			if branch.ID == in.BranchID && branch.TenantID == in.TenantID {
				found = true
				break
			}
		}
		if !found {
			return apperror.New(apperror.CodeNotFound, "branch not found in this tenant")
		}
		now := s.clock.Now()
		grants := repos.MembershipBranches()
		if in.Granted {
			return grants.Grant(ctx, in.TenantID, in.MembershipID, in.BranchID, actor.UserID, now)
		}
		return grants.Revoke(ctx, in.TenantID, in.MembershipID, in.BranchID, actor.UserID, now)
	})
}

// GetResolvedWorkspaceAccess supplements GetWorkspaceAccess with branch grants.
// Owners/admins remain tenant-wide; branch administrators and supervisors are
// constrained to explicit grants, including an empty result when none exist.
func (s *TenantService) GetResolvedWorkspaceAccess(
	ctx context.Context, actor authn.Actor, slug string,
) (ResolvedWorkspaceAccess, error) {
	tenant, membership, err := s.GetWorkspaceAccess(ctx, actor, slug)
	if err != nil {
		return ResolvedWorkspaceAccess{}, err
	}
	out := ResolvedWorkspaceAccess{Tenant: tenant, Membership: membership}
	if membership.Role == tenancyDomain.RoleOwner || membership.Role == tenancyDomain.RoleAdmin {
		return out, nil
	}
	scope := db.Scope{TenantID: tenant.ID, ActorID: actor.UserID, ActorEmail: actor.Email}
	err = s.tx.Do(ctx, scope, func(exec db.Executor) error {
		grants, err := s.repos.For(exec).MembershipBranches().ListForMembership(ctx, tenant.ID, membership.ID)
		out.Branches = grants
		return err
	})
	if err != nil {
		return ResolvedWorkspaceAccess{}, err
	}
	if out.Branches == nil {
		out.Branches = []tenancyDomain.BranchScope{}
	}
	return out, nil
}

// ActorCanAccessBranch verifies branch access for identity workspace switching.
func (s *TenantService) ActorCanAccessBranch(ctx context.Context, actorID, tenantID uuid.UUID, branchID string) error {
	if branchID == "" || branchID == "all" {
		return nil
	}
	parsed, err := uuid.Parse(branchID)
	if err != nil {
		return apperror.New(apperror.CodeValidation, "invalid branchId")
	}
	return s.tx.Do(ctx, db.Scope{TenantID: tenantID, ActorID: actorID}, func(exec db.Executor) error {
		repos := s.repos.For(exec)
		if _, ferr := repos.Tenants().FindByID(ctx, tenantID); ferr != nil {
			return ferr
		}
		m, merr := repos.Memberships().FindByTenantAndUser(ctx, tenantID, actorID)
		if merr != nil || m.Status != tenancyDomain.MembershipActive {
			return apperror.New(apperror.CodeDenied, "tenant access denied")
		}
		if m.Role == tenancyDomain.RoleOwner || m.Role == tenancyDomain.RoleAdmin {
			branches, berr := repos.Branches().ListByTenant(ctx, tenantID)
			if berr != nil {
				return berr
			}
			for _, b := range branches {
				if b.ID == parsed {
					return nil
				}
			}
			return apperror.New(apperror.CodeNotFound, "branch not found")
		}
		scopes, serr := repos.MembershipBranches().ListForMembership(ctx, tenantID, m.ID)
		if serr != nil {
			return serr
		}
		for _, sc := range scopes {
			if sc.BranchID == parsed {
				return nil
			}
		}
		return apperror.New(apperror.CodeDenied, "branch access denied")
	})
}
