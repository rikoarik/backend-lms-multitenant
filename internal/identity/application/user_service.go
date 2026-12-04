package application

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	identityDomain "github.com/dexotic/dexotic-lms/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
)

type Clock interface {
	Now() time.Time
}

// UserService implements register/auth.
type UserService struct {
	userRepo    UserRepo
	sessionRepo SessionRepo
	clock       Clock
}

func NewUserService(userRepo UserRepo, sessionRepo SessionRepo, clock Clock) *UserService {
	return &UserService{userRepo: userRepo, sessionRepo: sessionRepo, clock: clock}
}

type RegisterInput struct {
	Email       string
	DisplayName string
	Password    string
}

type RegisterOutput struct {
	User *identityDomain.User
}

// Register creates a user with verified domain invariants.
func (s *UserService) Register(ctx context.Context, in RegisterInput) (*RegisterOutput, error) {
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if err := identityDomain.ValidateEmail(email); err != nil {
		return nil, err
	}
	if err := identityDomain.ValidateDisplayName(in.DisplayName); err != nil {
		return nil, err
	}
	if err := identityDomain.ValidatePassword(in.Password); err != nil {
		return nil, err
	}

	// uniqueness check via repo
	existing, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil {
		appErr, ok := apperror.As(err)
		if !ok || appErr.Code != apperror.CodeNotFound {
			return nil, err
		}
	} else if existing != nil {
		return nil, apperror.New(apperror.CodeConflict, "email already in use")
	}

	hash, err := identityDomain.HashPassword(in.Password)
	if err != nil {
		return nil, err
	}
	now := s.clock.Now()
	u := &identityDomain.User{
		ID:            uuid.New(),
		Email:         email,
		EmailVerified: false,
		DisplayName:   strings.TrimSpace(in.DisplayName),
		PasswordHash:  hash,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := s.userRepo.Create(ctx, u); err != nil {
		return nil, err
	}
	return &RegisterOutput{User: u}, nil
}

type AuthenticateInput struct {
	Email    string
	Password string
}

type AuthenticateOutput struct {
	User *identityDomain.User
}

func (s *UserService) Authenticate(ctx context.Context, in AuthenticateInput) (*AuthenticateOutput, error) {
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if err := identityDomain.ValidateEmail(email); err != nil {
		return nil, err
	}
	u, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil {
		appErr, ok := apperror.As(err)
		if !ok || appErr.Code != apperror.CodeNotFound {
			return nil, err
		}
	}
	if u == nil {
		return nil, apperror.New(apperror.CodeValidation, "invalid credentials")
	}
	if u.DeletedAt != nil {
		return nil, apperror.New(apperror.CodeValidation, "invalid credentials")
	}
	if err := identityDomain.ComparePassword(u.PasswordHash, in.Password); err != nil {
		return nil, err
	}
	return &AuthenticateOutput{User: u}, nil
}
