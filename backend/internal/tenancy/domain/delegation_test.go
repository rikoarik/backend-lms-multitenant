package domain

import (
	"testing"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

func TestCanGrantRoleThroughImport(t *testing.T) {
	cases := []struct {
		name, caller, granted string
		wantDenied            bool
	}{
		{"branch admin grants learner", RoleBranchAdmin, RoleLearner, false},
		{"branch admin cannot grant admin", RoleBranchAdmin, RoleAdmin, true},
		{"admin grants admin", RoleAdmin, RoleAdmin, false},
		{"owner grants admin", RoleOwner, RoleAdmin, false},
		{"learner cannot grant learner", RoleLearner, RoleLearner, true},
		{"owner role is not invitable", RoleOwner, RoleOwner, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := CanGrantRoleThroughImport(tc.caller, tc.granted)
			if (err != nil) != tc.wantDenied {
				t.Fatalf("CanGrantRoleThroughImport(%q, %q) = %v", tc.caller, tc.granted, err)
			}
			if tc.name == "branch admin cannot grant admin" {
				if ae, ok := apperror.As(err); !ok || ae.Code != apperror.CodeDenied {
					t.Fatalf("error = %v, want denied", err)
				}
			}
		})
	}
}
