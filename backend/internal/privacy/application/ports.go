package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/privacy/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// WorkspaceAccess is the verified tenant membership resolved from a slug.
type WorkspaceAccess struct {
	TenantID   uuid.UUID
	TenantSlug string
	TenantName string
	Preset     string
	Lifecycle  string
	Role       string
}

// WorkspaceAccessor resolves tenant membership; implemented by tenancy.
// The lead wires the adapter in apps/api/main.go.
type WorkspaceAccessor interface {
	WorkspaceAccess(ctx context.Context, actor authn.Actor, slug string) (WorkspaceAccess, error)
}

// Clock supplies the current time for deterministic tests.
type Clock interface{ Now() time.Time }

// Transactor runs fn inside a tenant- or platform-scoped transaction.
type Transactor interface {
	Do(ctx context.Context, scope db.Scope, fn func(db.Executor) error) error
}

// MembershipVerifier reports whether the subject holds an active membership
// in the tenant. Implemented by the tenancy adapter (lead-owned); a nil or
// failing verifier fails closed so delete execution never crosses tenants
// (BR-T08).
type MembershipVerifier interface {
	ActiveMember(ctx context.Context, tenantID, userID uuid.UUID) (bool, error)
}

// ExportJobSink enqueues the async export job through the existing export
// mechanism. The privacy module never writes report_exports or other modules'
// tables directly. The provisional stub returns a deterministic reference and
// a real adapter fails closed until G1.
type ExportJobSink interface {
	EnqueueExport(ctx context.Context, tenantID, requestID uuid.UUID, kind string) (jobRef string, err error)
}

// Anonymizer removes or masks PII for delete execution. The deterministic
// stub marks the record without touching payment or entitlement history
// (BR-T07); a real adapter must keep excluding billing tables.
type Anonymizer interface {
	AnonymizeUser(ctx context.Context, tenantID, userID uuid.UUID) error
}

// RepoFactory binds repositories to a scoped executor.
type RepoFactory interface {
	For(exec db.Executor) Repos
}

// Repos groups the privacy repositories.
type Repos interface {
	Requests() RequestRepo
	Holds() HoldRepo
	Tickets() TicketRepo
	Abuse() AbuseRepo
	Incidents() IncidentRepo
	Retention() RetentionRepo
	Audit() AuditRepo
}

// RequestRepo persists data-subject requests and their append-only history.
type RequestRepo interface {
	Create(ctx context.Context, r *domain.PrivacyRequest) error
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.PrivacyRequest, error)
	FindByIdempotency(ctx context.Context, tenantID uuid.UUID, key string) (*domain.PrivacyRequest, error)
	List(ctx context.Context, tenantID uuid.UUID, state string, mine *uuid.UUID, limit int) ([]domain.PrivacyRequest, error)
	SetState(ctx context.Context, tenantID, id uuid.UUID, from, to string, at time.Time) error
	MarkVerified(ctx context.Context, tenantID, id, by uuid.UUID, at time.Time) error
	MarkExecuted(ctx context.Context, tenantID, id uuid.UUID, jobRef string, at time.Time) error
	AppendEvent(ctx context.Context, e *domain.PrivacyRequestEvent) error
	ListEvents(ctx context.Context, tenantID, requestID uuid.UUID) ([]domain.PrivacyRequestEvent, error)
}

// HoldRepo persists legal holds. Revocation keeps the row with a reason.
type HoldRepo interface {
	Create(ctx context.Context, h *domain.LegalHold) error
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.LegalHold, error)
	List(ctx context.Context, tenantID uuid.UUID) ([]domain.LegalHold, error)
	ListActive(ctx context.Context, tenantID uuid.UUID) ([]domain.LegalHold, error)
	Revoke(ctx context.Context, tenantID, id, by uuid.UUID, reason string, at time.Time) error
}

