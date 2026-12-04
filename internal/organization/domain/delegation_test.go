package domain

import (
	"testing"

	"github.com/google/uuid"
)

func TestDelegationCeilingRespectsPermissionAndBranchScope(t *testing.T) {
	read, write, other := uuid.New(), uuid.New(), uuid.New()
	branchA, branchB, zero := uuid.New(), uuid.New(), uuid.Nil
	held := []ScopedPermission{{PermissionID: read, BranchID: nil}, {PermissionID: write, BranchID: &branchA}}
	for _, tc := range []struct {
		name        string
		permissions []uuid.UUID
		branch      *uuid.UUID
		allowed     bool
	}{
		{"global permission", []uuid.UUID{read}, nil, true},
		{"combined grants same branch", []uuid.UUID{read, write}, &branchA, true},
		{"global covers branch", []uuid.UUID{read}, &branchB, true},
		{"other branch denied", []uuid.UUID{write}, &branchB, false},
		{"branch cannot grant global", []uuid.UUID{write}, nil, false},
		{"unknown permission denied", []uuid.UUID{read, other}, &branchA, false},
		{"empty scope invalid", []uuid.UUID{read}, &zero, false},
		{"empty permissions invalid", nil, &branchA, false},
		{"nil permission invalid", []uuid.UUID{uuid.Nil}, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateDelegationCeiling(held, tc.permissions, tc.branch)
			if (err == nil) != tc.allowed {
				t.Fatalf("allowed=%v, error=%v", tc.allowed, err)
			}
		})
	}
}
