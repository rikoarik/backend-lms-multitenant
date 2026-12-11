// Package domain holds the platform-console provisioning and readiness rules.
// It is independent of HTTP, SQL and provider SDKs.
//
// Scope: PL-08 white-label build queue metadata and PL-09 provider readiness.
// No binary, signing key, store credential or tenant content belongs here; a
// readiness row carries the configured/missing state and nothing else.
package domain

import (
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
)

// ValidationError marks a payload the server refuses. The transport maps it to
// a 400; the message is safe to show.
type ValidationError string

func (e ValidationError) Error() string { return string(e) }

func errValidation(format string, args ...any) error {
	return ValidationError(fmt.Sprintf(format, args...))
}

// ValidationMessage reports whether err is a validation failure and returns the
// safe message.
func ValidationMessage(err error) (bool, string) {
	if v, ok := err.(ValidationError); ok {
		return true, string(v)
	}
	return false, ""
}

// ---------------------------------------------------------------------------
// White-label build queue (PL-08)
// ---------------------------------------------------------------------------

// Build states mirror the pipeline metadata vocabulary. Nothing here starts a
// build: the row records what an operator requested.
const (
	BuildRequested = "requested"
	BuildBuilding  = "building"
	BuildReview    = "review"
	BuildRejected  = "rejected"
	BuildReleased  = "released"
	BuildBlocked   = "blocked"
)

// Target platforms. Values are stored lower-case; the transport renders the
// display casing ("iOS", "Android").
const (
	PlatformIOS     = "ios"
	PlatformAndroid = "android"
)

// OpenBuildStatuses are the states that still count as in-flight work. A second
// request for the same tenant, package name and platform is refused in one of
// these states.
var OpenBuildStatuses = []string{BuildRequested, BuildBuilding, BuildReview}

// ValidPlatform reports whether a platform target is supported.
func ValidPlatform(platform string) bool {
	switch platform {
	case PlatformIOS, PlatformAndroid:
		return true
	default:
		return false
	}
}

// Build payload bounds. The reason is stored with the audit entry, so it must be
// a real sentence rather than an empty confirmation.
const (
	MinPackageName = 2
	MaxPackageName = 80
	MinReason      = 8
	MaxReason      = 500
)

// WhiteLabelBuild is one queued provisioning row. It never carries a binary,
// signing key or store credential.
type WhiteLabelBuild struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	PackageName string
	Platform    string
	Status      string
	Note        string
	RequestedBy *uuid.UUID
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// BuildView is the read projection with the tenant name/slug joined for display.
type BuildView struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	TenantName  string
	TenantSlug  string
	PackageName string
	Platform    string
	Status      string
	Note        string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// NormalizeBuildRequest validates and normalizes a queue request. It returns the
// canonical package name, platform and stored reason.
func NormalizeBuildRequest(packageName, platform, reason string) (string, string, string, error) {
	name := strings.TrimSpace(packageName)
	if !hasVisibleRunes(name) {
		return "", "", "", errValidation("packageName is required")
	}
	if n := len([]rune(name)); n < MinPackageName || n > MaxPackageName {
		return "", "", "", errValidation("packageName must be %d-%d characters", MinPackageName, MaxPackageName)
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", "", "", errValidation("packageName must not contain control characters")
		}
	}
	plat := strings.ToLower(strings.TrimSpace(platform))
	if !ValidPlatform(plat) {
		return "", "", "", errValidation("platform must be ios or android")
	}
	note := strings.TrimSpace(reason)
	if n := len([]rune(note)); n < MinReason || n > MaxReason {
		return "", "", "", errValidation("reason must be %d-%d characters", MinReason, MaxReason)
	}
	return name, plat, note, nil
}

