package policy

import (
	"context"
	"strings"
	"testing"

	"github.com/dexotic/dexotic-lms/internal/tenancy/domain"
)

const testPolicy = `{"school":{"planName":"test-plan","branchCode":"MAIN","timezone":"Asia/Jakarta","ownerRoleKey":"owner","ownerRoleName":"Owner","ownerPermissionKeys":["org:read","org:write"]}}`

func TestPolicySnapshotProvidesConsistentConfiguration(t *testing.T) {
	if empty, err := Parse(""); err != nil || empty != nil {
		t.Fatalf("empty policy=%v error=%v", empty, err)
	}
	snapshot, err := Parse(testPolicy)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := snapshot.InitialPlan(context.Background(), domain.PresetSchool)
	if err != nil || plan != "test-plan" {
		t.Fatalf("plan=%q error=%v", plan, err)
	}
	config, err := snapshot.ForPreset(context.Background(), "school")
	if err != nil || config.BranchCode != "MAIN" || len(config.OwnerPermissionKeys) != 2 {
		t.Fatalf("config=%+v error=%v", config, err)
	}
	config.OwnerPermissionKeys[0] = "modified"
	again, err := snapshot.ForPreset(context.Background(), "school")
	if err != nil || again.OwnerPermissionKeys[0] != "org:read" {
		t.Fatalf("snapshot mutated: %+v %v", again, err)
	}
	if _, err := snapshot.InitialPlan(context.Background(), domain.PresetCorporate); err == nil {
		t.Fatal("unconfigured preset accepted")
	}
}

func TestPolicyRejectsInvalidConfiguration(t *testing.T) {
	for _, tc := range []struct{ name, raw string }{
		{"empty object", `{}`},
		{"unknown preset", strings.Replace(testPolicy, `"school"`, `"unknown"`, 1)},
		{"empty plan", strings.Replace(testPolicy, `"test-plan"`, `""`, 1)},
		{"invalid code", strings.Replace(testPolicy, `"MAIN"`, `"lowercase"`, 1)},
		{"local timezone", strings.Replace(testPolicy, `"Asia/Jakarta"`, `"Local"`, 1)},
		{"unknown field", strings.Replace(testPolicy, `"planName"`, `"unknown"`, 1)},
		{"duplicate permission", strings.Replace(testPolicy, `"org:write"`, `"org:read"`, 1)},
		{"duplicate preset", strings.TrimSuffix(testPolicy, "}") + "," + strings.TrimPrefix(testPolicy, "{")},
		{"trailing JSON", testPolicy + `{}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Parse(tc.raw); err == nil {
				t.Fatal("invalid configuration accepted")
			}
		})
	}
}
