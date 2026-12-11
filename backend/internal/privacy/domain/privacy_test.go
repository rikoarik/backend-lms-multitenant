package domain_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/privacy/domain"
)

func TestRequestStateMachine(t *testing.T) {
	legal := [][2]string{
		{domain.RequestStateRequested, domain.RequestStateVerifying},
		{domain.RequestStateVerifying, domain.RequestStateInReview},
		{domain.RequestStateVerifying, domain.RequestStateRejected},
		{domain.RequestStateInReview, domain.RequestStateExecuting},
		{domain.RequestStateInReview, domain.RequestStateBlockedLegalHold},
		{domain.RequestStateExecuting, domain.RequestStateCompleted},
		{domain.RequestStateBlockedLegalHold, domain.RequestStateInReview},
	}
	for _, tc := range legal {
		if err := domain.TransitionRequest(tc[0], tc[1]); err != nil {
			t.Fatalf("transition %s -> %s rejected: %v", tc[0], tc[1], err)
		}
	}
	illegal := [][2]string{
		{domain.RequestStateRequested, domain.RequestStateExecuting},
		{domain.RequestStateRequested, domain.RequestStateCompleted},
		{domain.RequestStateCompleted, domain.RequestStateInReview},
		{domain.RequestStateRejected, domain.RequestStateInReview},
		{domain.RequestStateBlockedLegalHold, domain.RequestStateCompleted},
	}
	for _, tc := range illegal {
		if err := domain.TransitionRequest(tc[0], tc[1]); err == nil {
			t.Fatalf("transition %s -> %s allowed, want rejection", tc[0], tc[1])
		}
	}
}

func TestLegalHoldBlocksDelete(t *testing.T) {
	subject := uuid.New()
	other := uuid.New()
	tenantHold := domain.LegalHold{Active: true, Scope: domain.HoldScopeTenant}
	if !tenantHold.Covers(subject) {
		t.Fatal("tenant hold must cover every subject")
	}
	userHold := domain.LegalHold{Active: true, Scope: domain.HoldScopeUser, SubjectUserID: &subject}
	if !userHold.Covers(subject) {
		t.Fatal("user hold must cover its subject")
	}
	if userHold.Covers(other) {
		t.Fatal("user hold must not cover another subject")
	}
	revoked := domain.LegalHold{Active: false, Scope: domain.HoldScopeTenant}
	if revoked.Covers(subject) {
		t.Fatal("revoked hold must not block")
	}
}

func TestAbuseDedupeAndAppealGraph(t *testing.T) {
	if err := domain.TransitionAbuse(domain.AbuseStateOpen, domain.AbuseStateTriaged); err != nil {
		t.Fatalf("open -> triaged: %v", err)
	}
	if err := domain.TransitionAbuse(domain.AbuseStateTriaged, domain.AbuseStateActioned); err != nil {
		t.Fatalf("triaged -> actioned: %v", err)
	}
	if err := domain.TransitionAbuse(domain.AbuseStateActioned, domain.AbuseStateOpen); err != nil {
		t.Fatalf("actioned -> open (appeal): %v", err)
	}
	if err := domain.TransitionAbuse(domain.AbuseStateOpen, domain.AbuseStateActioned); err == nil {
		t.Fatal("open -> actioned must be rejected (triage first)")
	}
}

func TestRetentionOnlyNarrows(t *testing.T) {
	if err := domain.NarrowRetention(domain.RetentionAIChat, 90, 30); err != nil {
		t.Fatalf("narrowing accepted value rejected: %v", err)
	}
	if err := domain.NarrowRetention(domain.RetentionAIChat, 90, 120); err == nil {
		t.Fatal("widening must be rejected while G1 is undecided")
	}
	stored, _ := domain.DefaultRetentionDays[domain.RetentionAudit], true
	if err := domain.NarrowRetention(domain.RetentionAudit, stored, stored); err != nil {
		t.Fatalf("keeping the ceiling must be accepted: %v", err)
	}
	if err := domain.NarrowRetention("nope", 10, 5); err == nil {
		t.Fatal("unknown category must be rejected")
	}
}

func TestInputValidation(t *testing.T) {
	if err := domain.NormalizeRequestInput("delete-everything", "k", ""); err == nil {
		t.Fatal("unknown kind must be rejected")
	}
	if err := domain.NormalizeRequestInput("delete", "", ""); err == nil {
		t.Fatal("missing idempotency key must be rejected")
	}
	if err := domain.NormalizeAbuse("post", "", ""); err == nil {
		t.Fatal("missing reason code must be rejected")
	}
	if err := domain.NormalizeTicket("", "body"); err == nil {
		t.Fatal("missing subject must be rejected")
	}
	if err := domain.NormalizeIncident("", "high", ""); err == nil {
		t.Fatal("missing title must be rejected")
	}
}

func TestRolePolicy(t *testing.T) {
	if !domain.CanManagePrivacy("owner") || !domain.CanManagePrivacy("admin") {
		t.Fatal("privacy management needs owner/admin")
	}
	if domain.CanManagePrivacy("learner") || domain.CanManagePrivacy("moderator") {
		t.Fatal("learners and moderators must not manage privacy")
	}
	if !domain.CanModerateAbuse("moderator") {
		t.Fatal("moderators must triage abuse")
	}
	if domain.CanModerateAbuse("learner") {
		t.Fatal("learners must not triage abuse")
	}
	if !domain.CanReadRetention("finance") {
		t.Fatal("finance must read retention")
	}
	if domain.CanReadRetention("learner") {
		t.Fatal("learners must not read retention")
	}
}

func TestPlatformCaseStatusMapping(t *testing.T) {
	cases := map[string]string{
		domain.TicketStateOpen:    domain.CaseStatusOpen,
		domain.TicketStatePending: domain.CaseStatusPending,
		domain.TicketStateClosed:  domain.CaseStatusResolved,
		"unknown":                 domain.CaseStatusOpen,
	}
	for state, want := range cases {
		if got := domain.PlatformCaseStatus(state); got != want {
			t.Errorf("PlatformCaseStatus(%q) = %q, want %q", state, got, want)
		}
	}
}

func TestSeverityCatalog(t *testing.T) {
	for _, valid := range []string{domain.SeverityLow, domain.SeverityNormal, domain.SeverityHigh} {
		if !domain.ValidSeverity(valid) {
			t.Errorf("severity %q should be valid", valid)
		}
	}
	for _, invalid := range []string{"", "critical", "urgent"} {
		if domain.ValidSeverity(invalid) {
			t.Errorf("severity %q must be rejected", invalid)
		}
	}
	if domain.DefaultSeverity != domain.SeverityNormal {
		t.Fatal("a new ticket must default to normal severity")
	}
}
