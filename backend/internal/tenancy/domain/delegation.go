package domain

import (
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

// MemberImportRoles are the roles that may start a bulk member import.
// Branch administrators are allowed to add people to their branch, but they can
// never mint workspace-wide administrators.
var memberImportRoles = map[string]bool{
	RoleOwner: true, RoleAdmin: true, RoleBranchAdmin: true,
}

// CanImportMembers reports whether the membership may use the bulk import
// endpoint at all. Owners and administrators import any invitable role; branch
// administrators only roles below administrator.
func CanImportMembers(m *Membership) error {
	if m == nil || m.Status != MembershipActive || !memberImportRoles[m.Role] {
		return apperror.New(apperror.CodeDenied, "owner, admin or branch_admin role required")
	}
	return nil
}

// CanGrantRoleThroughImport enforces the delegation ceiling for a bulk import
// row. This mirrors the invitation rule: ownership is never grantable, and an
// administrator role cannot be handed out by a branch administrator.
func CanGrantRoleThroughImport(callerRole, grantedRole string) error {
	if err := ValidateInvitableRole(grantedRole); err != nil {
		return err
	}
	if callerRole == RoleBranchAdmin && grantedRole == RoleAdmin {
		return apperror.New(apperror.CodeDenied, "branch administrators cannot grant the administrator role")
	}
	if callerRole != RoleOwner && callerRole != RoleAdmin && callerRole != RoleBranchAdmin {
		return apperror.New(apperror.CodeDenied, "role cannot import members")
	}
	return nil
}
