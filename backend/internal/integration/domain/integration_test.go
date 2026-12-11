package domain

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

func mustCode(t *testing.T, err error, want apperror.Code) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected %s error, got nil", want)
	}
	typed, ok := apperror.As(err)
	if !ok {
		if msg, isValidation := ValidationMessage(err); isValidation {
			if want != apperror.CodeValidation {
				t.Fatalf("expected code %s, got validation (%s)", want, msg)
			}
			return
		}
		t.Fatalf("expected typed error, got %T: %v", err, err)
	}
	if typed.Code != want {
		t.Fatalf("expected code %s, got %s (%s)", want, typed.Code, typed.Message)
	}
}

func TestCredentialScopeAndRevocation(t *testing.T) {
	c := ServiceCredential{Scopes: []string{ScopeImportLearning}, SecretHash: HashSecret("s3cret")}
	if !c.HasScope(ScopeImportLearning) {
		t.Fatal("credential should have import scope")
	}
	if c.HasScope(ScopeExportReport) {
		t.Fatal("credential must not have export scope")
	}
	if HashSecret("s3cret") == "s3cret" {
		t.Fatal("hash must not equal plaintext")
	}
	now := time.Now()
	c.RevokedAt = &now
	if !c.Revoked() {
		t.Fatal("credential should be revoked")
	}
	if c.HasScope(ScopeImportLearning) {
		t.Fatal("revoked credential must fail closed")
	}
}

func TestNormalizeCredentialRejectsUnknownScope(t *testing.T) {
	c := &ServiceCredential{Name: "siakad", Scopes: []string{"admin:*"}, SecretHash: "h", IdempotencyKey: "k1"}
	if err := NormalizeCredential(c); err == nil {
		t.Fatal("unknown scope should be rejected")
	}
	dup := &ServiceCredential{Name: "x", Scopes: []string{ScopeImportLearning, ScopeImportLearning}, SecretHash: "h", IdempotencyKey: "k2"}
	if err := NormalizeCredential(dup); err == nil {
		t.Fatal("duplicate scope should be rejected")
	}
}

func TestWebhookHMACVerify(t *testing.T) {
	secret := HashSecret("webhook-secret")
	payload := []byte(`{"event":"enrollment.created"}`)
	sig := SignPayload(secret, payload)
	if !VerifySignature(secret, payload, sig) {
		t.Fatal("valid signature should verify")
	}
	if VerifySignature(secret, []byte(`{"event":"other"}`), sig) {
		t.Fatal("tampered payload must not verify")
	}
}

func TestNormalizeEndpointRequiresHTTPS(t *testing.T) {
	e := &WebhookEndpoint{Name: "hook", URL: "http://example.com/hook", SecretHash: "h", IdempotencyKey: "k"}
	if err := NormalizeEndpoint(e); err == nil {
		t.Fatal("non-https url should be rejected")
	}
	ok := &WebhookEndpoint{Name: "hook", URL: "https://example.com/hook", SecretHash: "h", IdempotencyKey: "k"}
	if err := NormalizeEndpoint(ok); err != nil {
		t.Fatalf("https endpoint should validate: %v", err)
	}
	if !ok.Enabled() || !ok.WantsEvent("anything") {
		t.Fatal("active endpoint with empty filter should accept events")
	}
}

func TestDeliveryRetryAndTerminal(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	status, next := NextRetry(now, 0)
	if status != DeliveryPending || next == nil {
		t.Fatalf("first failure should schedule retry, got %s", status)
	}
	status, next = NextRetry(now, MaxDeliveryAttempts-1)
	if status != DeliveryFailed || next != nil {
		t.Fatalf("max attempt should fail terminally, got %s", status)
	}
	if err := ValidateDeliveryTransition(DeliveryPending, DeliveryDelivered); err != nil {
		t.Fatalf("pending->delivered should be legal: %v", err)
	}
	if err := ValidateDeliveryTransition(DeliveryDelivered, DeliveryPending); err == nil {
		t.Fatal("delivered must be terminal")
	}
}

func TestPreviewCSVWithoutWrite(t *testing.T) {
	rows := []map[string]string{
		{"email": "a@example.com"},
		{"email": "not-an-email"},
		{"name": "no email"},
	}
	statuses, errs := PreviewCSV(EntityUsers, rows)
	if len(statuses) != 3 {
		t.Fatalf("expected 3 statuses, got %d", len(statuses))
	}
	if statuses[0] != RowValid || statuses[1] != RowInvalid || statuses[2] != RowInvalid {
		t.Fatalf("unexpected statuses %v", statuses)
	}
	if errs[0] != "" || errs[1] == "" {
		t.Fatalf("unexpected errors %v", errs)
	}
}

func TestSiakadGradesRequireProdiSemesterNilai(t *testing.T) {
	ok := map[string]string{"student_id": "S1", "prodi": "TI", "semester": "3", "nilai": "A"}
	if err := ValidateCSVRow(EntitySiakadGrades, ok); err != nil {
		t.Fatalf("valid siakad row rejected: %v", err)
	}
	missing := map[string]string{"student_id": "S1", "prodi": "TI"}
	if err := ValidateCSVRow(EntitySiakadGrades, missing); err == nil {
		t.Fatal("missing semester/nilai should be rejected")
	}
}

func TestAutomationDedupeAndOptOut(t *testing.T) {
	rule := AutomationRule{Template: TemplateCompletionNotice, TriggerEvent: "course.completed", Action: "notify", Enabled: true, RespectOptOut: true}
	if got := ResolveRun(rule, false); got != RunDelivered {
		t.Fatalf("opted-in should deliver, got %s", got)
	}
	if got := ResolveRun(rule, true); got != RunSkippedOptOut {
		t.Fatalf("opted-out should skip, got %s", got)
	}
	rule.Enabled = false
	if got := ResolveRun(rule, false); got != RunSkippedDisable {
		t.Fatalf("disabled rule should skip, got %s", got)
	}
	if err := NormalizeRule(&AutomationRule{Template: "unknown", TriggerEvent: "x", Action: "y", IdempotencyKey: "k"}); err == nil {
		t.Fatal("unknown template should be rejected")
	}
}

func TestRolePolicy(t *testing.T) {
	for _, role := range []string{"owner", "admin"} {
		if !CanManageIntegration(role) {
			t.Fatalf("%s should manage integration", role)
		}
	}
	if CanManageIntegration("learner") {
		t.Fatal("learner must not manage integration")
	}
	if CanReadIntegration("learner") {
		t.Fatal("learner must not read integration")
	}
	if !CanReadIntegration("branch_admin") {
		t.Fatal("branch_admin should read integration")
	}
}

func TestNormalizeJob(t *testing.T) {
	j := &CSVJob{Kind: CSVImport, Entity: EntityUsers, Mapping: map[string]string{"email": "email"}, IdempotencyKey: "k"}
	if err := NormalizeJob(j); err != nil {
		t.Fatalf("valid job rejected: %v", err)
	}
	bad := &CSVJob{Kind: "sync", Entity: EntityUsers, IdempotencyKey: "k"}
	if err := NormalizeJob(bad); err == nil {
		t.Fatal("unknown kind should be rejected")
	}
	_ = strings.TrimSpace("keep-import")
	_ = uuid.New()
}
