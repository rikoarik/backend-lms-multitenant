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
	FindByTenantAndUserForUpdate(ctx context.Context, tenantID, userID uuid.UUID) (*tenancyDomain.Membership, error)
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

// WhiteLabelRepo stores the tenant's white-label *request*. Build artifacts and
// store submissions belong to the platform pipeline and are not modelled here.
type WhiteLabelRepo interface {
	FindLatestByTenant(ctx context.Context, tenantID uuid.UUID) (*tenancyDomain.WhiteLabelRequest, error)
	Create(ctx context.Context, req *tenancyDomain.WhiteLabelRequest) error
}

type BranchRepo interface {
	FindByTenantAndCode(ctx context.Context, tenantID uuid.UUID, code string) (*orgDomain.Branch, error)
	// FindByTenantAndID resolves one branch inside the tenant, never across it.
	FindByTenantAndID(ctx context.Context, tenantID, id uuid.UUID) (*orgDomain.Branch, error)
	ListByTenant(ctx context.Context, tenantID uuid.UUID) ([]orgDomain.Branch, error)
	Create(ctx context.Context, b *orgDomain.Branch) error
}

// OnboardingRepo persists assisted-onboarding cases and their case-scoped
// event log. Both tables are platform-scoped; a tenant role can never read them.
type OnboardingRepo interface {
	Create(ctx context.Context, c *tenancyDomain.OnboardingCase) error
	FindByRef(ctx context.Context, caseRef string) (*tenancyDomain.OnboardingCase, error)
	FindOpenByTarget(ctx context.Context, targetTenantSlug string) (*tenancyDomain.OnboardingCase, error)
	List(ctx context.Context, limit int) ([]*tenancyDomain.OnboardingCase, error)
	AppendEvent(ctx context.Context, e *tenancyDomain.OnboardingEvent) error
	ListEvents(ctx context.Context, caseID uuid.UUID) ([]tenancyDomain.OnboardingEvent, error)
}

// OutboxPublisher writes a versioned event inside the caller's transaction.
type OutboxPublisher interface {
	PublishTenantProvisioned(ctx context.Context, tenantID uuid.UUID, slug string, actorRef, correlationID string) error
	PublishMemberInvited(ctx context.Context, tenantID uuid.UUID, invitationID uuid.UUID, email string, actorRef, correlationID string) error
	PublishMemberJoined(ctx context.Context, tenantID, userID uuid.UUID, actorRef, correlationID string) error
}

// MembershipBranchRepo persists verified membership-to-branch grants.
type MembershipBranchRepo interface {
	Grant(ctx context.Context, tenantID, membershipID, branchID, actorUserID uuid.UUID, at time.Time) error
	Revoke(ctx context.Context, tenantID, membershipID, branchID, actorUserID uuid.UUID, at time.Time) error
	GrantsForTenant(ctx context.Context, tenantID uuid.UUID) ([]tenancyDomain.BranchGrant, error)
	ListForMembership(ctx context.Context, tenantID, membershipID uuid.UUID) ([]tenancyDomain.BranchScope, error)
}

// Repos is the unit-of-work scoped repository set.
type Repos interface {
	Tenants() TenantRepo
	Memberships() MembershipRepo
	Invitations() InvitationRepo
	Branches() BranchRepo
	MembershipBranches() MembershipBranchRepo
	Onboarding() OnboardingRepo
	WhiteLabel() WhiteLabelRepo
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
