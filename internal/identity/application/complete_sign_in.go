package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
)

type CompletedAuthentication interface {
	Complete(ctx context.Context, evidence []byte) (uuid.UUID, string, error)
}

type ProofSessionIssuer interface {
	IssueFromProof(ctx context.Context, userID uuid.UUID, proof string) (string, error)
}

// SignInCompletion exchanges completed authentication evidence for a session.
// The verifier must enforce the approved identity and MFA policy. The returned
// credential is secret and must only be delivered by an approved transport.
type SignInCompletion struct {
	proofs   CompletedAuthentication
	sessions ProofSessionIssuer
}

func NewSignInCompletion(proofs CompletedAuthentication, sessions ProofSessionIssuer) *SignInCompletion {
	return &SignInCompletion{proofs: proofs, sessions: sessions}
}

func (s *SignInCompletion) Complete(ctx context.Context, evidence []byte) (string, error) {
	if s.proofs == nil || s.sessions == nil {
		return "", apperror.New(apperror.CodeUnavailable, "sign-in unavailable")
	}
	if len(evidence) == 0 {
		return "", apperror.New(apperror.CodeDenied, "authentication evidence required")
	}
	userID, proof, err := s.proofs.Complete(ctx, evidence)
	if err != nil {
		return "", err
	}
	if userID == uuid.Nil || proof == "" {
		return "", apperror.New(apperror.CodeDenied, "completed authentication required")
	}
	return s.sessions.IssueFromProof(ctx, userID, proof)
}
