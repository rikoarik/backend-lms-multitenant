package postgres

import (
	"context"
	"time"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/jackc/pgx/v5/pgxpool"
)

type EmailChallengeStore struct{ issuer, consumer *pgxpool.Pool }

func NewEmailChallengeStore(issuer, consumer *pgxpool.Pool) *EmailChallengeStore {
	return &EmailChallengeStore{issuer: issuer, consumer: consumer}
}

func (s *EmailChallengeStore) Issue(ctx context.Context, email, hash string, expires time.Time) (bool, error) {
	if s.issuer == nil {
		return false, apperror.New(apperror.CodeUnavailable, "email verification unavailable")
	}
	var created bool
	err := s.issuer.QueryRow(ctx, "SELECT public.issue_email_challenge($1,$2,$3)", email, hash, expires).Scan(&created)
	return created, err
}
func (s *EmailChallengeStore) Consume(ctx context.Context, hash string) (bool, error) {
	if s.consumer == nil {
		return false, apperror.New(apperror.CodeUnavailable, "email verification unavailable")
	}
	var confirmed bool
	err := s.consumer.QueryRow(ctx, "SELECT public.consume_email_challenge($1)", hash).Scan(&confirmed)
	return confirmed, err
}
