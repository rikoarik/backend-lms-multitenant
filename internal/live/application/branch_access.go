package application

import (
	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/live/domain"
)

// CanAccessBranch reports whether the actor's verified grants cover a
// branch-scoped session. A nil branch is tenant-scoped and always accessible
// to an active member.
func (a WorkspaceAccess) CanAccessBranch(branchID *uuid.UUID) bool {
	if branchID == nil || *branchID == uuid.Nil {
		return true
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

// CanReview implements the approved R1 review scope: owner/admin tenant-wide,
// branch_admin for granted branches only (a tenant-scoped session grants no
// branch review), instructor for sessions they host. Host designation alone
// never grants review to any other role.
func (a WorkspaceAccess) CanReview(isHost bool, branchID *uuid.UUID) bool {
	if domain.CanReviewSession(a.Role) {
		return true
	}
	switch a.Role {
	case "branch_admin":
		return branchID != nil && *branchID != uuid.Nil && a.CanAccessBranch(branchID)
	case "instructor":
		return isHost
	default:
		return false
	}
}
