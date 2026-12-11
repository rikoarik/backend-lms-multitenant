// Package domain holds the WP15 integration and automation rules. It is
// independent of HTTP, SQL and provider SDKs. Secrets are never stored in
// plaintext here; only hashes travel with entities. Plaintext appears once at
// creation and is returned separately by the application layer.
package domain

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Scoped credential scopes (SEC-09). Enumerated; verification is exact match.
const (
	ScopeImportLearning  = "import:learning"
	ScopeExportReport    = "export:report"
	ScopeWebhookManage   = "webhook:manage"
	ScopeAutomationManag = "automation:manage"
)

// ValidScopes is the enumerated scope catalog.
var ValidScopes = []string{
	ScopeImportLearning,
	ScopeExportReport,
	ScopeWebhookManage,
	ScopeAutomationManag,
}

// Webhook endpoint statuses.
const (
	WebhookActive   = "active"
	WebhookDisabled = "disabled"
)

// Webhook delivery statuses. pending -> delivered | failed after max attempts.
const (
	DeliveryPending   = "pending"
	DeliveryDelivered = "delivered"
	DeliveryFailed    = "failed"
)

// MaxDeliveryAttempts bounds retry. After this the delivery is failed.
const MaxDeliveryAttempts = 5

// CSV kinds and entities.
const (
	CSVImport = "import"
	CSVExport = "export"
)

// CSV entities supported in this provisional slice. SIAKAD scope is basic CSV
// mapping (prodi/semester/nilai) only; no national PDDikti connector is claimed.
const (
	EntityUsers         = "users"
	EntityEnrollments   = "enrollments"
	EntitySiakadGrades  = "siakad_grades"
)

// CSV job states: draft -> previewed -> executing -> completed | failed.
const (
	JobDraft      = "draft"
	JobPreviewed  = "previewed"
	JobExecuting  = "executing"
	JobCompleted  = "completed"
	JobFailed     = "failed"
)

// CSV row statuses.
const (
	RowPending = "pending"
	RowValid   = "valid"
	RowInvalid = "invalid"
	RowApplied = "applied"
	RowFailed  = "failed"
)

// Automation templates (FR-31).
const (
	TemplateEnrollmentReminder = "enrollment_reminder"
	TemplateDueDateReminder    = "due_date_reminder"
	TemplateCompletionNotice   = "completion_notice"
	TemplateCertificateDeliver = "certificate_delivery"
)

// ValidTemplates enumerates the provisional template catalog.
var ValidTemplates = []string{
	TemplateEnrollmentReminder,
	TemplateDueDateReminder,
	TemplateCompletionNotice,
	TemplateCertificateDeliver,
}

// Automation run outcomes.
const (
	RunDelivered      = "delivered"
	RunSkippedOptOut  = "skipped_opt_out"
	RunSkippedDisable = "skipped_disabled"
	RunFailed         = "failed"
)

// ServiceCredential is a scoped tenant credential. SecretHash is hex SHA-256;
// plaintext never persists.
type ServiceCredential struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	Name           string
	Scopes         []string
	SecretHash     string
	RevokedAt      *time.Time
	IdempotencyKey string
	CreatedBy      *uuid.UUID
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// Revoked reports whether the credential is revoked.
func (c ServiceCredential) Revoked() bool { return c.RevokedAt != nil }

// HasScope reports exact scope membership on a non-revoked credential.
func (c ServiceCredential) HasScope(scope string) bool {
	if c.Revoked() {
		return false
	}
	for _, s := range c.Scopes {
		if s == scope {
			return true
		}
	}
	return false
}

// WebhookEndpoint is a tenant allowlist URL plus event filter.
type WebhookEndpoint struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	Name           string
	URL            string
	Events         []string
	SecretHash     string
	Status         string
	IdempotencyKey string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// Enabled reports whether the endpoint receives deliveries.
func (e WebhookEndpoint) Enabled() bool { return e.Status == WebhookActive }

// WantsEvent reports whether the endpoint subscribes to the event type. An
// empty filter means all events.
func (e WebhookEndpoint) WantsEvent(eventType string) bool {
	if len(e.Events) == 0 {
		return true
	}
	for _, ev := range e.Events {
		if ev == eventType {
			return true
		}
	}
	return false
}

