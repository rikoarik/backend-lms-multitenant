// Package domain holds the WP14 privacy, support and incident rules (FR-28).
// It is independent of HTTP, SQL and provider SDKs. Legal-compliance claims
// (UU PDP, child privacy) are deferred to G4; nothing here asserts compliance.
package domain

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// ---------------------------------------------------------------------------
// Privacy requests
// ---------------------------------------------------------------------------

// Request kinds supported by the provisional WP14 workflow.
const (
	RequestKindExport         = "export"
	RequestKindDelete         = "delete"
	RequestKindRectify        = "rectify"
	RequestKindGuardianChange = "guardian-change"
)

// Request states. blocked_legal_hold is a holding state entered when an
// active legal hold blocks delete execution; the request resumes to in_review
// after the hold is revoked and staff re-executes it.
const (
	RequestStateRequested        = "requested"
	RequestStateVerifying        = "verifying"
	RequestStateInReview         = "in_review"
	RequestStateExecuting        = "executing"
	RequestStateCompleted        = "completed"
	RequestStateRejected         = "rejected"
	RequestStateBlockedLegalHold = "blocked_legal_hold"
)

// ValidRequestKind reports whether the kind is supported.
func ValidRequestKind(kind string) bool {
	switch kind {
	case RequestKindExport, RequestKindDelete, RequestKindRectify, RequestKindGuardianChange:
		return true
	default:
		return false
	}
}

// requestTransitions is the allowed state graph. Creation always starts at
// requested; the verify action walks requested -> verifying -> in_review (or
// rejected); execute walks in_review -> executing -> completed, or parks the
// request at blocked_legal_hold while a hold is active.
var requestTransitions = map[string][]string{
	RequestStateRequested:        {RequestStateVerifying},
	RequestStateVerifying:        {RequestStateInReview, RequestStateRejected},
	RequestStateInReview:         {RequestStateExecuting, RequestStateRejected, RequestStateBlockedLegalHold},
	RequestStateExecuting:        {RequestStateCompleted, RequestStateBlockedLegalHold},
	RequestStateBlockedLegalHold: {RequestStateInReview},
	RequestStateCompleted:        {},
	RequestStateRejected:         {},
}

// TransitionRequest rejects an illegal privacy-request state change.
func TransitionRequest(from, to string) error {
	for _, next := range requestTransitions[from] {
		if next == to {
			return nil
		}
	}
	return errValidation("request cannot move from " + from + " to " + to)
}

// PrivacyRequest is one data-subject request scoped to a tenant and a subject
// user. Delete never crosses tenants (BR-T08): RLS plus the tenant-scoped
// transaction keep every write inside the request tenant, and the subject must
// hold an active membership there.
type PrivacyRequest struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	SubjectUserID  uuid.UUID
	Kind           string
	State          string
	IdempotencyKey string
	RequestedBy    uuid.UUID
	VerifiedAt     *time.Time
	VerifiedBy     *uuid.UUID
	ExecutedAt     *time.Time
	ExportJobRef   string
	Note           string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// PrivacyRequestEvent is one append-only history entry per request. The note
// never carries raw PII, tokens or secrets.
type PrivacyRequestEvent struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	RequestID uuid.UUID
	FromState string
	ToState   string
	ActorID   *uuid.UUID
	Reason    string
	CreatedAt time.Time
}

// NormalizeRequestInput validates a create payload.
func NormalizeRequestInput(kind, idempotencyKey, note string) error {
	if !ValidRequestKind(strings.TrimSpace(kind)) {
		return errValidation("kind must be export, delete, rectify or guardian-change")
	}
	if strings.TrimSpace(idempotencyKey) == "" {
		return errValidation("idempotencyKey is required")
	}
	if utf8.RuneCountInString(idempotencyKey) > 100 {
		return errValidation("idempotencyKey must be 100 characters or fewer")
	}
	if utf8.RuneCountInString(note) > 2000 {
		return errValidation("note must be 2000 characters or fewer")
	}
	return nil
}

// Verify methods accepted by the verify action.
const (
	VerifyMethodMembership = "membership"
	VerifyMethodGuardian   = "guardian"
)

// Verify decisions accepted by the verify action.
const (
	VerifyBegin   = "begin"
	VerifyApprove = "approve"
	VerifyReject  = "reject"
)

// ---------------------------------------------------------------------------
// Legal holds
// ---------------------------------------------------------------------------

// Hold scopes: a tenant-wide hold blocks every delete in the tenant, a user
// hold blocks only that subject's delete.
const (
	HoldScopeTenant = "tenant"
	HoldScopeUser   = "user"
)

