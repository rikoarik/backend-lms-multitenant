package application

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"strings"

	"github.com/dexotic/dexotic-lms/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// PasswordSnapshot must contain the hash and version read together. It is
// credential material and must not be logged or returned to a client.
type PasswordSnapshot struct {
	UserID       uuid.UUID
	PasswordHash string
	Version      int64
}
type PasswordSnapshotReader interface {
	ReadPasswordSnapshot(context.Context, string) (*PasswordSnapshot, error)
}

// AuthenticationMFAPolicy must enforce the current factor and privileged-role
// requirements for the given identity/version. A nil policy is never allowed.
// Factor evidence is secret and must not be logged or returned to the client.
type AuthenticationMFAPolicy interface {
	AuthorizeAuthentication(context.Context, uuid.UUID, int64, []byte) (bool, error)
}

type PasswordAuthenticator struct {
	reader    PasswordSnapshotReader
	policy    AuthenticationMFAPolicy
	dummyHash string
}

func NewPasswordAuthenticator(reader PasswordSnapshotReader, policy AuthenticationMFAPolicy) (*PasswordAuthenticator, error) {
	if reader == nil || policy == nil {
		return nil, apperror.New(apperror.CodeUnavailable, "authentication unavailable")
	}
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return nil, apperror.New(apperror.CodeUnavailable, "authentication unavailable")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(base64.RawURLEncoding.EncodeToString(random)), bcrypt.DefaultCost)
	if err != nil {
		return nil, apperror.New(apperror.CodeUnavailable, "authentication unavailable")
	}
	return &PasswordAuthenticator{reader: reader, policy: policy, dummyHash: string(hash)}, nil
}

// Verify checks the password before consulting the mandatory MFA policy. The
// returned version is the original snapshot and is rechecked when issuing proof.
func (a *PasswordAuthenticator) Verify(ctx context.Context, email, password string, factorEvidence []byte) (VerifiedAuthentication, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if domain.ValidateEmail(email) != nil {
		return VerifiedAuthentication{}, apperror.New(apperror.CodeDenied, "invalid credentials")
	}
	snapshot, err := a.reader.ReadPasswordSnapshot(ctx, email)
	if err != nil {
		return VerifiedAuthentication{}, apperror.New(apperror.CodeUnavailable, "authentication unavailable")
	}
	hash := a.dummyHash
	validSnapshot := snapshot != nil && snapshot.UserID != uuid.Nil && snapshot.Version >= 0 && snapshot.PasswordHash != ""
	if validSnapshot {
		if _, err := bcrypt.Cost([]byte(snapshot.PasswordHash)); err != nil {
			validSnapshot = false
		} else {
			hash = snapshot.PasswordHash
		}
	}
	passwordErr := domain.ComparePassword(hash, password)
	if !validSnapshot || passwordErr != nil {
		return VerifiedAuthentication{}, apperror.New(apperror.CodeDenied, "invalid credentials")
	}
	allowed, err := a.policy.AuthorizeAuthentication(ctx, snapshot.UserID, snapshot.Version, factorEvidence)
	if err != nil {
		if appErr, ok := apperror.As(err); ok && appErr.Code == apperror.CodeDenied {
			return VerifiedAuthentication{}, apperror.New(apperror.CodeDenied, "invalid credentials")
		}
		return VerifiedAuthentication{}, apperror.New(apperror.CodeUnavailable, "authentication unavailable")
	}
	if !allowed {
		return VerifiedAuthentication{}, apperror.New(apperror.CodeDenied, "invalid credentials")
	}
	return VerifiedAuthentication{UserID: snapshot.UserID, Version: snapshot.Version}, nil
}
