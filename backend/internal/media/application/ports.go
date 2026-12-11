package application

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/media/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// ErrQuarantined means the scanner rejected the object.
var ErrQuarantined = errors.New("media quarantined")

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

type AssetRepo interface {
	LockUploadReservations(ctx context.Context, tenantID uuid.UUID) error
	Create(ctx context.Context, a *domain.Asset) error
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Asset, error)
	ListForTenant(ctx context.Context, tenantID uuid.UUID) ([]domain.Asset, error)
	ListByIDs(ctx context.Context, tenantID uuid.UUID, ids []uuid.UUID) ([]domain.Asset, error)
	Update(ctx context.Context, a *domain.Asset) error
	SumBytes(ctx context.Context, tenantID uuid.UUID) (int64, error)
}

type UploadRepo interface {
	Create(ctx context.Context, s *domain.UploadSession) error
	LockByHash(ctx context.Context, hash string) (*domain.UploadSession, error)
	Consume(ctx context.Context, id uuid.UUID, at time.Time) error
}

type VariantRepo interface {
	Insert(ctx context.Context, v *domain.Variant) error
	ListForAsset(ctx context.Context, tenantID, assetID uuid.UUID) ([]domain.Variant, error)
}

type JobRepo interface {
	Enqueue(ctx context.Context, j *domain.Job) error
	ClaimNext(ctx context.Context) (*domain.Job, error)
	Complete(ctx context.Context, id uuid.UUID) error
	Fail(ctx context.Context, id uuid.UUID, message string, retryAt time.Time, terminal bool) error
}

type TokenRepo interface {
	Create(ctx context.Context, t *domain.PlaybackToken) error
	GetByHash(ctx context.Context, hash string) (*domain.PlaybackToken, error)
}

type EmbedRepo interface {
	List(ctx context.Context, tenantID uuid.UUID) ([]domain.EmbedHost, error)
	Add(ctx context.Context, h *domain.EmbedHost) error
	Remove(ctx context.Context, tenantID uuid.UUID, host string) error
}

type Repos interface {
	Assets() AssetRepo
	Uploads() UploadRepo
	Variants() VariantRepo
	Jobs() JobRepo
	Tokens() TokenRepo
	Embed() EmbedRepo
}

type RepoFactory interface{ For(exec db.Executor) Repos }

type Transactor interface {
	Do(ctx context.Context, scope db.Scope, fn func(db.Executor) error) error
}

type Clock interface{ Now() time.Time }

// Storage is the provider-neutral object store. Materialize/WorkDir expose a
// filesystem path to the local processor; a remote adapter downloads to temp.
type Storage interface {
	Put(ctx context.Context, key string, r io.Reader, maxBytes int64) (int64, error)
	Read(ctx context.Context, key string) (io.ReadCloser, error)
	Materialize(ctx context.Context, key string) (string, func(), error)
	WorkDir(ctx context.Context, prefix string) (string, func(), error)
	// Promote moves every file produced in a work directory under the asset's
	// storage prefix and returns the relative names that were published.
	Promote(ctx context.Context, workDir, prefix string) ([]string, error)
	Delete(ctx context.Context, key string) error
}

// Scanner validates an object before transcoding. ErrQuarantined quarantines;
// any other error is retryable/failed.
type Scanner interface {
	Scan(ctx context.Context, path, declaredMime string) error
}

// Transcoder derives HLS/thumbnail files. File paths are relative to outDir.
type Transcoder interface {
	Process(ctx context.Context, source, outDir string, kind domain.Kind) ([]domain.VariantSpec, error)
}

// Quota returns nil only when the plan has no published storage limit.
type Quota interface {
	StorageLimitBytes(ctx context.Context, actorID, tenantID uuid.UUID) (*int64, error)
}
