package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	identityDomain "github.com/dexotic/dexotic-lms/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
)

// UserRepo port used by application (no concrete import).
type UserRepo interface {
	FindByID(ctx context.Context, id uuid.UUID) (*identityDomain.User, error)
	FindByEmail(ctx context.Context, email string) (*identityDomain.User, error)
	// LockByID and LockByEmail hold the user row lock until transaction end.
	LockByID(ctx context.Context, id uuid.UUID) (*identityDomain.User, error)
	LockByEmail(ctx context.Context, email string) (*identityDomain.User, error)
	Create(ctx context.Context, u *identityDomain.User) error
	SetPassword(ctx context.Context, id uuid.UUID, hash string, at time.Time) error
	// SetMFAEnabled flips the MFA requirement only. Profile updates must not
	// silently change an authentication factor.
	SetMFAEnabled(ctx context.Context, id uuid.UUID, enabled bool, at time.Time) error
}

// SessionRepo port.
type SessionRepo interface {
	Create(ctx context.Context, s *identityDomain.Session) error
	FindByID(ctx context.Context, id uuid.UUID) (*identityDomain.Session, error)
	FindByTokenHash(ctx context.Context, hash string) (*identityDomain.Session, error)
	// ListByUser returns every session ever issued to the user, newest first.
	// Liveness (revoked/expired) is decided by the caller with one clock.
	ListByUser(ctx context.Context, userID uuid.UUID) ([]*identityDomain.Session, error)
	Revoke(ctx context.Context, id uuid.UUID, at time.Time) error
	RevokeByUser(ctx context.Context, userID uuid.UUID, at time.Time) error
	Touch(ctx context.Context, id uuid.UUID, at time.Time) error
	UpdateWorkspace(ctx context.Context, id uuid.UUID, tenantID *uuid.UUID, branchID, mode string) error
}

// PreferenceRepo port. An absent row means "provisional defaults", which the
// application resolves; Get returns a not_found typed error in that case.
type PreferenceRepo interface {
	Get(ctx context.Context, userID uuid.UUID) (*identityDomain.Preferences, error)
	Upsert(ctx context.Context, p *identityDomain.Preferences) error
}

// DeletionRequestRepo port.
type DeletionRequestRepo interface {
	Create(ctx context.Context, r *identityDomain.DeletionRequest) error
	LatestByUser(ctx context.Context, userID uuid.UUID) (*identityDomain.DeletionRequest, error)
}

// PasswordResetRepo port.
type PasswordResetRepo interface {
	Create(ctx context.Context, p *identityDomain.PasswordReset) error
	FindByTokenHash(ctx context.Context, hash string) (*identityDomain.PasswordReset, error)
	// LockByID holds the token row lock until the transaction ends.
	LockByID(ctx context.Context, id uuid.UUID) (*identityDomain.PasswordReset, error)
	// Claim marks an unexpired, unused token as used within the current transaction.
	Claim(ctx context.Context, id uuid.UUID, at time.Time) (bool, error)
	InvalidateOutstanding(ctx context.Context, userID uuid.UUID, at time.Time) error
}

// Repos is the unit-of-work scoped repository set.
type Repos interface {
	Users() UserRepo
	Sessions() SessionRepo
	PasswordResets() PasswordResetRepo
	Preferences() PreferenceRepo
	DeletionRequests() DeletionRequestRepo
}

// RepoFactory binds repository implementations to an executor.
type RepoFactory interface {
	For(exec db.Executor) Repos
}

// Transactor runs fn in a transaction carrying the verified scope.
type Transactor interface {
	Do(ctx context.Context, scope db.Scope, fn func(db.Executor) error) error
}

// TenantAccess is implemented by the tenancy module so identity can verify a
// membership before persisting tenant-scoped session state.
type TenantAccess interface {
	ActorCanAccessTenant(ctx context.Context, actorID, tenantID uuid.UUID) error
	ActorCanAccessBranch(ctx context.Context, actorID, tenantID uuid.UUID, branchID string) error
}

// Clock is an injectable time source.
type Clock interface {
	Now() time.Time
}
