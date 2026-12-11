package application

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// VerificationTTL is provisional pending the identity policy review.
const VerificationTTL = 24 * time.Hour

type VerificationToken struct {
	ID, UserID  uuid.UUID
	Email, Hash string
	ExpiresAt   time.Time
	UsedAt      *time.Time
}

// VerificationStore methods run on the supplied transaction. Issuance must
// atomically insert the hash, encrypted delivery job, rate record and audit.
type VerificationStore interface {
	Issue(ctx context.Context, exec db.Executor, token VerificationToken, raw string, now time.Time) error
	FindByHash(ctx context.Context, exec db.Executor, hash string) (*VerificationToken, error)
	LockByID(ctx context.Context, exec db.Executor, id uuid.UUID) (*VerificationToken, error)
	Confirm(ctx context.Context, exec db.Executor, token VerificationToken, now time.Time) error
}

type VerificationService struct {
	Repos RepoFactory
	Tx    Transactor
	Store VerificationStore
	Clock Clock
}

// Request has the same result for unknown, verified and eligible accounts.
// Rate limits are applied by the store transaction, not process memory.
func (s *VerificationService) Request(ctx context.Context, email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if domain.ValidateEmail(email) != nil {
		return nil
	}
	raw, hash, err := domain.NewSessionToken()
	if err != nil {
		return apperror.New(apperror.CodeInternal, "failed to create verification token")
	}
	return s.Tx.Do(ctx, db.Scope{Platform: true}, func(exec db.Executor) error {
		u, err := s.Repos.For(exec).Users().LockByEmail(ctx, email)
		if err != nil {
			if ae, ok := apperror.As(err); ok && ae.Code == apperror.CodeNotFound {
				return nil
			}
			return err
		}
		if u == nil {
			return apperror.New(apperror.CodeInternal, "user lookup returned no result")
		}
		if u.DeletedAt != nil || u.EmailVerified {
			return nil
		}
		now := s.Clock.Now()
		return s.Store.Issue(ctx, exec, VerificationToken{ID: uuid.New(), UserID: u.ID, Email: u.Email, Hash: hash, ExpiresAt: now.Add(VerificationTTL)}, raw, now)
	})
}

func (s *VerificationService) Confirm(ctx context.Context, raw string) error {
	hash := domain.HashToken(raw)
	invalid := func() error { return apperror.New(apperror.CodeValidation, "invalid or expired verification token") }
	return s.Tx.Do(ctx, db.Scope{Platform: true}, func(exec db.Executor) error {
		token, err := s.Store.FindByHash(ctx, exec, hash)
		if err != nil {
			if ae, ok := apperror.As(err); ok && ae.Code == apperror.CodeNotFound {
				return invalid()
			}
			return err
		}
		if token == nil {
			return invalid()
		}
		u, err := s.Repos.For(exec).Users().LockByID(ctx, token.UserID)
		if err != nil {
			if ae, ok := apperror.As(err); ok && ae.Code == apperror.CodeNotFound {
				return invalid()
			}
			return err
		}
		if u == nil || u.DeletedAt != nil || u.EmailVerified {
			return invalid()
		}
		token, err = s.Store.LockByID(ctx, exec, token.ID)
		if err != nil {
			if ae, ok := apperror.As(err); ok && ae.Code == apperror.CodeNotFound {
				return invalid()
			}
			return err
		}
		now := s.Clock.Now()
		if token == nil || token.UserID != u.ID || token.Hash != hash || token.Email != u.Email || token.UsedAt != nil || !now.Before(token.ExpiresAt) {
			return invalid()
		}
		return s.Store.Confirm(ctx, exec, *token, now)
	})
}
