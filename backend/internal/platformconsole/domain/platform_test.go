package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/dexotic/dexotic-lms/backend/internal/platformconsole/domain"
)

func TestNormalizeBuildRequest(t *testing.T) {
	name, platform, note, err := domain.NormalizeBuildRequest("  Nusantara iOS  ", "IOS", "  release the approved v1.5 package  ")
	if err != nil {
		t.Fatalf("valid request rejected: %v", err)
	}
	if name != "Nusantara iOS" {
		t.Fatalf("package name = %q", name)
	}
	if platform != domain.PlatformIOS {
		t.Fatalf("platform = %q, want ios", platform)
	}
	if note != "release the approved v1.5 package" {
		t.Fatalf("note = %q", note)
	}

	invalid := []struct {
		name, pkg, platform, reason string
	}{
		{"empty package", "   ", "ios", "a long enough reason"},
		{"short package", "a", "ios", "a long enough reason"},
		{"long package", strings.Repeat("x", domain.MaxPackageName+1), "ios", "a long enough reason"},
		{"control char", "pkg\nname", "ios", "a long enough reason"},
		{"unknown platform", "Nusantara", "windows", "a long enough reason"},
		{"short reason", "Nusantara", "ios", "short"},
		{"long reason", "Nusantara", "ios", strings.Repeat("x", domain.MaxReason+1)},
	}
	for _, tc := range invalid {
		if _, _, _, err := domain.NormalizeBuildRequest(tc.pkg, tc.platform, tc.reason); err == nil {
			t.Errorf("%s: expected a validation error", tc.name)
		} else if ok, _ := domain.ValidationMessage(err); !ok {
			t.Errorf("%s: error is not a validation error: %v", tc.name, err)
		}
	}
}

func TestBuildSnapshotNeverClaimsALiveProvider(t *testing.T) {
	checked := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	snapshot := domain.BuildSnapshot(domain.SnapshotInput{
		CheckedAt:              checked,
		DatabaseReady:          true,
		DatabaseSecret:         true,
		MediaStorageReady:      true,
		PaymentProvider:        domain.ModeSimulator,
		AIProvider:             domain.ModeUnavailable,
		LiveRTC:                domain.ModeSimulator,
		ExportSink:             domain.ModeSimulator,
		Anonymizer:             domain.ModeSimulator,
		SSO:                    domain.ModeUnavailable,
		Email:                  domain.ModeUnavailable,
		OperatorAllowlistCount: 2,
		CORSOriginCount:        0,
	})

	rows := map[string]domain.ConfigRow{}
	groups := make([]string, 0, len(snapshot.Groups))
	for _, group := range snapshot.Groups {
		groups = append(groups, group.ID)
		for _, row := range group.Rows {
			if _, dup := rows[row.ID]; dup {
				t.Fatalf("row %q appears twice", row.ID)
			}
			rows[row.ID] = row
		}
	}
	if len(groups) == 0 || groups[0] != "platform" {
		t.Fatalf("group order = %v, want platform first", groups)
	}

	expect := map[string]string{
		"database":            domain.StateConfigured,
		"operator_allowlist":  domain.StateConfigured,
		"cors_origins":        domain.StateMissing,
		"media_storage":       domain.StateConfigured,
		"identity_sso":        domain.StateMissing,
		"transactional_email": domain.StateMissing,
		"payment_provider":    domain.StateDegraded,
		"ai_provider":         domain.StateMissing,
		"live_rtc":            domain.StateDegraded,
		"export_pipeline":     domain.StateDegraded,
		"anonymizer":          domain.StateDegraded,
	}
	if len(rows) != len(expect) {
		t.Fatalf("rows = %d, want %d", len(rows), len(expect))
	}
	for id, want := range expect {
		row, ok := rows[id]
		if !ok {
			t.Errorf("missing row %q", id)
			continue
		}
		if row.State != want {
			t.Errorf("row %q state = %q, want %q", id, row.State, want)
		}
		if row.Owner == "" {
			t.Errorf("row %q has no owner", id)
		}
	}

	// Only startup-checked dependencies carry a verified timestamp.
	if rows["database"].VerifiedAt == nil || rows["media_storage"].VerifiedAt == nil {
		t.Fatal("startup-checked rows must carry a verified timestamp")
	}
	if rows["payment_provider"].VerifiedAt != nil {
		t.Fatal("a simulator must not report a verified provider timestamp")
	}

	// A secret is a state only: the struct cannot carry a value.
	if rows["database"].Secret == nil || !rows["database"].Secret.Configured {
		t.Fatal("database secret should report configured")
	}
	if rows["payment_provider"].Secret == nil || rows["payment_provider"].Secret.Configured {
		t.Fatal("a simulator has no provider credential")
	}
	if rows["media_storage"].Secret != nil {
		t.Fatal("media storage has no secret concept")
	}
}
