package application

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
)

// AuthenticationVerifier is implemented by a trusted identity adapter that
// validates the completed authentication and any required MFA.
type AuthenticationVerifier interface {
	VerifyAuthentication(ctx context.Context, evidence []byte) (uuid.UUID, error)
}

type AuthenticationProofStore interface {
	RecordProof(ctx context.Context, userID uuid.UUID, proofHash string, expiresAt time.Time) error
}

type AuthenticationProofService struct {
	verifier AuthenticationVerifier
	store    AuthenticationProofStore
	clock    Clock
	lifetime time.Duration
}

func NewAuthenticationProofService(verifier AuthenticationVerifier, store AuthenticationProofStore, clock Clock, lifetime time.Duration) (*AuthenticationProofService, error) {
	if verifier == nil || store == nil || clock == nil || lifetime <= 0 {
		return nil, apperror.New(apperror.CodeUnavailable, "authentication configuration unavailable")
	}
	return &AuthenticationProofService{verifier: verifier, store: store, clock: clock, lifetime: lifetime}, nil
}

// Complete produces a short-lived proof only after the trusted adapter verifies
// the evidence. The client receives the raw proof while storage gets its hash.
func (s *AuthenticationProofService) Complete(ctx context.Context, evidence []byte) (uuid.UUID, string, error) {
	if len(evidence) == 0 {
		return uuid.Nil, "", apperror.New(apperror.CodeDenied, "authentication evidence required")
	}
	userID, err := s.verifier.VerifyAuthentication(ctx, evidence)
	if err != nil {
		return uuid.Nil, "", err
	}
	if userID == uuid.Nil {
		return uuid.Nil, "", apperror.New(apperror.CodeDenied, "verified identity required")
	}
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return uuid.Nil, "", err
	}
	proof := base64.RawURLEncoding.EncodeToString(random)
	if err := s.store.RecordProof(ctx, userID, sessionHash(proof), s.clock.Now().UTC().Add(s.lifetime)); err != nil {
		return uuid.Nil, "", err
	}
	return userID, proof, nil
}
