package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	orgDomain "github.com/dexotic/dexotic-lms/internal/organization/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
	tenancyDomain "github.com/dexotic/dexotic-lms/internal/tenancy/domain"
)

// TenantRepo port.
type TenantRepo interface {
	FindByID(ctx context.Context, id uuid.UUID) (*tenancyDomain.Tenant, error)
	FindBySlug(ctx context.Context, slug string) (*tenancyDomain.Tenant, error)
	Create(ctx context.Context, t *tenancyDomain.Tenant) error
	Update(ctx context.Context, t *tenancyDomain.Tenant) error
}

type MembershipRepo interface {
	FindByID(ctx context.Context, id uuid.UUID) (*tenancyDomain.Membership, error)
	FindByTenantAndUser(ctx context.Context, tenantID, userID uuid.UUID) (*tenancyDomain.Membership, error)
	Create(ctx context.Context, m *tenancyDomain.Membership) error
	ListByUser(ctx context.Context, userID uuid.UUID) ([]tenancyDomain.Membership, error)
	ListByTenant(ctx context.Context, tenantID uuid.UUID) ([]tenancyDomain.Member, error)
}

type InvitationRepo interface {
	FindByTokenHash(ctx context.Context, hash string) (*tenancyDomain.Invitation, error)
	FindByID(ctx context.Context, id uuid.UUID) (*tenancyDomain.Invitation, error)
	ListByTenant(ctx context.Context, tenantID uuid.UUID) ([]tenancyDomain.Invitation, error)
	// ListByEmail returns invitations addressed to one verified email. RLS
	// scopes the query to the actor's email; no tenant scope is required.
	ListByEmail(ctx context.Context, email string) ([]tenancyDomain.Invitation, error)
	Create(ctx context.Context, inv *tenancyDomain.Invitation) error
	MarkAccepted(ctx context.Context, id uuid.UUID, at time.Time) error
	MarkDeclined(ctx context.Context, id uuid.UUID, at time.Time) error
}

type BranchRepo interface {
	FindByTenantAndCode(ctx context.Context, tenantID uuid.UUID, code string) (*orgDomain.Branch, error)
	ListByTenant(ctx context.Context, tenantID uuid.UUID) ([]orgDomain.Branch, error)
	Create(ctx context.Context, b *orgDomain.Branch) error
}

// OutboxPublisher writes a versioned event inside the caller's transaction.
type OutboxPublisher interface {
	PublishTenantProvisioned(ctx context.Context, tenantID uuid.UUID, slug string, actorRef, correlationID string) error
	PublishMemberInvited(ctx context.Context, tenantID uuid.UUID, invitationID uuid.UUID, email string, actorRef, correlationID string) error
	PublishMemberJoined(ctx context.Context, tenantID, userID uuid.UUID, actorRef, correlationID string) error
}

// Repos is the unit-of-work scoped repository set.
type Repos interface {
	Tenants() TenantRepo
	Memberships() MembershipRepo
	Invitations() InvitationRepo
	Branches() BranchRepo
	Outbox() OutboxPublisher
}

// RepoFactory binds repository implementations to an executor.
type RepoFactory interface {
	For(exec db.Executor) Repos
}

// Transactor runs fn in a transaction carrying the verified scope.
type Transactor interface {
	Do(ctx context.Context, scope db.Scope, fn func(db.Executor) error) error
}

// Clock is an injectable time source.
type Clock interface {
	Now() time.Time
}
