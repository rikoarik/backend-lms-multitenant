package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
)

type EmailVerificationStore struct{ pool *pgxpool.Pool }

func NewEmailVerificationStore(pool *pgxpool.Pool) *EmailVerificationStore {
	return &EmailVerificationStore{pool: pool}
}

func (s *EmailVerificationStore) ConfirmEmail(ctx context.Context, userID uuid.UUID, email, receiptHash string) (bool, error) {
	if s.pool == nil {
		return false, apperror.New(apperror.CodeUnavailable, "email verification unavailable")
	}
	var confirmed bool
	err := s.pool.QueryRow(ctx, "SELECT public.confirm_verified_email($1,$2,$3)", userID, email, receiptHash).Scan(&confirmed)
	return confirmed, err
}
