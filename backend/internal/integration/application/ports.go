package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/integration/domain"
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
type WorkspaceAccessor interface {
	WorkspaceAccess(ctx context.Context, actor authn.Actor, slug string) (WorkspaceAccess, error)
}

// Clock supplies the current time for deterministic tests.
type Clock interface{ Now() time.Time }

// Transactor runs fn inside a tenant-scoped transaction.
type Transactor interface {
	Do(ctx context.Context, scope db.Scope, fn func(db.Executor) error) error
}

// ModuleGate checks the existing entitlement. Integration has no separate
// platform module key in this release; it operates on workspaces that already
// carry the base entitlement, resolved by the lead adapter. A nil gate fails
// closed.
type ModuleGate interface {
	Enabled(ctx context.Context, actorID, tenantID uuid.UUID) (bool, error)
}

// CSVImportSink applies one validated CSV row to the owning module (learning,
// assessment or identity via the lead adapter). Integration never writes
// another module's tables directly.
type CSVImportSink interface {
	ApplyRow(ctx context.Context, tenantID uuid.UUID, entity string, row map[string]string) error
}

// NotificationSink enqueues one automation notification through the existing
// notification mechanism (engagement). Integration never sends mail or push
// directly.
type NotificationSink interface {
	Notify(ctx context.Context, tenantID uuid.UUID, template, eventID, recipient string) error
}

// RecipientResolver estimates automation recipients. Implemented by the lead
// adapter; a nil resolver fails closed.
type RecipientResolver interface {
	RecipientCount(ctx context.Context, tenantID uuid.UUID, template string, filter map[string]string) (int, error)
}

// RepoFactory binds repositories to a scoped executor.
type RepoFactory interface {
	For(exec db.Executor) Repos
}

// Repos groups the integration repositories.
type Repos interface {
	Credentials() CredentialRepo
	Webhooks() WebhookRepo
	CSV() CSVRepo
	Automations() AutomationRepo
}

// CredentialRepo persists scoped credentials (hash only).
type CredentialRepo interface {
	Insert(ctx context.Context, c *domain.ServiceCredential) error
	FindByIdempotency(ctx context.Context, tenantID uuid.UUID, key string) (*domain.ServiceCredential, error)
	List(ctx context.Context, tenantID uuid.UUID) ([]domain.ServiceCredential, error)
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.ServiceCredential, error)
	Revoke(ctx context.Context, tenantID, id uuid.UUID, at time.Time) error
}

// WebhookRepo persists endpoints and append-only deliveries.
type WebhookRepo interface {
	InsertEndpoint(ctx context.Context, e *domain.WebhookEndpoint) error
	FindEndpointByIdempotency(ctx context.Context, tenantID uuid.UUID, key string) (*domain.WebhookEndpoint, error)
	ListEndpoints(ctx context.Context, tenantID uuid.UUID) ([]domain.WebhookEndpoint, error)
	GetEndpoint(ctx context.Context, tenantID, id uuid.UUID) (*domain.WebhookEndpoint, error)
	UpdateEndpoint(ctx context.Context, e *domain.WebhookEndpoint) error
	InsertDelivery(ctx context.Context, d *domain.WebhookDelivery) (inserted bool, err error)
	ListDeliveries(ctx context.Context, tenantID uuid.UUID, endpointID *uuid.UUID, limit int) ([]domain.WebhookDelivery, error)
	GetDelivery(ctx context.Context, tenantID, id uuid.UUID) (*domain.WebhookDelivery, error)
	UpdateDelivery(ctx context.Context, d *domain.WebhookDelivery) error
}

// CSVRepo persists jobs and per-row results.
type CSVRepo interface {
	InsertJob(ctx context.Context, j *domain.CSVJob) error
	FindJobByIdempotency(ctx context.Context, tenantID uuid.UUID, key string) (*domain.CSVJob, error)
	GetJob(ctx context.Context, tenantID, id uuid.UUID) (*domain.CSVJob, error)
	UpdateJob(ctx context.Context, j *domain.CSVJob) error
	ListJobs(ctx context.Context, tenantID uuid.UUID, limit int) ([]domain.CSVJob, error)
	ReplaceRows(ctx context.Context, tenantID, jobID uuid.UUID, rows []domain.CSVJobRow) error
	ListRows(ctx context.Context, tenantID, jobID uuid.UUID) ([]domain.CSVJobRow, error)
	UpdateRow(ctx context.Context, row *domain.CSVJobRow) error
}

// AutomationRepo persists rules and append-only runs.
type AutomationRepo interface {
	InsertRule(ctx context.Context, r *domain.AutomationRule) error
	FindRuleByIdempotency(ctx context.Context, tenantID uuid.UUID, key string) (*domain.AutomationRule, error)
	ListRules(ctx context.Context, tenantID uuid.UUID) ([]domain.AutomationRule, error)
	GetRule(ctx context.Context, tenantID, id uuid.UUID) (*domain.AutomationRule, error)
	UpdateRule(ctx context.Context, r *domain.AutomationRule) error
	InsertRun(ctx context.Context, run *domain.AutomationRun) (inserted bool, err error)
	FindRun(ctx context.Context, tenantID, ruleID uuid.UUID, eventID string) (*domain.AutomationRun, error)
	ListRuns(ctx context.Context, tenantID, ruleID uuid.UUID, limit int) ([]domain.AutomationRun, error)
}

// ---------------------------------------------------------------------------
// Use-case inputs and read models.
// ---------------------------------------------------------------------------

// CredentialInput creates a scoped credential. The secret is generated
// server-side and returned once; only its hash persists.
type CredentialInput struct {
	Name           string
	Scopes         []string
	IdempotencyKey string
}

// CredentialResult carries the plaintext secret exactly once.
type CredentialResult struct {
	Credential domain.ServiceCredential
	Secret     string
}

// EndpointInput creates or updates a webhook endpoint.
type EndpointInput struct {
	Name           string
	URL            string
	Events         []string
	Status         string
	IdempotencyKey string
}

// DeliveryInput enqueues one delivery for an explicit event.
type DeliveryInput struct {
	EndpointID uuid.UUID
	EventID    string
	EventType  string
	Payload    []byte
}

// AttemptInput records a worker delivery attempt.
type AttemptInput struct {
	Success bool
	Error   string
}

// CSVJobInput creates an import/export job.
type CSVJobInput struct {
	Kind           string
	Entity         string
	Mapping        map[string]string
	IdempotencyKey string
}

// RuleInput creates or updates an automation rule.
type RuleInput struct {
	Template       string
	Name           string
	TriggerEvent   string
	Filter         map[string]string
	Action         string
	Enabled        bool
	RespectOptOut  bool
	IdempotencyKey string
}

// RunInput records one automation execution for an event.
type RunInput struct {
	EventID   string
	Recipient string
	OptedOut  bool
}

// RulePreview estimates recipients before the rule is enabled.
type RulePreview struct {
	Template         string
	TriggerEvent     string
	EstimatedCount   int
	Resolved         bool
	Note             string
}

// RunResult reports a recorded automation run.
type RunResult struct {
	Run       domain.AutomationRun
	Duplicate bool
}
