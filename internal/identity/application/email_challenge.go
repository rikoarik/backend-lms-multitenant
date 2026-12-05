package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"time"

	"github.com/dexotic/dexotic-lms/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
)

// ChallengeStore records only a hash and atomically consumes it with the
// matching user's email verification. Issuance is restricted to trusted code.
type ChallengeStore interface {
	Issue(ctx context.Context, email, hash string, expires time.Time) (bool, error)
	Consume(ctx context.Context, hash string) (bool, error)
}

// VerificationDelivery must send the token privately to the address supplied.
// It must never log tokens or place them in URLs or untrusted telemetry.
type VerificationDelivery interface {
	SendVerification(ctx context.Context, email, token string, expires time.Time) error
}

type EmailChallengeService struct {
	store    ChallengeStore
	delivery VerificationDelivery
	clock    Clock
	lifetime time.Duration
}

func NewEmailChallengeService(store ChallengeStore, delivery VerificationDelivery, clock Clock, lifetime time.Duration) (*EmailChallengeService, error) {
	if store == nil || delivery == nil || clock == nil || lifetime <= 0 {
		return nil, apperror.New(apperror.CodeUnavailable, "email verification unavailable")
	}
	return &EmailChallengeService{store: store, delivery: delivery, clock: clock, lifetime: lifetime}, nil
}

// Request creates a new challenge for an existing unverified account. An
// unknown or already-verified address gets no message and no distinguishing
// result. Endpoint-level rate limiting and neutral error handling are required.
func (s *EmailChallengeService) Request(ctx context.Context, rawEmail string) error {
	email := strings.ToLower(strings.TrimSpace(rawEmail))
	if err := domain.ValidateEmail(email); err != nil {
		return err
	}
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return err
	}
	token := base64.RawURLEncoding.EncodeToString(bytes)
	hash := sha256.Sum256([]byte(token))
	expires := s.clock.Now().UTC().Add(s.lifetime)
	created, err := s.store.Issue(ctx, email, hex.EncodeToString(hash[:]), expires)
	if err != nil {
		return err
	}
	if !created {
		return nil
	}
	return s.delivery.SendVerification(ctx, email, token, expires)
}

func (s *EmailChallengeService) Confirm(ctx context.Context, token string) error {
	return confirmEmailChallenge(ctx, s.store, token)
}

// EmailChallengeConfirmer allows an API consumer to verify codes without
// granting it token-issuance or SMTP delivery privileges.
type EmailChallengeConfirmer struct{ store ChallengeStore }

func NewEmailChallengeConfirmer(store ChallengeStore) (*EmailChallengeConfirmer, error) {
	if store == nil {
		return nil, apperror.New(apperror.CodeUnavailable, "email verification unavailable")
	}
	return &EmailChallengeConfirmer{store: store}, nil
}
func (c *EmailChallengeConfirmer) Confirm(ctx context.Context, token string) error {
	return confirmEmailChallenge(ctx, c.store, token)
}

func confirmEmailChallenge(ctx context.Context, store ChallengeStore, token string) error {
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(decoded) != 32 || base64.RawURLEncoding.EncodeToString(decoded) != token {
		return apperror.New(apperror.CodeDenied, "email verification denied")
	}
	hash := sha256.Sum256([]byte(token))
	confirmed, err := store.Consume(ctx, hex.EncodeToString(hash[:]))
	if err != nil {
		return err
	}
	if !confirmed {
		return apperror.New(apperror.CodeDenied, "email verification denied")
	}
	return nil
}
