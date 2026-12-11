package application

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/corporate/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
)

// CanAccessBranch reports whether the verified workspace grants cover a
// branch. A nil branch is tenant-scoped; only tenant-wide roles see it.
func (a WorkspaceAccess) CanAccessBranch(branchID *uuid.UUID) bool {
	if branchID == nil || *branchID == uuid.Nil {
		return a.TenantWideBranchAccess
	}
	if a.TenantWideBranchAccess {
		return true
	}
	for _, id := range a.BranchIDs {
		if id == *branchID {
			return true
		}
	}
	return false
}

func (a WorkspaceAccess) canViewGroup(group *domain.Group, supervises bool) bool {
	switch a.Role {
	case domain.RoleOwner, domain.RoleAdmin:
		return true
	case domain.RoleSupervisor:
		return supervises
	case domain.RoleBranchAdmin:
		return a.CanAccessBranch(group.BranchID)
	default:
		return false
	}
}

func (a WorkspaceAccess) canManageGroup(group *domain.Group, supervises bool) bool {
	if !domain.CanManageGroups(a.Role) {
		return false
	}
	return a.canViewGroup(group, supervises)
}

// groupViewGranted reports whether the actor may see this group: owners and
// admins tenant-wide, branch admins only inside a granted branch, and a
// supervisor only for a group where they are the supervisor member.
func (a WorkspaceAccess) groupViewGranted(
	ctx context.Context, repos Repos, group *domain.Group, actorID uuid.UUID,
) (bool, error) {
	switch a.Role {
	case domain.RoleOwner, domain.RoleAdmin:
		return true, nil
	case domain.RoleSupervisor:
		return repos.Groups().Supervises(ctx, a.TenantID, group.ID, actorID)
	case domain.RoleBranchAdmin:
		return a.CanAccessBranch(group.BranchID), nil
	default:
		return false, nil
	}
}

func deniedBranch() error {
	return apperror.New(apperror.CodeDenied, "branch access denied for this group")
}

// CreateGroup creates an active employee group. A branched group requires a
// current branch grant; owners/admins remain tenant-wide. The insert validates
// any submitted branch belongs to the tenant.
func (s *Service) CreateGroup(
	ctx context.Context, actor authn.Actor, access WorkspaceAccess, in GroupInput,
) (*domain.Group, error) {
	if !domain.CanManageGroups(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "employee groups require an administrator grant")
	}
	if !access.CanAccessBranch(in.BranchID) {
		return nil, deniedBranch()
	}
	if err := s.ensureCorporate(ctx, actor, access); err != nil {
		return nil, err
	}
	g := &domain.Group{
		ID: uuid.New(), TenantID: access.TenantID, BranchID: in.BranchID,
		Name: in.Name, Description: in.Description, State: domain.StateActive, CreatedAt: s.now(),
	}
	if err := domain.NormalizeGroup(g); err != nil {
		return nil, validation(err)
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		return s.repos.For(exec).Groups().Create(ctx, g)
	})
	if err != nil {
		return nil, err
	}
	return g, nil
}

// GroupMembers lists one group's membership for a corporate viewer.
func (s *Service) GroupMembers(
	ctx context.Context, actor authn.Actor, access WorkspaceAccess, groupID uuid.UUID,
) ([]domain.GroupMember, error) {
	if !domain.CanViewCorporate(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "the corporate workspace requires a member grant")
	}
	if err := s.ensureCorporate(ctx, actor, access); err != nil {
		return nil, err
	}
	var out []domain.GroupMember
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		group, err := repos.Groups().Get(ctx, access.TenantID, groupID)
		if err != nil {
			return err
		}
		granted, err := access.groupViewGranted(ctx, repos, group, actor.UserID)
		if err != nil {
			return err
		}
		if !granted {
			return deniedBranch()
		}
		members, err := repos.Groups().Members(ctx, access.TenantID, groupID)
		if err != nil {
			return err
		}
		out = members
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// AddGroupMember adds or updates one employee's group membership.
func (s *Service) AddGroupMember(
	ctx context.Context, actor authn.Actor, access WorkspaceAccess, groupID uuid.UUID,
	in GroupMemberInput,
) (*domain.GroupMember, error) {
	if !domain.CanManageGroups(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "group membership requires an administrator grant")
	}
	if err := s.ensureCorporate(ctx, actor, access); err != nil {
		return nil, err
	}
	role := strings.TrimSpace(in.Role)
	if role == "" {
		role = domain.GroupMemberRole
	}
	if !domain.ValidGroupRole(role) {
		return nil, apperror.New(apperror.CodeValidation, "role must be member or supervisor")
	}
	if in.UserID == uuid.Nil {
		return nil, apperror.New(apperror.CodeValidation, "userId is required")
	}
	now := s.now()
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		group, err := repos.Groups().Get(ctx, access.TenantID, groupID)
		if err != nil {
			return err
		}
		granted, err := access.groupViewGranted(ctx, repos, group, actor.UserID)
		if err != nil {
			return err
		}
		if !access.canManageGroup(group, granted) {
			return deniedBranch()
		}
		if group.State != domain.StateActive {
			return apperror.New(apperror.CodeConflict, "an archived group cannot accept members")
		}
		return repos.Groups().AddMember(ctx, access.TenantID, groupID, in.UserID, role, now)
	})
	if err != nil {
		return nil, err
	}
	return &domain.GroupMember{GroupID: groupID, UserID: in.UserID, Role: role, CreatedAt: now}, nil
}

