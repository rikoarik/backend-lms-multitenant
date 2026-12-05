package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/tenantctx"
)

// ReplayAccessPolicy must verify platform permission, resource scope and any
// required MFA/re-authentication. It is not implemented by this package.
type ReplayAccessPolicy interface {
	CheckReplay(ctx context.Context, actorID, eventID uuid.UUID) error
}
type ReplayProofRecorder interface {
	Record(ctx context.Context, actorID, eventID uuid.UUID, proofHash string, expiresAt time.Time) error
}
type ReplayAuthorizer interface {
	Authorize(ctx context.Context, actorID, eventID uuid.UUID) (string, error)
}
type ReplayStore interface {
	Replay(ctx context.Context, actorID, eventID uuid.UUID, proof, reason, correlationID string) (bool, error)
}
type Clock interface{ Now() time.Time }

type ReplayAuthorization struct {
	policy   ReplayAccessPolicy
	recorder ReplayProofRecorder
	clock    Clock
	lifetime time.Duration
}

func NewReplayAuthorization(policy ReplayAccessPolicy, recorder ReplayProofRecorder, clock Clock, lifetime time.Duration) (*ReplayAuthorization, error) {
	if policy == nil || recorder == nil || clock == nil || lifetime <= 0 || lifetime > time.Hour {
		return nil, apperror.New(apperror.CodeUnavailable, "replay authorization unavailable")
	}
	return &ReplayAuthorization{policy: policy, recorder: recorder, clock: clock, lifetime: lifetime}, nil
}

// Authorize creates a short-lived, session-bound proof after the policy check.
// The proof is internal credential material and must not be logged or returned.
func (a *ReplayAuthorization) Authorize(ctx context.Context, actorID, eventID uuid.UUID) (string, error) {
	scope, ok := tenantctx.FromContext(ctx)
	if !ok || actorID == uuid.Nil || eventID == uuid.Nil || scope.ActorUserID != actorID {
		return "", apperror.New(apperror.CodeDenied, "authenticated operator required")
	}
	if err := a.policy.CheckReplay(ctx, actorID, eventID); err != nil {
		return "", err
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", apperror.New(apperror.CodeUnavailable, "replay authorization unavailable")
	}
	proof := base64.RawURLEncoding.EncodeToString(raw)
	digest := sha256.Sum256([]byte(proof))
	if err := a.recorder.Record(ctx, actorID, eventID, hex.EncodeToString(digest[:]), a.clock.Now().UTC().Add(a.lifetime)); err != nil {
		return "", err
	}
	return proof, nil
}

type OutboxReplayService struct {
	authorizer ReplayAuthorizer
	store      ReplayStore
}

func NewOutboxReplayService(authorizer ReplayAuthorizer, store ReplayStore) *OutboxReplayService {
	return &OutboxReplayService{authorizer: authorizer, store: store}
}

func (s *OutboxReplayService) Replay(ctx context.Context, eventID uuid.UUID, reason string) error {
	scope, ok := tenantctx.FromContext(ctx)
	if !ok || scope.ActorUserID == uuid.Nil || eventID == uuid.Nil {
		return apperror.New(apperror.CodeDenied, "authenticated operator required")
	}
	reason = strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(reason); n == 0 || n > 500 || len(scope.CorrelationID) == 0 || len(scope.CorrelationID) > 128 {
		return apperror.New(apperror.CodeValidation, "reason and correlation required")
	}
	if s.authorizer == nil || s.store == nil {
		return apperror.New(apperror.CodeUnavailable, "event replay unavailable")
	}
	proof, err := s.authorizer.Authorize(ctx, scope.ActorUserID, eventID)
	if err != nil {
		return err
	}
	if proof == "" {
		return apperror.New(apperror.CodeDenied, "replay authorization required")
	}
	ok, err = s.store.Replay(ctx, scope.ActorUserID, eventID, proof, reason, scope.CorrelationID)
	if err != nil {
		return err
	}
	if !ok {
		return apperror.New(apperror.CodeDenied, "event replay unavailable")
	}
	return nil
}
