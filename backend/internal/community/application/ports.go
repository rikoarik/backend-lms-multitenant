package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/community/domain"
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

// ModuleGate checks the community entitlement.
type ModuleGate interface {
	CommunityEnabled(ctx context.Context, actorID, tenantID uuid.UUID) (bool, error)
}

// RepoFactory binds repositories to a scoped executor.
type RepoFactory interface {
	For(exec db.Executor) Repos
}

// Repos groups the community repositories.
type Repos interface {
	Settings() SettingsRepo
	Groups() GroupRepo
	Posts() PostRepo
	Events() EventRepo
	Moderation() ModerationRepo
	Consents() ConsentRepo
}

// SettingsRepo persists the tenant community configuration.
type SettingsRepo interface {
	Get(ctx context.Context, tenantID uuid.UUID) (domain.Settings, error)
	Upsert(ctx context.Context, s *domain.Settings) error
}

// GroupRepo persists groups and their memberships.
type GroupRepo interface {
	List(ctx context.Context, tenantID uuid.UUID) ([]domain.Group, error)
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Group, error)
	Create(ctx context.Context, g *domain.Group) error
	Transition(ctx context.Context, tenantID, id uuid.UUID, from, to string, at time.Time) error
	Membership(ctx context.Context, tenantID, groupID, userID uuid.UUID) (*domain.Member, error)
	AddMember(ctx context.Context, tenantID, groupID, userID uuid.UUID, role, state string, at time.Time) error
	SetMemberState(ctx context.Context, tenantID, groupID, userID uuid.UUID, state string, at time.Time) error
	ListMembers(ctx context.Context, tenantID, groupID uuid.UUID) ([]domain.Member, error)
}

// PostRepo persists feed posts.
type PostRepo interface {
	List(ctx context.Context, tenantID, groupID uuid.UUID, limit int) ([]domain.Post, error)
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Post, error)
	Create(ctx context.Context, p *domain.Post) error
	SetState(ctx context.Context, tenantID, id uuid.UUID, state, reason string, at time.Time) error
	CountByAuthorSince(ctx context.Context, tenantID, authorID uuid.UUID, since time.Time) (int, error)
}

// EventRepo persists group events and RSVPs.
type EventRepo interface {
	List(ctx context.Context, tenantID, groupID uuid.UUID) ([]domain.Event, error)
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Event, error)
	Create(ctx context.Context, e *domain.Event) error
	SetState(ctx context.Context, tenantID, id uuid.UUID, state string, at time.Time) error
	RSVP(ctx context.Context, tenantID, eventID, userID uuid.UUID, state string, at time.Time) error
	ListRSVPs(ctx context.Context, tenantID, eventID uuid.UUID) (map[uuid.UUID]string, error)
}

// ModerationRepo persists reports and moderation actions.
type ModerationRepo interface {
	CreateReport(ctx context.Context, r *domain.Report) error
	GetReport(ctx context.Context, tenantID, id uuid.UUID) (*domain.Report, error)
	ListReports(ctx context.Context, tenantID uuid.UUID, state string) ([]domain.Report, error)
	ResolveReport(ctx context.Context, tenantID, id uuid.UUID, state, action, note string, actorID uuid.UUID, at time.Time) error
	CreateAction(ctx context.Context, a *domain.Action) error
	ListActions(ctx context.Context, tenantID, targetID uuid.UUID) ([]domain.Action, error)
}

// ConsentRepo persists guardian consent records.
type ConsentRepo interface {
	Latest(ctx context.Context, tenantID, userID uuid.UUID, policy string) (*domain.Consent, error)
	Create(ctx context.Context, c *domain.Consent) error
}

// ---------------------------------------------------------------------------
// Inputs and read models
// ---------------------------------------------------------------------------

// SettingsInput updates the tenant community configuration.
type SettingsInput struct {
	LeaderboardOptInEnabled bool
	RequireGuardianConsent  bool
	MaxPostLength           int
	PostsPerHour            int
}

// GroupInput creates a group.
type GroupInput struct {
	Name        string
	Description string
	JoinPolicy  string
	Visibility  string
}

// PostInput creates a post or reply.
type PostInput struct {
	GroupID  uuid.UUID
	ParentID *uuid.UUID
	Body     string
}

// EventInput creates an event.
type EventInput struct {
	GroupID     uuid.UUID
	Title       string
	Description string
	StartsAt    time.Time
	EndsAt      time.Time
	Location    string
}

// ReportInput files a moderation report.
type ReportInput struct {
	TargetType string
	TargetID   uuid.UUID
	ReasonCode string
	Note       string
}

// ModerationInput applies a moderation action. GroupID is required when the
// target is a member, because membership is group-scoped.
type ModerationInput struct {
	ReportID   *uuid.UUID
	TargetType string
	TargetID   uuid.UUID
	GroupID    *uuid.UUID
	Action     string
	Reason     string
}

// ConsentInput records a guardian decision.
type ConsentInput struct {
	UserID  uuid.UUID
	Granted bool
	Note    string
}

// Overview is the community workspace read model. MyMembership is nil when the
// caller has not joined.
type Overview struct {
	Settings     domain.Settings
	Groups       []domain.Group
	Events       []domain.Event
	MyMembership map[uuid.UUID]domain.Member
	Consent      *domain.Consent
}
