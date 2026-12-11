package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/platformconsole/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// BuildRepo persists the white-label build queue. Rows are platform-only under
// RLS and never carry a binary or credential.
type BuildRepo interface {
	Create(ctx context.Context, b *domain.WhiteLabelBuild) error
	Get(ctx context.Context, id uuid.UUID) (*domain.BuildView, error)
	List(ctx context.Context) ([]domain.BuildView, error)
	// HasOpenRequest reports whether an in-flight request already exists for the
	// tenant, package label and platform.
	HasOpenRequest(ctx context.Context, tenantID uuid.UUID, packageName, platform string) (bool, error)
}

// AuditRepo appends the shared platform audit trail inside the same transaction
// as the build row.
type AuditRepo interface {
	Append(ctx context.Context, actorID uuid.UUID, action, targetType, targetID string, tenantID *uuid.UUID, reason, correlationID string) error
}

// Repos is the scoped repository set.
type Repos interface {
	Builds() BuildRepo
	Audit() AuditRepo
}

// RepoFactory binds repositories to a scoped executor.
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

// TenantRef is the safe tenant projection needed to label a build row.
type TenantRef struct {
	ID   uuid.UUID
	Name string
	Slug string
}

// TenantDirectory resolves a tenant id to its safe reference. The adapter lives
// in the composition root so this module keeps no dependency on tenancy
// internals.
type TenantDirectory interface {
	Lookup(ctx context.Context, id uuid.UUID) (TenantRef, error)
}

// RequestBuildInput is one queue request.
type RequestBuildInput struct {
	TenantID    uuid.UUID
	PackageName string
	Platform    string
	Reason      string
}
