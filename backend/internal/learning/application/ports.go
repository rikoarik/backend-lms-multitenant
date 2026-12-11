package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/learning/domain"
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

// CourseRepo persists courses and their mutable draft structure.
type CourseRepo interface {
	Create(ctx context.Context, c *domain.Course) error
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Course, error)
	GetForUpdate(ctx context.Context, tenantID, id uuid.UUID) (*domain.Course, error)
	List(ctx context.Context, tenantID uuid.UUID, branchID *uuid.UUID) ([]domain.Course, error)
	Update(ctx context.Context, c *domain.Course) error
	UpdateMetadata(ctx context.Context, tenantID, courseID uuid.UUID, title, objective string, at time.Time) error
	ReplaceDraft(ctx context.Context, tenantID, courseID uuid.UUID, sections []domain.Section) error
	SetCurrentVersion(ctx context.Context, tenantID, courseID, versionID uuid.UUID, at time.Time) error
	Archive(ctx context.Context, tenantID, courseID uuid.UUID, at time.Time) error
}

// VersionRepo persists immutable published snapshots.
type VersionRepo interface {
	Create(ctx context.Context, v *domain.Version) error
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Version, error)
	ListForCourse(ctx context.Context, tenantID, courseID uuid.UUID) ([]domain.Version, error)
	MaxVersion(ctx context.Context, tenantID, courseID uuid.UUID) (int, error)
	SupersedeOthers(ctx context.Context, tenantID, courseID, keepID uuid.UUID) error
}

// OfferingRepo persists scheduled deliveries.
type OfferingRepo interface {
	Create(ctx context.Context, o *domain.Offering) error
	Update(ctx context.Context, o *domain.Offering) error
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Offering, error)
	GetForUpdate(ctx context.Context, tenantID, id uuid.UUID) (*domain.Offering, error)
	List(ctx context.Context, tenantID uuid.UUID, courseID *uuid.UUID) ([]domain.Offering, error)
	ListForLearner(ctx context.Context, tenantID, learnerUserID uuid.UUID) ([]domain.Offering, error)
}

// EnrollmentRepo persists invitations, waitlist entries and enrollments.
type EnrollmentRepo interface {
	Create(ctx context.Context, e *domain.Enrollment) error
	Update(ctx context.Context, e *domain.Enrollment) error
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Enrollment, error)
	GetByOfferingEmail(ctx context.Context, tenantID, offeringID uuid.UUID, email string) (*domain.Enrollment, error)
	GetByOfferingLearner(ctx context.Context, tenantID, offeringID, learnerUserID uuid.UUID) (*domain.Enrollment, error)
	ListForOffering(ctx context.Context, tenantID, offeringID uuid.UUID) ([]domain.Enrollment, error)
	ListForLearner(ctx context.Context, tenantID, learnerUserID uuid.UUID) ([]domain.Enrollment, error)
	CountByState(ctx context.Context, tenantID, offeringID uuid.UUID, state domain.EnrollmentState) (int, error)
	MaxWaitlistPosition(ctx context.Context, tenantID, offeringID uuid.UUID) (int, error)
}

// ProgressRepo persists learner lesson state.
type ProgressRepo interface {
	Upsert(ctx context.Context, p *domain.ProgressRecord) error
	Get(ctx context.Context, tenantID, enrollmentID, lessonID uuid.UUID) (*domain.ProgressRecord, error)
	ListForEnrollment(ctx context.Context, tenantID, enrollmentID uuid.UUID) ([]domain.ProgressRecord, error)
}

// PaidIdentityDirectory resolves a verified identity using the caller's scoped
// transaction, without opening another transaction or assuming webhook identity.
type PaidIdentityDirectory interface {
	VerifiedEmail(ctx context.Context, exec db.Executor, tenantID, userID uuid.UUID) (string, error)
}

// UserRef is the minimal learner/author identity the learning module needs.
type UserRef struct {
	ID          uuid.UUID
	Email       string
	DisplayName string
}

// UserDirectory resolves identities across the module boundary.
type UserDirectory interface {
	LookupByEmail(ctx context.Context, tenantID uuid.UUID, email string) (*UserRef, error)
	LookupByID(ctx context.Context, tenantID, id uuid.UUID) (*UserRef, error)
	// LookupByIDs resolves many identities in one round trip. Read paths use
	// it after their own transaction closes so a request never holds one
	// connection while waiting for another.
	LookupByIDs(ctx context.Context, tenantID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]UserRef, error)
}

// ModuleGate answers whether the tenant's effective entitlements include the
// learning module. It is the entitlement step of the authorization chain.
type ModuleGate interface {
	LearningEnabled(ctx context.Context, actorID, tenantID uuid.UUID) (bool, error)
}

// MediaStatus is the readiness the player shows for a media block.
type MediaStatus struct {
	State    string
	Captions bool
}

// MediaReadiness resolves media states for lesson blocks without reading the
// media module's tables directly.
type MediaReadiness interface {
	Statuses(ctx context.Context, actorID, tenantID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]MediaStatus, error)
	// EmbedAllowed reports whether an embed host is in the tenant allowlist.
	EmbedAllowed(ctx context.Context, actorID, tenantID uuid.UUID, host string) (bool, error)
}

// Repos groups the module repositories bound to one executor.
type Repos interface {
	Courses() CourseRepo
	Versions() VersionRepo
	Offerings() OfferingRepo
	Enrollments() EnrollmentRepo
	Progress() ProgressRepo
}

// RepoFactory binds repositories to a scoped executor.
type RepoFactory interface{ For(exec db.Executor) Repos }
