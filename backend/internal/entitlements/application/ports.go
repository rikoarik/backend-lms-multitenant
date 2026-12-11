package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	entDomain "github.com/dexotic/dexotic-lms/backend/internal/entitlements/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// ModuleRepo owns module definitions and their dependency edges.
type ModuleRepo interface {
	List(ctx context.Context) ([]entDomain.Module, error)
	Get(ctx context.Context, key string) (*entDomain.Module, error)
	Upsert(ctx context.Context, m entDomain.Module) error
	SetDependencies(ctx context.Context, key string, deps []string) error
	// TenantUsage reports which tenants currently receive each module through a
	// plan or an explicit activation. It is a scoped read projection, not a
	// cross-module write.
	TenantUsage(ctx context.Context) (map[string][]TenantRef, error)
}

// PlanRepo owns plan-version snapshots and their child rows.
type PlanRepo interface {
	List(ctx context.Context) ([]entDomain.PlanVersion, error)
	Get(ctx context.Context, id uuid.UUID) (*entDomain.PlanVersion, error)
	Create(ctx context.Context, p *entDomain.PlanVersion) error
	ReplaceDraft(ctx context.Context, p *entDomain.PlanVersion) error
	Publish(ctx context.Context, id uuid.UUID, at time.Time) error
	MaxVersion(ctx context.Context, planKey string) (int, error)
	// CountPublishedUsing reports whether a module is frozen into a published
	// snapshot. A referenced module may only change its display copy.
	CountPublishedUsing(ctx context.Context, moduleKey string) (int, error)
}

// AuditRepo writes the shared platform audit trail. Only explicit platform
// use cases call it; tenant administrators record through ChangeRepo instead.
type AuditRepo interface {
	Append(ctx context.Context, actorID uuid.UUID, action, targetType, targetID string, tenantID *uuid.UUID, reason, correlationID string) error
}

type SubscriptionRepo interface {
	LockAssignment(ctx context.Context, tenantID uuid.UUID) error
	GetByTenant(ctx context.Context, tenantID uuid.UUID) (*entDomain.Subscription, error)
	Upsert(ctx context.Context, s *entDomain.Subscription) error
}

type TenantModuleRepo interface {
	ListForTenant(ctx context.Context, tenantID uuid.UUID) ([]entDomain.TenantModule, error)
	GetForTenant(ctx context.Context, tenantID uuid.UUID, key string) (*entDomain.TenantModule, error)
	Upsert(ctx context.Context, m *entDomain.TenantModule) error
}

type BrandingRepo interface {
	Get(ctx context.Context, tenantID uuid.UUID) (*entDomain.Branding, error)
	Upsert(ctx context.Context, b *entDomain.Branding) error
}

type DomainRepo interface {
	ListForTenant(ctx context.Context, tenantID uuid.UUID) ([]entDomain.CustomDomain, error)
	GetForTenant(ctx context.Context, tenantID, id uuid.UUID) (*entDomain.CustomDomain, error)
	FindByHost(ctx context.Context, host string) (*entDomain.CustomDomain, error)
	Create(ctx context.Context, d *entDomain.CustomDomain) error
	UpdateVerification(ctx context.Context, d *entDomain.CustomDomain) error
	DeleteForTenant(ctx context.Context, tenantID, id uuid.UUID) error
}

type ChangeRepo interface {
	Append(ctx context.Context, c *entDomain.TenantChange) error
	ListForTenant(ctx context.Context, tenantID uuid.UUID, limit int) ([]entDomain.TenantChange, error)
}

// TenantDirectory is a read-only projection needed to name a tenant and to
// report module usage to the platform console. It never writes tenant rows.
type TenantDirectory interface {
	Name(ctx context.Context, tenantID uuid.UUID) (string, error)
	List(ctx context.Context) ([]TenantRef, error)
}

// Resolver performs the DNS TXT lookup for a custom-domain challenge.
type Resolver interface {
	LookupTXT(ctx context.Context, name string) ([]string, error)
}

// OutboxPublisher writes versioned events inside the caller's transaction.
type OutboxPublisher interface {
	PublishModuleChanged(ctx context.Context, tenantID uuid.UUID, moduleKey, action, actorRef, correlationID string) error
	PublishSubscriptionAssigned(ctx context.Context, tenantID, planVersionID uuid.UUID, status, actorRef, correlationID string) error
	PublishBrandingUpdated(ctx context.Context, tenantID uuid.UUID, actorRef, correlationID string) error
	PublishDomainChanged(ctx context.Context, tenantID, domainID uuid.UUID, host, action, actorRef, correlationID string) error
}

type Repos interface {
	Modules() ModuleRepo
	Plans() PlanRepo
	Subscriptions() SubscriptionRepo
	TenantModules() TenantModuleRepo
	Branding() BrandingRepo
	Domains() DomainRepo
	Changes() ChangeRepo
	Tenants() TenantDirectory
	Outbox() OutboxPublisher
	Audit() AuditRepo
}

// RepoFactory binds repositories to a scoped executor.
type RepoFactory interface {
	For(exec db.Executor) Repos
}

type Transactor interface {
	Do(ctx context.Context, scope db.Scope, fn func(db.Executor) error) error
}

type Clock interface {
	Now() time.Time
}

// TenantRef is the safe tenant projection used by the platform console.
type TenantRef struct {
	ID   uuid.UUID
	Name string
	Slug string
}

// WorkspaceAccess is the verified tenant+membership answer for a slug. It is
// produced by the tenancy module; entitlements never trusts a client role.
type WorkspaceAccess struct {
	TenantID   uuid.UUID
	TenantSlug string
	TenantName string
	Role       string
}

// WorkspaceAccessor resolves a tenant slug to the caller's active membership.
// The adapter lives in the composition root so this module keeps no compile
// dependency on tenancy internals.
type WorkspaceAccessor interface {
	WorkspaceAccess(ctx context.Context, actor authn.Actor, slug string) (WorkspaceAccess, error)
}
