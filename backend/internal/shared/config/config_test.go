package config

import "testing"

func TestSplitCSVNormalizesAndDeduplicates(t *testing.T) {
	got := splitCSV(" Ops@Example.com, ,ops@example.com, Second@Example.com ")
	if len(got) != 2 || got[0] != "ops@example.com" || got[1] != "second@example.com" {
		t.Fatalf("splitCSV = %#v", got)
	}
	if splitCSV("   ") != nil {
		t.Fatal("blank allowlist must be nil")
	}
}

func TestIsPlatformAdminFailsClosed(t *testing.T) {
	cfg := Config{PlatformAdminEmails: splitCSV("ops@example.com")}
	if !cfg.IsPlatformAdmin("OPS@example.com") {
		t.Fatal("case-insensitive allowlist entry was rejected")
	}
	if cfg.IsPlatformAdmin("") || cfg.IsPlatformAdmin("someone@example.com") {
		t.Fatal("unlisted actor gained platform access")
	}
	empty := Config{}
	if empty.IsPlatformAdmin("ops@example.com") {
		t.Fatal("empty allowlist must deny everyone")
	}
}

// TestDBMaxConnsPreservesHistoricalDefault guards the pool size: making it
// configurable must not silently change what a deployment without the env var
// already gets.
func TestDBMaxConnsPreservesHistoricalDefault(t *testing.T) {
	t.Setenv("LMS_DB_MAX_CONNS", "")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.DBMaxConns != 10 {
		t.Fatalf("default DBMaxConns = %d, want 10", cfg.DBMaxConns)
	}
}

func TestDBMaxConnsRejectsOutOfRange(t *testing.T) {
	for _, raw := range []string{"0", "-3", "101", "abc"} {
		t.Setenv("LMS_DB_MAX_CONNS", raw)
		if _, err := Load(); err == nil {
			t.Fatalf("Load accepted LMS_DB_MAX_CONNS=%q", raw)
		}
	}
}

func TestDBMaxConnsAcceptsOperatorOverride(t *testing.T) {
	t.Setenv("LMS_DB_MAX_CONNS", "25")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.DBMaxConns != 25 {
		t.Fatalf("DBMaxConns = %d, want 25", cfg.DBMaxConns)
	}
}

// Production password-only sessions must never authorize platform-console
// routes, even when LMS_PLATFORM_ADMIN_EMAILS is populated (WP16).
func TestPlatformPolicyEmailsFailsClosedInProduction(t *testing.T) {
	prod := Config{Env: "production", PlatformAdminEmails: splitCSV("ops@example.com")}
	if got := prod.PlatformPolicyEmails(); got != nil {
		t.Fatalf("production policy emails = %#v, want nil", got)
	}
	prodUpper := Config{Env: "PRODUCTION", PlatformAdminEmails: splitCSV("ops@example.com")}
	if got := prodUpper.PlatformPolicyEmails(); got != nil {
		t.Fatalf("case-varied production policy emails = %#v, want nil", got)
	}
	dev := Config{Env: "development", PlatformAdminEmails: splitCSV("Ops@Example.com")}
	got := dev.PlatformPolicyEmails()
	if len(got) != 1 || got[0] != "ops@example.com" {
		t.Fatalf("development policy emails = %#v", got)
	}
}