// RemoveGroupMember removes one membership row. Assignments already created
// from a group stay with the employee; they are audited work, not membership.
func (s *Service) RemoveGroupMember(
	ctx context.Context, actor authn.Actor, access WorkspaceAccess, groupID, userID uuid.UUID,
) error {
	if !domain.CanManageGroups(access.Role) {
		return apperror.New(apperror.CodeDenied, "group membership requires an administrator grant")
	}
	if err := s.ensureCorporate(ctx, actor, access); err != nil {
		return err
	}
	return s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		group, err := repos.Groups().Get(ctx, access.TenantID, groupID)
		if err != nil {
			return err
		}
		granted, err := access.groupViewGranted(ctx, repos, group, actor.UserID)
		if err != nil {
			return err
		}
		if !access.canManageGroup(group, granted) {
			return deniedBranch()
		}
		return repos.Groups().RemoveMember(ctx, access.TenantID, groupID, userID)
	})
}

// AssignPathToGroup fans an active path out to every active group member. It is
// idempotent on (path, learner); an existing assignment is counted as skipped.
func (s *Service) AssignPathToGroup(
	ctx context.Context, actor authn.Actor, access WorkspaceAccess, in GroupAssignmentInput,
) (GroupAssignmentResult, error) {
	if !domain.CanAssignCorporate(access.Role) {
		return GroupAssignmentResult{}, apperror.New(
			apperror.CodeDenied, "assignments require a supervisor or administrator grant")
	}
	if err := s.ensureCorporate(ctx, actor, access); err != nil {
		return GroupAssignmentResult{}, err
	}
	if in.DueAt.IsZero() || !in.DueAt.After(s.now()) {
		return GroupAssignmentResult{}, apperror.New(apperror.CodeValidation, "dueAt must be in the future")
	}
	var out GroupAssignmentResult
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		path, err := repos.Paths().Get(ctx, access.TenantID, in.PathID)
		if err != nil {
			return err
		}
		if path.State != domain.StateActive {
			return apperror.New(apperror.CodeConflict, "only an active path can be assigned")
		}
		group, err := repos.Groups().Get(ctx, access.TenantID, in.GroupID)
		if err != nil {
			return err
		}
		granted, err := access.groupViewGranted(ctx, repos, group, actor.UserID)
		if err != nil {
			return err
		}
		if !granted {
			return deniedBranch()
		}
		if group.State != domain.StateActive {
			return apperror.New(apperror.CodeConflict, "an archived group cannot receive assignments")
		}
		members, err := repos.Groups().ActiveMemberIDs(ctx, access.TenantID, in.GroupID)
		if err != nil {
			return err
		}
		if len(members) == 0 {
			return apperror.New(apperror.CodeConflict, "the group has no active members")
		}
		created, err := repos.Assignments().CreateForGroup(
			ctx, access.TenantID, in.PathID, in.GroupID, in.DueAt.UTC(), members, actor.UserID, s.now())
		if err != nil {
			return err
		}
		out = GroupAssignmentResult{
			GroupID: in.GroupID, PathID: in.PathID,
			Created: created, Skipped: len(members) - created,
		}
		if out.Skipped < 0 {
			out.Skipped = 0
		}
		return nil
	})
	if err != nil {
		return GroupAssignmentResult{}, err
	}
	return out, nil
}
