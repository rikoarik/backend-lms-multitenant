package application

import (
	"context"
	"time"

	identityDomain "github.com/dexotic/dexotic-lms/internal/identity/domain"
	"github.com/google/uuid"
)

// UserRepo port used by application (no concrete import).
type UserRepo interface {
	FindByID(ctx context.Context, id uuid.UUID) (*identityDomain.User, error)
	FindByEmail(ctx context.Context, email string) (*identityDomain.User, error)
	Create(ctx context.Context, u *identityDomain.User) error
	Update(ctx context.Context, u *identityDomain.User) error
}

type SessionRepo interface {
	CreateAuthorized(ctx context.Context, s *identityDomain.Session, proofHash string) error
	FindByID(ctx context.Context, id uuid.UUID) (*identityDomain.Session, error)
	ResolveActiveUser(ctx context.Context, hash string, at time.Time) (uuid.UUID, error)
	RevokeOwned(ctx context.Context, userID uuid.UUID, hash string, at time.Time) error
}

// UserService application service — thin orchestration, domain invariants in domain package.
