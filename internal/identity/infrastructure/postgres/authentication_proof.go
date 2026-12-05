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

func (s *AuthenticationProofStore) RecordProof(ctx context.Context, userID uuid.UUID, version int64, proofHash string, expiresAt time.Time) error {
	var recorded bool
	if err := s.pool.QueryRow(ctx, "SELECT public.record_authentication_proof($1,$2,$3,$4)", userID, version, proofHash, expiresAt).Scan(&recorded); err != nil {
		return err
	}
	if !recorded {
		return apperror.New(apperror.CodeDenied, "verified identity required")
	}
	return nil
}

// AuthenticationVersion reads only active, verified identities for a trusted
// verifier. The verifier must bind it to the snapshot used for authentication.
func (s *AuthenticationProofStore) AuthenticationVersion(ctx context.Context, userID uuid.UUID) (int64, error) {
	var version *int64
	if err := s.pool.QueryRow(ctx, "SELECT public.read_authentication_version($1)", userID).Scan(&version); err != nil {
		return 0, err
	}
	if version == nil {
		return 0, apperror.New(apperror.CodeDenied, "verified identity required")
	}
	return *version, nil
}
