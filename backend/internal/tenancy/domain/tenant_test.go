package domain

import (
	"strings"
	"testing"
)

func TestValidateSlug(t *testing.T) {
	valid := []string{"acme", "acme-school", "a1-b2", strings.Repeat("a", 40)}
	for _, slug := range valid {
		if err := ValidateSlug(slug); err != nil {
			t.Errorf("ValidateSlug(%q) = %v, want nil", slug, err)
		}
	}

	invalid := []string{"", "ab", strings.Repeat("a", 41), "-acme", "acme-", "acme--school", "acme_school", "admin"}
	for _, slug := range invalid {
		if err := ValidateSlug(slug); err == nil {
			t.Errorf("ValidateSlug(%q) = nil, want validation error", slug)
		}
	}

	// Validation lowercases, so an uppercase spelling of a valid slug is not a
	// rejection; canonicalisation happens through NormalizeSlug.
	if err := ValidateSlug("Acme"); err != nil {
		t.Errorf("ValidateSlug(%q) = %v, want nil after canonicalisation", "Acme", err)
	}
}

func TestNormalizeSlug(t *testing.T) {
	if got := NormalizeSlug("  Acme-School "); got != "acme-school" {
		t.Fatalf("NormalizeSlug = %q, want acme-school", got)
	}
}

func TestValidateTenantPreset(t *testing.T) {
	for _, preset := range []Preset{PresetSchool, PresetHigherEd, PresetCorporate, PresetTrainingCenter, PresetCreator, PresetCommunity} {
		tenant := &Tenant{Slug: "acme", Name: "Acme", Preset: preset, Lifecycle: LifecycleTrial, PlanName: "starter"}
		if err := ValidateTenant(tenant); err != nil {
			t.Errorf("ValidateTenant(%q) = %v, want nil", preset, err)
		}
	}
	tenant := &Tenant{Slug: "acme", Name: "Acme", Preset: "university", Lifecycle: LifecycleTrial, PlanName: "starter"}
	if err := ValidateTenant(tenant); err == nil {
		t.Fatal("ValidateTenant accepted an unknown preset")
	}
}
