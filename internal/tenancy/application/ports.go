package application

import (
	"context"

	tenancyDomain "github.com/dexotic/dexotic-lms/internal/tenancy/domain"
	"github.com/google/uuid"
)

type Provisioner interface {
	WithinTransaction(ctx context.Context, fn func(ProvisioningTransaction) error) error
}

type ProvisioningTransaction interface {
	VerifyOwner(ctx context.Context, userID uuid.UUID, email string) error
	ClaimRequest(ctx context.Context, actorID uuid.UUID, keyHash, requestHash string) (*ProvisionReceipt, error)
	CompleteRequest(ctx context.Context, actorID uuid.UUID, keyHash string, tenant *tenancyDomain.Tenant) error
	CreateTenant(ctx context.Context, tenant *tenancyDomain.Tenant, actorID uuid.UUID, ownerEmail, keyHash string) error
	SetTenantScope(ctx context.Context, tenantID uuid.UUID) error
	CreateMembership(ctx context.Context, owner *tenancyDomain.Membership) error
	InitializeOrganization(ctx context.Context, tenant *tenancyDomain.Tenant, owner *tenancyDomain.Membership, branchName string) error
	AppendProvisioned(ctx context.Context, tenant *tenancyDomain.Tenant, actorRef, correlationID string) error
}

// InitialPlanSelector resolves the initial plan from an authoritative policy.
type InitialPlanSelector interface {
	InitialPlan(ctx context.Context, preset tenancyDomain.Preset) (string, error)
}

// TenantRepo port.
type TenantRepo interface {
	SlugExists(ctx context.Context, slug string) (bool, error)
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
}

type InvitationRepo interface {
	FindByTokenHash(ctx context.Context, hash string) (*tenancyDomain.Invitation, error)
	FindByID(ctx context.Context, id uuid.UUID) (*tenancyDomain.Invitation, error)
	Create(ctx context.Context, inv *tenancyDomain.Invitation) error
	MarkAccepted(ctx context.Context, id uuid.UUID, at interface{}) error
}

// Outbox port — application uses it to emit versioned events inside the same Tx path where possible.
// Skeleton version accepts direct publish; real infrastructure uses tx+outbox.
type OutboxPublisher interface {
	PublishTenantProvisioned(ctx context.Context, tenantID uuid.UUID, slug string, actorRef, correlationID string) error
	PublishMemberInvited(ctx context.Context, tenantID uuid.UUID, invitationID uuid.UUID, email string, actorRef, correlationID string) error
	PublishMemberJoined(ctx context.Context, tenantID, userID uuid.UUID, actorRef, correlationID string) error
}
