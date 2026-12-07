package domain

import (
	"testing"

	"github.com/google/uuid"
)

func TestValidateInvitableRole(t *testing.T) {
	for _, role := range []string{RoleAdmin, RoleBranchAdmin, RoleInstructor, RoleEvaluator, RoleLearner, RoleGuardian, RoleFinance, RoleSupervisor, RoleModerator} {
		if err := ValidateInvitableRole(role); err != nil {
			t.Errorf("ValidateInvitableRole(%q) = %v, want nil", role, err)
		}
	}
	for _, role := range []string{"", "owner", "superuser", "platform_admin", "unknown"} {
		if err := ValidateInvitableRole(role); err == nil {
			t.Errorf("ValidateInvitableRole(%q) = nil, want validation error", role)
		}
	}
}

func TestValidateTenantRole(t *testing.T) {
	if err := ValidateTenantRole(RoleOwner); err != nil {
		t.Fatalf("ValidateTenantRole(owner) = %v, want nil", err)
	}
	if err := ValidateTenantRole("root"); err == nil {
		t.Fatal("ValidateTenantRole accepted an unknown role")
	}
}

func TestModesForRole(t *testing.T) {
	cases := map[string]int{
		RoleOwner:       3,
		RoleAdmin:       3,
		RoleBranchAdmin: 2,
		RoleInstructor:  2,
		RoleFinance:     1,
		RoleLearner:     1,
		RoleGuardian:    1,
	}
	for role, want := range cases {
		if got := len(ModesForRole(role)); got != want {
			t.Errorf("ModesForRole(%q) has %d modes, want %d", role, got, want)
		}
	}
	if got := ModesForRole(RoleLearner); len(got) != 1 || got[0] != "learn" {
		t.Errorf("learner modes = %v, want [learn]", got)
	}
}

func TestValidateMembership(t *testing.T) {
	m := &Membership{TenantID: uuid.Nil, UserID: uuid.Nil, Role: RoleOwner, Status: MembershipActive}
	if err := ValidateMembership(m); err == nil {
		t.Fatal("ValidateMembership accepted nil ids")
	}
}
