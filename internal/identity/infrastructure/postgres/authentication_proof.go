package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
)

type AuthenticationProofStore struct{ pool *pgxpool.Pool }

func NewAuthenticationProofStore(pool *pgxpool.Pool) *AuthenticationProofStore {
	return &AuthenticationProofStore{pool: pool}
}

func (s *AuthenticationProofStore) RecordProof(ctx context.Context, userID uuid.UUID, proofHash string, expiresAt time.Time) error {
	var recorded bool
	if err := s.pool.QueryRow(ctx, "SELECT public.record_authentication_proof($1,$2,$3)", userID, proofHash, expiresAt).Scan(&recorded); err != nil {
		return err
	}
	if !recorded {
		return apperror.New(apperror.CodeDenied, "verified identity required")
	}
	return nil
}