// ValidHoldScope reports whether the scope is supported.
func ValidHoldScope(scope string) bool {
	return scope == HoldScopeTenant || scope == HoldScopeUser
}

// LegalHold blocks delete execution while active. Revocation keeps the row
// with a reason; history is never removed.
type LegalHold struct {
	ID            uuid.UUID
	TenantID      uuid.UUID
	Scope         string
	SubjectUserID *uuid.UUID
	Reason        string
	Active        bool
	CreatedBy     *uuid.UUID
	RevokedBy     *uuid.UUID
	RevokeReason  string
	CreatedAt     time.Time
	RevokedAt     *time.Time
}

// Covers reports whether the hold blocks a delete for the subject.
func (h LegalHold) Covers(subjectUserID uuid.UUID) bool {
	if !h.Active {
		return false
	}
	if h.Scope == HoldScopeTenant {
		return true
	}
	return h.SubjectUserID != nil && *h.SubjectUserID == subjectUserID
}

// NormalizeHold validates a create-hold payload.
func NormalizeHold(scope string, subjectUserID *uuid.UUID, reason string) error {
	if !ValidHoldScope(strings.TrimSpace(scope)) {
		return errValidation("scope must be tenant or user")
	}
	if strings.TrimSpace(scope) == HoldScopeUser && subjectUserID == nil {
		return errValidation("a user hold requires a subject user")
	}
	if strings.TrimSpace(reason) == "" {
		return errValidation("reason is required")
	}
	if utf8.RuneCountInString(reason) > 1000 {
		return errValidation("reason must be 1000 characters or fewer")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Abuse reports
// ---------------------------------------------------------------------------

// Abuse states.
const (
	AbuseStateOpen      = "open"
	AbuseStateTriaged   = "triaged"
	AbuseStateActioned  = "actioned"
	AbuseStateDismissed = "dismissed"
)

// Abuse target types.
const (
	AbuseTargetPost   = "post"
	AbuseTargetMember = "member"
	AbuseTargetEvent  = "event"
)

// ValidAbuseTarget reports whether the target type is supported.
func ValidAbuseTarget(target string) bool {
	switch target {
	case AbuseTargetPost, AbuseTargetMember, AbuseTargetEvent:
		return true
	default:
		return false
	}
}

// abuseTransitions is the allowed graph. An appeal reopens an actioned or
// dismissed report to open for re-review; the appeal itself is recorded on the
// row with reason, actor and timestamp.
var abuseTransitions = map[string][]string{
	AbuseStateOpen:      {AbuseStateTriaged, AbuseStateDismissed},
	AbuseStateTriaged:   {AbuseStateActioned, AbuseStateDismissed},
	AbuseStateActioned:  {AbuseStateOpen},
	AbuseStateDismissed: {AbuseStateOpen},
}

// TransitionAbuse rejects an illegal abuse-report state change.
func TransitionAbuse(from, to string) error {
	for _, next := range abuseTransitions[from] {
		if next == to {
			return nil
		}
	}
	return errValidation("abuse report cannot move from " + from + " to " + to)
}

// AbuseReport is a cross-module report. Dedupe is per
// (tenant, reporter, target): the repository enforces it with a unique
// constraint and maps the conflict to CodeConflict.
type AbuseReport struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	ReporterID   uuid.UUID
	TargetType   string
	TargetID     uuid.UUID
	ReasonCode   string
	Note         string
	State        string
	ActionNote   string
	AppealCount  int
	AppealReason string
	AppealedBy   *uuid.UUID
	AppealedAt   *time.Time
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// NormalizeAbuse validates a create-report payload.
func NormalizeAbuse(targetType, reasonCode, note string) error {
	if !ValidAbuseTarget(strings.TrimSpace(targetType)) {
		return errValidation("targetType must be post, member or event")
	}
	if strings.TrimSpace(reasonCode) == "" {
		return errValidation("reasonCode is required")
	}
	if utf8.RuneCountInString(reasonCode) > 100 {
		return errValidation("reasonCode must be 100 characters or fewer")
	}
	if utf8.RuneCountInString(note) > 2000 {
		return errValidation("note must be 2000 characters or fewer")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Support tickets
// ---------------------------------------------------------------------------

// Ticket states.
const (
	TicketStateOpen    = "open"
	TicketStatePending = "pending"
	TicketStateClosed  = "closed"
)

var ticketTransitions = map[string][]string{
	TicketStateOpen:    {TicketStatePending, TicketStateClosed},
	TicketStatePending: {TicketStatePending, TicketStateClosed},
	TicketStateClosed:  {},
}

// TransitionTicket rejects an illegal ticket state change.
func TransitionTicket(from, to string) error {
	for _, next := range ticketTransitions[from] {
		if next == to {
			return nil
		}
	}
	return errValidation("ticket cannot move from " + from + " to " + to)
}

// Ticket event kinds.
const (
	TicketEventMessage      = "message"
	TicketEventInternalNote = "internal_note"
	TicketEventState        = "state"
)

// SupportTicket is a tenant-scoped support case. Severity and the assignee are
// platform triage metadata; they carry honest defaults (normal / unassigned)
// until a platform operator triages the case.
type SupportTicket struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	RequesterID    uuid.UUID
	Subject        string
	State          string
	Severity       string
	AssigneeID     *uuid.UUID
	IdempotencyKey string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// SupportTicketEvent is one append-only history entry per ticket.
type SupportTicketEvent struct {
	ID        uuid.UUID
	TenantID  uuid.UUID
	TicketID  uuid.UUID
	Kind      string
	Body      string
	FromState string
	ToState   string
	ActorID   *uuid.UUID
	CreatedAt time.Time
}

// NormalizeTicket validates a create-ticket payload.
func NormalizeTicket(subject, body string) error {
	if strings.TrimSpace(subject) == "" {
		return errValidation("subject is required")
	}
	if utf8.RuneCountInString(subject) > 160 {
		return errValidation("subject must be 160 characters or fewer")
	}
	return NormalizeTicketMessage(body)
}

// NormalizeTicketMessage validates a reply or internal note.
func NormalizeTicketMessage(body string) error {
	if strings.TrimSpace(body) == "" {
		return errValidation("body is required")
	}
	if utf8.RuneCountInString(body) > 5000 {
		return errValidation("body must be 5000 characters or fewer")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Platform support case queue (PL-07)
// ---------------------------------------------------------------------------

// Support case severities are platform triage metadata on a tenant ticket.
const (
	SeverityLow    = "low"
	SeverityNormal = "normal"
	SeverityHigh   = "high"
)

// DefaultSeverity is what a new ticket carries until an operator triages it.
const DefaultSeverity = SeverityNormal

// ValidSeverity reports whether a severity value is supported.
func ValidSeverity(severity string) bool {
	switch severity {
	case SeverityLow, SeverityNormal, SeverityHigh:
		return true
	default:
		return false
	}
}

// Platform case statuses. A closed tenant ticket reads as resolved in the
// console; the tenant-facing state is never rewritten by the projection.
const (
	CaseStatusOpen     = "open"
	CaseStatusPending  = "pending"
	CaseStatusResolved = "resolved"
)

// PlatformCaseStatus maps a tenant ticket state to the console status.
func PlatformCaseStatus(state string) string {
	switch state {
	case TicketStateOpen:
		return CaseStatusOpen
	case TicketStatePending:
		return CaseStatusPending
	case TicketStateClosed:
		return CaseStatusResolved
	default:
		return CaseStatusOpen
	}
}

// SupportCase is the platform-console projection of one tenant support ticket.
// It carries case metadata only: the tenant name/slug for context, the triage
// severity, the assignee display name and timestamps. Tenant messages, learner
// rows, media and AI content are never part of this projection.
type SupportCase struct {
	TicketID     uuid.UUID
	TenantID     uuid.UUID
	TenantName   string
	TenantSlug   string
	Subject      string
	Severity     string
	State        string
	AssigneeID   *uuid.UUID
	AssigneeName string
	OpenedAt     time.Time
	UpdatedAt    time.Time
}

// Status is the console status derived from the tenant ticket state.
func (c SupportCase) Status() string { return PlatformCaseStatus(c.State) }

// PlatformAuditEntry is one append-only platform audit row as read by the
// console. Actor is a display label resolved from the actor user; it never
// carries credentials or tenant content.
type PlatformAuditEntry struct {
	ID       uuid.UUID
	Actor    string
	Action   string
	Target   string
	Reason   string
	TenantID *uuid.UUID
	At       time.Time
}

// ---------------------------------------------------------------------------
// Security incidents (platform-scoped)
// ---------------------------------------------------------------------------

// Incident states and severities.
const (
	IncidentStateOpen      = "open"
	IncidentStateContained = "contained"
	IncidentStateResolved  = "resolved"
)

const (
	IncidentSeverityLow      = "low"
	IncidentSeverityMedium   = "medium"
	IncidentSeverityHigh     = "high"
	IncidentSeverityCritical = "critical"
)

// ValidIncidentSeverity reports whether the severity is supported.
func ValidIncidentSeverity(severity string) bool {
	switch severity {
	case IncidentSeverityLow, IncidentSeverityMedium, IncidentSeverityHigh, IncidentSeverityCritical:
		return true
	default:
		return false
	}
}

var incidentTransitions = map[string][]string{
	IncidentStateOpen:      {IncidentStateContained},
	IncidentStateContained: {IncidentStateResolved},
	IncidentStateResolved:  {},
}

// TransitionIncident rejects an illegal incident state change.
func TransitionIncident(from, to string) error {
	for _, next := range incidentTransitions[from] {
		if next == to {
			return nil
		}
	}
	return errValidation("incident cannot move from " + from + " to " + to)
}

// SecurityIncident is a platform-scoped incident. Break-glass and support
// access are recorded on the row with reason plus actor; tenants never write
// this table.
type SecurityIncident struct {
	ID           uuid.UUID
	TenantID     *uuid.UUID
	Title        string
	Severity     string
	State        string
	Summary      string
	AccessReason string
	AccessBy     *uuid.UUID
	AccessedAt   *time.Time
	CreatedBy    *uuid.UUID
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// NormalizeIncident validates a create-incident payload.
func NormalizeIncident(title, severity, summary string) error {
	if strings.TrimSpace(title) == "" {
		return errValidation("title is required")
	}
	if utf8.RuneCountInString(title) > 200 {
		return errValidation("title must be 200 characters or fewer")
	}
	if !ValidIncidentSeverity(strings.TrimSpace(severity)) {
		return errValidation("severity must be low, medium, high or critical")
	}
	if utf8.RuneCountInString(summary) > 5000 {
		return errValidation("summary must be 5000 characters or fewer")
	}
	return nil
}

// NormalizeAccessReason validates the break-glass/support access record.
func NormalizeAccessReason(reason string) error {
	if strings.TrimSpace(reason) == "" {
		return errValidation("access reason is required")
	}
	if utf8.RuneCountInString(reason) > 1000 {
		return errValidation("access reason must be 1000 characters or fewer")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Retention policies
// ---------------------------------------------------------------------------

// Retention categories owned by the privacy module.
const (
	RetentionAIChat         = "ai_chat"
	RetentionRecording      = "recording"
	RetentionExportArtifact = "export_artifact"
	RetentionAudit          = "audit"
)

// DefaultRetentionDays is the provisional retention ceiling per category,
// derived from BR-B07/A07/M05. G1/G4 have not approved final values, so a
// tenant may only narrow (reduce) these values, never widen them.
var DefaultRetentionDays = map[string]int{
	RetentionAIChat:         90,
	RetentionRecording:      180,
	RetentionExportArtifact: 30,
	RetentionAudit:          365,
}

// ValidRetentionCategory reports whether the category is supported.
func ValidRetentionCategory(category string) bool {
	_, ok := DefaultRetentionDays[category]
	return ok
}

// NarrowRetention rejects a widening update. A tenant may only shorten the
// effective retention while G1 has not decided final policy.
func NarrowRetention(category string, effectiveDays, proposedDays int) error {
	def, ok := DefaultRetentionDays[category]
	if !ok {
		return errValidation("unknown retention category")
	}
	if proposedDays <= 0 {
		return errValidation("retention days must be positive")
	}
	if proposedDays > effectiveDays {
		return errValidation("retention may only be narrowed while final policy is undecided")
	}
	if effectiveDays > def {
		return errValidation("stored retention exceeds the provisional ceiling")
	}
	return nil
}

// RetentionPolicy is one tenant override. Absence of a row means the domain
// default applies.
type RetentionPolicy struct {
	TenantID      uuid.UUID
	DataCategory  string
	RetentionDays int
	UpdatedBy     *uuid.UUID
	UpdatedAt     time.Time
}

// ---------------------------------------------------------------------------
// Role policy
// ---------------------------------------------------------------------------

// CanManagePrivacy gates request execution, legal holds and retention edits.
func CanManagePrivacy(role string) bool {
	return role == "owner" || role == "admin"
}

// CanModerateAbuse gates abuse triage and decisions.
func CanModerateAbuse(role string) bool {
	switch role {
	case "owner", "admin", "moderator":
		return true
	default:
		return false
	}
}

// CanCloseSupport gates ticket closure and staff replies.
func CanCloseSupport(role string) bool {
	return role == "owner" || role == "admin"
}

// CanReadRetention gates retention reads (managers plus finance).
func CanReadRetention(role string) bool {
	switch role {
	case "owner", "admin", "finance":
		return true
	default:
		return false
	}
}

type validationError string

func (e validationError) Error() string { return string(e) }

func errValidation(msg string) error { return validationError(msg) }

// ValidationMessage returns the message when err is a validation error.
func ValidationMessage(err error) (bool, string) {
	if v, ok := err.(validationError); ok {
		return true, string(v)
	}
	return false, ""
}