// WebhookDelivery is an append-only outbound delivery attempt record.
type WebhookDelivery struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	EndpointID     uuid.UUID
	EventID        string
	EventType      string
	PayloadHash    string
	Status         string
	Attempt        int
	NextRetryAt    *time.Time
	LastError      string
	IdempotencyKey string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// Terminal reports whether no further retry is allowed.
func (d WebhookDelivery) Terminal() bool {
	return d.Status == DeliveryDelivered || d.Status == DeliveryFailed
}

// CSVJob is an import/export job with mapping plus preview-then-execute.
type CSVJob struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	Kind           string
	Entity         string
	Mapping        map[string]string
	State          string
	TotalRows      int
	ValidRows      int
	InvalidRows    int
	AppliedRows    int
	Error          string
	IdempotencyKey string
	CreatedBy      *uuid.UUID
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// CSVJobRow is the per-row preview/apply result.
type CSVJobRow struct {
	TenantID uuid.UUID
	JobID    uuid.UUID
	RowNo    int
	Status   string
	Error    string
	Data     map[string]string
}

// AutomationRule is a template rule per tenant, opt-out aware.
type AutomationRule struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	Template       string
	Name           string
	TriggerEvent   string
	Filter         map[string]string
	Action         string
	Enabled        bool
	RespectOptOut  bool
	IdempotencyKey string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// AutomationRun is an append-only execution record, idempotent per
// (rule_id, event_id).
type AutomationRun struct {
	ID       uuid.UUID
	TenantID uuid.UUID
	RuleID   uuid.UUID
	EventID  string
	Status   string
	Detail   string
	CreatedAt time.Time
}

// ---------------------------------------------------------------------------
// Validation and helpers (pure, no I/O).
// ---------------------------------------------------------------------------

type validationError string

func (e validationError) Error() string { return string(e) }

func errValidation(msg string) error { return validationError(msg) }

// ValidationMessage returns the message when err is a domain validation error.
func ValidationMessage(err error) (string, bool) {
	if v, ok := err.(validationError); ok {
		return string(v), true
	}
	return "", false
}

// ValidScope reports whether the scope is enumerated.
func ValidScope(scope string) bool {
	for _, s := range ValidScopes {
		if s == scope {
			return true
		}
	}
	return false
}

// NormalizeCredential trims and validates a credential draft.
func NormalizeCredential(c *ServiceCredential) error {
	c.Name = strings.TrimSpace(c.Name)
	if c.Name == "" {
		return errValidation("credential name is required")
	}
	if utf8.RuneCountInString(c.Name) > 120 {
		return errValidation("credential name must be 120 characters or fewer")
	}
	if len(c.Scopes) == 0 {
		return errValidation("at least one scope is required")
	}
	if len(c.Scopes) > 8 {
		return errValidation("at most 8 scopes are allowed")
	}
	seen := map[string]bool{}
	for i, s := range c.Scopes {
		s = strings.TrimSpace(s)
		if !ValidScope(s) {
			return errValidation("unknown scope " + s)
		}
		if seen[s] {
			return errValidation("duplicate scope " + s)
		}
		seen[s] = true
		c.Scopes[i] = s
	}
	c.IdempotencyKey = strings.TrimSpace(c.IdempotencyKey)
	if c.IdempotencyKey == "" {
		return errValidation("idempotency key is required")
	}
	if utf8.RuneCountInString(c.IdempotencyKey) > 120 {
		return errValidation("idempotency key must be 120 characters or fewer")
	}
	if c.SecretHash == "" {
		return errValidation("secret hash is required")
	}
	return nil
}

// HashSecret hashes a plaintext secret with SHA-256 hex. Plaintext is never
// persisted; only this hash is stored.
func HashSecret(plaintext string) string {
	sum := sha256.Sum256([]byte(plaintext))
	return hex.EncodeToString(sum[:])
}

// PayloadHash hashes a webhook payload for the append-only delivery log. The
// raw payload (which may carry PII) is never stored; only this hash is.
func PayloadHash(payload []byte) string {
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:])
}

