package application

import (
	"context"

	"github.com/google/uuid"
	identityDomain "github.com/dexotic/dexotic-lms/internal/identity/domain"
)

// UserRepo port used by application (no concrete import).
type UserRepo interface {
	FindByID(ctx context.Context, id uuid.UUID) (*identityDomain.User, error)
	FindByEmail(ctx context.Context, email string) (*identityDomain.User, error)
	Create(ctx context.Context, u *identityDomain.User) error
	Update(ctx context.Context, u *identityDomain.User) error
}

type SessionRepo interface {
	Create(ctx context.Context, s *identityDomain.Session) error
	FindByID(ctx context.Context, id uuid.UUID) (*identityDomain.Session, error)
	Revoke(ctx context.Context, id uuid.UUID) error
}

// UserService application service — thin orchestration, domain invariants in domain package.
