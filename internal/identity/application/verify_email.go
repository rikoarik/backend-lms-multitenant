package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
)

// VerifiedEmail is returned only by a trusted adapter after it validates the
// evidence, intended audience, expiration, recipient and issuer. ReceiptKey
// must identify one verification assertion uniquely across issuers and retries.
type VerifiedEmail struct {
	UserID     uuid.UUID
	Email      string
	ReceiptKey []byte
}

type EmailVerificationVerifier interface {
	VerifyEmail(ctx context.Context, evidence []byte) (VerifiedEmail, error)
}

type EmailVerificationStore interface {
	ConfirmEmail(ctx context.Context, userID uuid.UUID, email, receiptHash string) (bool, error)
}

type EmailVerificationService struct {
	verifier EmailVerificationVerifier
	store    EmailVerificationStore
}

func NewEmailVerificationService(verifier EmailVerificationVerifier, store EmailVerificationStore) *EmailVerificationService {
	return &EmailVerificationService{verifier: verifier, store: store}
}

// Confirm verifies evidence externally, then atomically records its receipt
// and verifies only the matching current email in the identity database.
func (s *EmailVerificationService) Confirm(ctx context.Context, evidence []byte) error {
	if s.verifier == nil || s.store == nil {
		return apperror.New(apperror.CodeUnavailable, "email verification unavailable")
	}
	if len(evidence) == 0 {
		return apperror.New(apperror.CodeDenied, "email verification denied")
	}
	verified, err := s.verifier.VerifyEmail(ctx, evidence)
	if err != nil {
		return err
	}
	email := strings.TrimSpace(verified.Email)
	if verified.UserID == uuid.Nil || len(verified.ReceiptKey) == 0 || domain.ValidateEmail(email) != nil {
		return apperror.New(apperror.CodeDenied, "email verification denied")
	}
	hash := sha256.Sum256(verified.ReceiptKey)
	confirmed, err := s.store.ConfirmEmail(ctx, verified.UserID, email, hex.EncodeToString(hash[:]))
	if err != nil {
		return err
	}
	if !confirmed {
		return apperror.New(apperror.CodeDenied, "email verification denied")
	}
	return nil
}
