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
