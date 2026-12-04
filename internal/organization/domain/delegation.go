package domain

import (
	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
)

// ScopedPermission is an effective grant already verified for an active actor.
// A nil BranchID denotes a tenant-wide grant.
type ScopedPermission struct {
	PermissionID uuid.UUID
	BranchID     *uuid.UUID
}

// ValidateDelegationCeiling verifies that every requested permission is held
// by the delegator over the entire requested scope. Callers must separately
// authorize role administration, enforce MFA and lock/recheck active grants
// within the same transaction as the change.
func ValidateDelegationCeiling(held []ScopedPermission, requested []uuid.UUID, branchID *uuid.UUID) error {
	if len(requested) == 0 || (branchID != nil && *branchID == uuid.Nil) {
		return apperror.New(apperror.CodeValidation, "permission and valid scope required")
	}
	for _, permissionID := range requested {
		if permissionID == uuid.Nil {
			return apperror.New(apperror.CodeValidation, "permission required")
		}
		covered := false
		for _, grant := range held {
			if grant.PermissionID != permissionID {
				continue
			}
			if grant.BranchID == nil || (branchID != nil && *grant.BranchID == *branchID) {
				covered = true
				break
			}
		}
		if !covered {
			return apperror.New(apperror.CodeDenied, "delegated permissions exceed actor scope")
		}
	}
	return nil
}
