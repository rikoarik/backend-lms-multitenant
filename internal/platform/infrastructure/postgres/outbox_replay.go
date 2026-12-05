package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dexotic/dexotic-lms/internal/identity/application/sessionctx"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
)

type ReplayProofRecorder struct{ pool *pgxpool.Pool }

func NewReplayProofRecorder(pool *pgxpool.Pool) *ReplayProofRecorder {
	return &ReplayProofRecorder{pool: pool}
}
func (r *ReplayProofRecorder) Record(ctx context.Context, actorID, eventID uuid.UUID, proofHash string, expiresAt time.Time) error {
	digest, ok := sessionctx.Digest(ctx)
	if !ok {
		return apperror.New(apperror.CodeDenied, "verified session required")
	}
	if r.pool == nil {
		return apperror.New(apperror.CodeUnavailable, "replay authorization unavailable")
	}
	var recorded bool
	if err := r.pool.QueryRow(ctx, "SELECT public.record_outbox_replay_proof($1,$2,$3,$4,$5)", actorID, eventID, digest, proofHash, expiresAt).Scan(&recorded); err != nil {
		return err
	}
	if !recorded {
		return apperror.New(apperror.CodeDenied, "event replay unavailable")
	}
	return nil
}

type ReplayStore struct{ pool *pgxpool.Pool }

func NewReplayStore(pool *pgxpool.Pool) *ReplayStore { return &ReplayStore{pool: pool} }
func (s *ReplayStore) Replay(ctx context.Context, actorID, eventID uuid.UUID, proof, reason, correlationID string) (bool, error) {
	digest, ok := sessionctx.Digest(ctx)
	if !ok {
		return false, apperror.New(apperror.CodeDenied, "verified session required")
	}
	if s.pool == nil {
		return false, apperror.New(apperror.CodeUnavailable, "event replay unavailable")
	}
	proofDigest := sha256.Sum256([]byte(proof))
	var replayed bool
	err := s.pool.QueryRow(ctx, "SELECT public.replay_dead_outbox_event($1,$2,$3,$4,$5,$6)", actorID, eventID, digest, hex.EncodeToString(proofDigest[:]), reason, correlationID).Scan(&replayed)
	return replayed, err
}
