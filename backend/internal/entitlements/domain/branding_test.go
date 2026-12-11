package domain

import "testing"

func TestNormalizeHost(t *testing.T) {
	ok := map[string]string{
		"Learn.Example.com.":  "learn.example.com",
		"  learn.example.com": "learn.example.com",
	}
	for in, want := range ok {
		got, err := NormalizeHost(in)
		if err != nil || got != want {
			t.Errorf("NormalizeHost(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	bad := []string{
		"", "https://learn.example.com", "learn.example.com/path", "learn.example.com:8443",
		"localhost", "127.0.0.1", "*.example.com", "-bad.example.com", "bad_.example.com",
	}
	for _, in := range bad {
		if _, err := NormalizeHost(in); err == nil {
			t.Errorf("NormalizeHost(%q) accepted an invalid host", in)
		}
	}
}

func TestVerificationRecordAndMatch(t *testing.T) {
	name, value := VerificationRecord("learn.example.com", "abc123")
	if name != "_dexotic-verify.learn.example.com" {
		t.Fatalf("record name = %q", name)
	}
	if !VerificationMatches(value, "abc123") {
		t.Fatal("generated record did not match")
	}
	if VerificationMatches(`"dexotic-site-verification=other"`, "abc123") {
		t.Fatal("wrong token matched")
	}
	if VerificationMatches(value, "") {
		t.Fatal("empty token matched")
	}
}

func TestBrandingValidationRejectsUnsafeAccent(t *testing.T) {
	// Mid grey has insufficient contrast against both black and white.
	if _, err := ValidateBranding(Branding{Accent: "#777777"}); err == nil {
		t.Fatal("expected contrast rejection")
	}
	got, err := ValidateBranding(Branding{Accent: "#0F62FE", Locale: "en", TimeZone: "Asia/Jakarta"})
	if err != nil {
		t.Fatalf("valid branding rejected: %v", err)
	}
	if got.OnAccent == "" {
		t.Fatal("on-accent was not computed")
	}
	if ratio := ContrastRatio(got.Accent, got.OnAccent); ratio < 4.5 {
		t.Fatalf("computed on-accent ratio = %.2f", ratio)
	}
	for _, bad := range []string{"red", "#FFF", "#GGGGGG", ""} {
		if bad == "" {
			continue
		}
		if _, err := ValidateBranding(Branding{Accent: bad}); err == nil {
			t.Errorf("accent %q accepted", bad)
		}
	}
}

func TestBrandingRejectsUnknownTermsAndLocale(t *testing.T) {
	if _, err := ValidateBranding(Branding{Terminology: map[string]string{"hack": "x"}}); err == nil {
		t.Fatal("expected unknown terminology rejection")
	}
	if _, err := ValidateBranding(Branding{Locale: "fr"}); err == nil {
		t.Fatal("expected locale rejection")
	}
	if _, err := ValidateBranding(Branding{TimeZone: "Mars/Olympus"}); err == nil {
		t.Fatal("expected time zone rejection")
	}
	got, err := ValidateBranding(Branding{Terminology: map[string]string{"course": "Program"}})
	if err != nil || got.Terminology["course"] != "Program" {
		t.Fatalf("valid terminology rejected: %v", err)
	}
}