func hasVisibleRunes(value string) bool {
	for _, r := range value {
		if !unicode.IsSpace(r) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Platform settings readiness (PL-09)
// ---------------------------------------------------------------------------

// ConfigState is the honest readiness of a platform dependency.
const (
	StateConfigured = "configured"
	StateMissing    = "missing"
	StateDegraded   = "degraded"
)

// Provider modes describe what the composition root wired.
const (
	// ModeConfigured: a real provider adapter is connected.
	ModeConfigured = "configured"
	// ModeSimulator: a deterministic local stub is active (development only).
	ModeSimulator = "simulator"
	// ModeUnavailable: the adapter fails closed because no provider is selected.
	ModeUnavailable = "unavailable"
)

// Secret reports only whether a credential is present. No value, prefix, suffix
// or hash is ever part of this struct, so a response cannot leak one.
type Secret struct {
	Configured bool
}

// ConfigRow is one platform dependency as the console shows it.
type ConfigRow struct {
	ID         string
	Owner      string
	State      string
	VerifiedAt *time.Time
	Secret     *Secret
}

// SettingsGroup groups related rows for display.
type SettingsGroup struct {
	ID   string
	Rows []ConfigRow
}

// SettingsSnapshot is the whole readiness view. Groups and rows are ordered
// deterministically so a diff between two runs is meaningful.
type SettingsSnapshot struct {
	Groups []SettingsGroup
}

// SnapshotInput is what the composition root actually knows. Booleans and modes
// only; no credential value crosses this boundary.
type SnapshotInput struct {
	// CheckedAt is when the process established the state below (startup).
	CheckedAt time.Time

	DatabaseReady     bool
	DatabaseSecret    bool
	MediaStorageReady bool

	PaymentProvider string
	AIProvider      string
	LiveRTC         string
	ExportSink      string
	Anonymizer      string
	SSO             string
	Email           string

	OperatorAllowlistCount int
	CORSOriginCount        int
}

func stateFor(mode string) string {
	switch mode {
	case ModeConfigured:
		return StateConfigured
	case ModeSimulator:
		// A stub keeps the flow verifiable but is not a provider: report degraded
		// instead of claiming a live integration.
		return StateDegraded
	default:
		return StateMissing
	}
}

func boolState(ready bool) string {
	if ready {
		return StateConfigured
	}
	return StateMissing
}

func secret(configured bool) *Secret { return &Secret{Configured: configured} }

// BuildSnapshot turns the process readiness into the console view. A row is
// never "configured" unless a real adapter is wired, and VerifiedAt is only set
// where the process actually checked the dependency at startup.
func BuildSnapshot(in SnapshotInput) SettingsSnapshot {
	var checked *time.Time
	if !in.CheckedAt.IsZero() {
		at := in.CheckedAt.UTC()
		checked = &at
	}
	return SettingsSnapshot{Groups: []SettingsGroup{
		{
			ID: "platform",
			Rows: []ConfigRow{
				{ID: "database", Owner: "Platform operations", State: boolState(in.DatabaseReady), VerifiedAt: checked, Secret: secret(in.DatabaseSecret)},
				{ID: "operator_allowlist", Owner: "Platform operations", State: boolState(in.OperatorAllowlistCount > 0)},
				{ID: "cors_origins", Owner: "Platform operations", State: boolState(in.CORSOriginCount > 0)},
			},
		},
		{
			ID: "media",
			Rows: []ConfigRow{
				{ID: "media_storage", Owner: "Media operations", State: boolState(in.MediaStorageReady), VerifiedAt: checked},
			},
		},
		{
			ID: "identity",
			Rows: []ConfigRow{
				{ID: "identity_sso", Owner: "Identity owner", State: stateFor(in.SSO), Secret: secret(in.SSO == ModeConfigured)},
			},
		},
		{
			ID: "email",
			Rows: []ConfigRow{
				{ID: "transactional_email", Owner: "Platform operations", State: stateFor(in.Email), Secret: secret(in.Email == ModeConfigured)},
			},
		},
		{
			ID: "payments",
			Rows: []ConfigRow{
				{ID: "payment_provider", Owner: "Finance systems", State: stateFor(in.PaymentProvider), Secret: secret(in.PaymentProvider == ModeConfigured)},
			},
		},
		{
			ID: "ai",
			Rows: []ConfigRow{
				{ID: "ai_provider", Owner: "AI operations", State: stateFor(in.AIProvider), Secret: secret(in.AIProvider == ModeConfigured)},
			},
		},
		{
			ID: "live",
			Rows: []ConfigRow{
				{ID: "live_rtc", Owner: "Live operations", State: stateFor(in.LiveRTC), Secret: secret(in.LiveRTC == ModeConfigured)},
			},
		},
		{
			ID: "privacy",
			Rows: []ConfigRow{
				{ID: "export_pipeline", Owner: "Privacy operations", State: stateFor(in.ExportSink)},
				{ID: "anonymizer", Owner: "Privacy operations", State: stateFor(in.Anonymizer)},
			},
		},
	}}
}