// TicketRepo persists support tickets and their append-only history.
type TicketRepo interface {
	Create(ctx context.Context, t *domain.SupportTicket) error
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.SupportTicket, error)
	FindByIdempotency(ctx context.Context, tenantID uuid.UUID, key string) (*domain.SupportTicket, error)
	List(ctx context.Context, tenantID uuid.UUID, state string, mine *uuid.UUID, limit int) ([]domain.SupportTicket, error)
	SetState(ctx context.Context, tenantID, id uuid.UUID, from, to string, at time.Time) error
	AppendEvent(ctx context.Context, e *domain.SupportTicketEvent) error
	ListEvents(ctx context.Context, tenantID, ticketID uuid.UUID) ([]domain.SupportTicketEvent, error)

	// The platform console reads the same tickets in a platform-scope
	// transaction. Both methods return case metadata only and never tenant
	// message bodies.
	ListPlatform(ctx context.Context, state, severity string, limit int) ([]domain.SupportCase, error)
	GetPlatform(ctx context.Context, id uuid.UUID) (*domain.SupportCase, error)
	// LatestInternalNote returns the newest support-authored note, used as the
	// console's case summary. A platform read policy restricts this table to
	// kind = 'internal_note'.
	LatestInternalNote(ctx context.Context, ticketID uuid.UUID) (string, error)
}

// AbuseRepo persists cross-module abuse reports with per-reporter dedupe.
type AbuseRepo interface {
	Create(ctx context.Context, r *domain.AbuseReport) error
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.AbuseReport, error)
	List(ctx context.Context, tenantID uuid.UUID, state string, reporter *uuid.UUID, limit int) ([]domain.AbuseReport, error)
	SetState(ctx context.Context, tenantID, id uuid.UUID, from, to, actionNote string, at time.Time) error
	Appeal(ctx context.Context, tenantID, id, by uuid.UUID, reason string, at time.Time) error
}

// IncidentRepo persists platform-scoped security incidents.
type IncidentRepo interface {
	Create(ctx context.Context, inc *domain.SecurityIncident) error
	Get(ctx context.Context, id uuid.UUID) (*domain.SecurityIncident, error)
	List(ctx context.Context, tenantID *uuid.UUID, state string, limit int) ([]domain.SecurityIncident, error)
	SetState(ctx context.Context, id uuid.UUID, from, to string, at time.Time) error
	RecordAccess(ctx context.Context, id, by uuid.UUID, reason string, at time.Time) error
}

// RetentionRepo persists per-tenant retention overrides.
type RetentionRepo interface {
	Get(ctx context.Context, tenantID uuid.UUID, category string) (*domain.RetentionPolicy, error)
	List(ctx context.Context, tenantID uuid.UUID) ([]domain.RetentionPolicy, error)
	Upsert(ctx context.Context, p *domain.RetentionPolicy) error
}

// AuditRepo reads the shared append-only platform audit trail for the console.
// The privacy module never edits or deletes an audit row.
type AuditRepo interface {
	ListRecent(ctx context.Context, limit int) ([]domain.PlatformAuditEntry, error)
}

// ---------------------------------------------------------------------------
// Inputs
// ---------------------------------------------------------------------------

// CreateRequestInput creates a data-subject request for a subject user.
type CreateRequestInput struct {
	Kind           string
	SubjectUserID  uuid.UUID
	IdempotencyKey string
	Note           string
}

// VerifyInput drives one step of the verification workflow.
type VerifyInput struct {
	Decision         string
	Method           string
	GuardianEvidence string
	Reason           string
}

// CreateHoldInput places a legal hold.
type CreateHoldInput struct {
	Scope         string
	SubjectUserID *uuid.UUID
	Reason        string
}

// CreateTicketInput opens a support ticket.
type CreateTicketInput struct {
	Subject        string
	Body           string
	IdempotencyKey string
}

// ReplyInput appends a reply or internal note to a ticket.
type ReplyInput struct {
	Body     string
	Internal bool
}

// CreateAbuseInput files an abuse report against a post, member or event.
type CreateAbuseInput struct {
	TargetType string
	TargetID   uuid.UUID
	ReasonCode string
	Note       string
}

// TriageInput moves an abuse report along its state graph.
type TriageInput struct {
	To         string
	ActionNote string
}

// CreateIncidentInput opens a platform security incident.
type CreateIncidentInput struct {
	TenantID *uuid.UUID
	Title    string
	Severity string
	Summary  string
}
