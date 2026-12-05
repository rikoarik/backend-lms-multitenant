package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/tenantctx"
)

type SessionService struct {
	sessions SessionRepo
	clock    Clock
	lifetime time.Duration
}

func NewSessionService(sessions SessionRepo, clock Clock, lifetime time.Duration) (*SessionService, error) {
	if sessions == nil || clock == nil || lifetime <= 0 {
		return nil, apperror.New(apperror.CodeUnavailable, "session configuration unavailable")
	}
	return &SessionService{sessions: sessions, clock: clock, lifetime: lifetime}, nil
}

func sessionHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// Issue creates an opaque credential after the caller has authenticated the user.
func (s *SessionService) Issue(ctx context.Context, user *domain.User, authenticationProof string) (string, error) {
	if user == nil || user.ID == uuid.Nil || user.DeletedAt != nil || !user.EmailVerified {
		return "", apperror.New(apperror.CodeDenied, "verified identity required")
	}
	return s.IssueFromProof(ctx, user.ID, authenticationProof)
}

// IssueFromProof relies on the session repository to atomically consume a
// valid proof for this user and recheck the user's verified, active state.
func (s *SessionService) IssueFromProof(ctx context.Context, userID uuid.UUID, authenticationProof string) (string, error) {
	if userID == uuid.Nil {
		return "", apperror.New(apperror.CodeDenied, "verified identity required")
	}
	if authenticationProof == "" {
		return "", apperror.New(apperror.CodeDenied, "completed authentication required")
	}
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(bytes)
	now := s.clock.Now().UTC()
	session := &domain.Session{ID: uuid.New(), UserID: userID, RefreshTokenHash: sessionHash(token), CreatedAt: now, ExpiresAt: now.Add(s.lifetime)}
	if err := s.sessions.CreateAuthorized(ctx, session, sessionHash(authenticationProof)); err != nil {
		return "", err
	}
	return token, nil
}

// Verify checks the server-side session and current user status on every call.
func (s *SessionService) Verify(ctx context.Context, token string) (uuid.UUID, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(decoded) != 32 {
		return uuid.Nil, apperror.New(apperror.CodeDenied, "invalid session")
	}
	userID, err := s.sessions.ResolveActiveUser(ctx, sessionHash(token), s.clock.Now())
	if err != nil {
		if appErr, ok := apperror.As(err); ok && appErr.Code == apperror.CodeNotFound {
			return uuid.Nil, apperror.New(apperror.CodeDenied, "invalid session")
		}
		return uuid.Nil, err
	}
	if userID == uuid.Nil {
		return uuid.Nil, apperror.New(apperror.CodeDenied, "invalid session")
	}
	return userID, nil
}

// SignOut revokes the presented session only when it belongs to the verified actor.
// Retrying the same operation is harmless.
func (s *SessionService) SignOut(ctx context.Context, token string) error {
	scope, ok := tenantctx.FromContext(ctx)
	if !ok || scope.ActorUserID == uuid.Nil {
		return apperror.New(apperror.CodeDenied, "authenticated user required")
	}
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(decoded) != 32 {
		return apperror.New(apperror.CodeDenied, "invalid session")
	}
	return s.sessions.RevokeOwned(ctx, scope.ActorUserID, sessionHash(token), s.clock.Now().UTC())
}