// SignPayload computes HMAC-SHA256 hex over payload with key. In this
// provisional slice the stored secret hash acts as the HMAC key so
// verification never needs plaintext at rest; a real secret vault is deferred
// to G1.
func SignPayload(keyHex string, payload []byte) string {
	key, err := hex.DecodeString(keyHex)
	if err != nil {
		key = []byte(keyHex)
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifySignature compares the presented HMAC hex with the expected value in
// constant time.
func VerifySignature(secretHash string, payload []byte, signatureHex string) bool {
	expected := SignPayload(secretHash, payload)
	sig, err1 := hex.DecodeString(strings.TrimSpace(signatureHex))
	exp, err2 := hex.DecodeString(expected)
	if err1 != nil || err2 != nil {
		return false
	}
	return hmac.Equal(sig, exp)
}

// NormalizeEndpoint validates a webhook endpoint draft.
func NormalizeEndpoint(e *WebhookEndpoint) error {
	e.Name = strings.TrimSpace(e.Name)
	if e.Name == "" {
		return errValidation("webhook name is required")
	}
	if utf8.RuneCountInString(e.Name) > 120 {
		return errValidation("webhook name must be 120 characters or fewer")
	}
	e.URL = strings.TrimSpace(e.URL)
	if e.URL == "" {
		return errValidation("webhook url is required")
	}
	if utf8.RuneCountInString(e.URL) > 2000 {
		return errValidation("webhook url must be 2000 characters or fewer")
	}
	parsed, err := url.Parse(e.URL)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" {
		return errValidation("webhook url must be an https URL")
	}
	if e.Status == "" {
		e.Status = WebhookActive
	}
	if e.Status != WebhookActive && e.Status != WebhookDisabled {
		return errValidation("webhook status must be active or disabled")
	}
	if len(e.Events) > 20 {
		return errValidation("at most 20 subscribed events are allowed")
	}
	events := make([]string, 0, len(e.Events))
	for _, ev := range e.Events {
		ev = strings.TrimSpace(ev)
		if ev == "" {
			continue
		}
		if utf8.RuneCountInString(ev) > 120 {
			return errValidation("event type must be 120 characters or fewer")
		}
		events = append(events, ev)
	}
	e.Events = events
	e.IdempotencyKey = strings.TrimSpace(e.IdempotencyKey)
	if e.IdempotencyKey == "" {
		return errValidation("idempotency key is required")
	}
	if e.SecretHash == "" {
		return errValidation("secret hash is required")
	}
	return nil
}

// NextRetry computes the retry state after a failed attempt. It returns the
// next status and next retry time; a nil time means no further retry.
func NextRetry(now time.Time, attempt int) (status string, nextAt *time.Time) {
	next := attempt + 1
	if next >= MaxDeliveryAttempts {
		return DeliveryFailed, nil
	}
	// Bounded linear backoff: 5m * next attempt. Deterministic for tests.
	at := now.Add(time.Duration(5*next) * time.Minute).UTC()
	return DeliveryPending, &at
}

// ValidateDeliveryTransition rejects illegal status moves.
func ValidateDeliveryTransition(from, to string) error {
	if from == DeliveryPending && (to == DeliveryDelivered || to == DeliveryFailed || to == DeliveryPending) {
		return nil
	}
	return errValidation("delivery is already terminal")
}

// NormalizeJob validates a CSV job draft.
func NormalizeJob(j *CSVJob) error {
	if j.Kind != CSVImport && j.Kind != CSVExport {
		return errValidation("kind must be import or export")
	}
	switch j.Entity {
	case EntityUsers, EntityEnrollments, EntitySiakadGrades:
	default:
		return errValidation("entity must be users, enrollments or siakad_grades")
	}
	if j.Mapping == nil {
		j.Mapping = map[string]string{}
	}
	if len(j.Mapping) > 50 {
		return errValidation("mapping must have at most 50 entries")
	}
	for k, v := range j.Mapping {
		if strings.TrimSpace(k) == "" || strings.TrimSpace(v) == "" {
			return errValidation("mapping keys and values must be non-empty")
		}
		if utf8.RuneCountInString(k) > 120 || utf8.RuneCountInString(v) > 120 {
			return errValidation("mapping entries must be 120 characters or fewer")
		}
	}
	j.IdempotencyKey = strings.TrimSpace(j.IdempotencyKey)
	if j.IdempotencyKey == "" {
		return errValidation("idempotency key is required")
	}
	return nil
}

// RequiredColumns returns the required source columns per entity.
func RequiredColumns(entity string) []string {
	switch entity {
	case EntityUsers:
		return []string{"email"}
	case EntityEnrollments:
		return []string{"email", "offering_id"}
	case EntitySiakadGrades:
		return []string{"student_id", "prodi", "semester", "nilai"}
	default:
		return nil
	}
}

// ValidateCSVRow validates one mapped row without writing anything.
func ValidateCSVRow(entity string, row map[string]string) error {
	for _, col := range RequiredColumns(entity) {
		value := ""
		for k, v := range row {
			if strings.EqualFold(strings.TrimSpace(k), col) {
				value = strings.TrimSpace(v)
				break
			}
		}
		if value == "" {
			return errValidation("missing required column " + col)
		}
		if col == "email" && !strings.Contains(value, "@") {
			return errValidation("invalid email")
		}
		if col == "semester" && utf8.RuneCountInString(value) > 20 {
			return errValidation("invalid semester")
		}
	}
	return nil
}

// PreviewCSV validates rows without writing. It returns per-row statuses and
// errors aligned with the input order.
func PreviewCSV(entity string, rows []map[string]string) (statuses []string, errors []string) {
	statuses = make([]string, 0, len(rows))
	errors = make([]string, 0, len(rows))
	for _, row := range rows {
		if err := ValidateCSVRow(entity, row); err != nil {
			statuses = append(statuses, RowInvalid)
			msg, _ := ValidationMessage(err)
			if msg == "" {
				msg = "invalid row"
			}
			errors = append(errors, msg)
			continue
		}
		statuses = append(statuses, RowValid)
		errors = append(errors, "")
	}
	return statuses, errors
}

// NormalizeRule validates an automation rule draft.
func NormalizeRule(r *AutomationRule) error {
	valid := false
	for _, t := range ValidTemplates {
		if r.Template == t {
			valid = true
			break
		}
	}
	if !valid {
		return errValidation("template must be enrollment_reminder, due_date_reminder, completion_notice or certificate_delivery")
	}
	r.Name = strings.TrimSpace(r.Name)
	if utf8.RuneCountInString(r.Name) > 120 {
		return errValidation("rule name must be 120 characters or fewer")
	}
	r.TriggerEvent = strings.TrimSpace(r.TriggerEvent)
	if r.TriggerEvent == "" {
		return errValidation("trigger event is required")
	}
	if utf8.RuneCountInString(r.TriggerEvent) > 120 {
		return errValidation("trigger event must be 120 characters or fewer")
	}
	if r.Filter == nil {
		r.Filter = map[string]string{}
	}
	if len(r.Filter) > 20 {
		return errValidation("filter must have at most 20 entries")
	}
	r.Action = strings.TrimSpace(r.Action)
	if r.Action == "" {
		return errValidation("action is required")
	}
	if utf8.RuneCountInString(r.Action) > 200 {
		return errValidation("action must be 200 characters or fewer")
	}
	r.IdempotencyKey = strings.TrimSpace(r.IdempotencyKey)
	if r.IdempotencyKey == "" {
		return errValidation("idempotency key is required")
	}
	return nil
}

// ResolveRun decides an automation run outcome without sending anything. A
// disabled rule never sends; when respect-opt-out is set and the recipient
// opted out, the run is skipped. Dedupe is enforced by the unique
// (tenant_id, rule_id, event_id) constraint, not here.
func ResolveRun(rule AutomationRule, optedOut bool) string {
	if !rule.Enabled {
		return RunSkippedDisable
	}
	if rule.RespectOptOut && optedOut {
		return RunSkippedOptOut
	}
	return RunDelivered
}

// Role policy. Integration and automation administration is owner/admin only;
// automation effects are opt-out aware but never grant extra privilege.
func CanManageIntegration(role string) bool {
	return role == "owner" || role == "admin"
}

// CanReadIntegration gates reads to staff. Learners never see secrets,
// endpoint hashes, job rows or runs.
func CanReadIntegration(role string) bool {
	switch role {
	case "owner", "admin", "branch_admin":
		return true
	default:
		return false
	}
}
