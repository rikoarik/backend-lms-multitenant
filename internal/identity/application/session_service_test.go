package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dexotic/dexotic-lms/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/tenantctx"
	"github.com/google/uuid"
)

type sessionClock struct{ now time.Time }

func (c *sessionClock) Now() time.Time { return c.now }

type sessionStore struct {
	SessionRepo
	session *domain.Session
	user    *domain.User
	err     error
}

func (s *sessionStore) CreateAuthorized(_ context.Context, session *domain.Session, proofHash string) error {
	if proofHash != sessionHash("valid") {
		return apperror.New(apperror.CodeDenied, "invalid proof")
	}
	s.session = session
	return s.err
}
func (s *sessionStore) ResolveActiveUser(_ context.Context, hash string, at time.Time) (uuid.UUID, error) {
	if s.err != nil {
		return uuid.Nil, s.err
	}
	if s.session == nil || s.session.RefreshTokenHash != hash || s.session.RevokedAt != nil ||
		!at.Before(s.session.ExpiresAt) || s.user == nil || s.user.DeletedAt != nil || !s.user.EmailVerified {
		return uuid.Nil, apperror.New(apperror.CodeNotFound, "not found")
	}
	return s.user.ID, nil
}

func (s *sessionStore) RevokeOwned(_ context.Context, userID uuid.UUID, hash string, at time.Time) error {
	if s.err != nil {
		return s.err
	}
	if s.session != nil && s.session.UserID == userID && s.session.RefreshTokenHash == hash && s.session.RevokedAt == nil {
		s.session.RevokedAt = &at
	}
	return nil
}

func TestSessionIssueAndVerify(t *testing.T) {
	ctx := context.Background()
	clock := &sessionClock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	user := &domain.User{ID: uuid.New(), EmailVerified: true}
	store := &sessionStore{user: user}
	service, err := NewSessionService(store, clock, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Issue(ctx, user, ""); err == nil {
		t.Fatal("empty authentication proof accepted")
	}
	if _, err := service.Issue(ctx, user, "invalid"); err == nil {
		t.Fatal("invalid authentication proof accepted")
	}
	token, err := service.Issue(ctx, user, "valid")
	if err != nil || token == "" || store.session.RefreshTokenHash == token {
		t.Fatalf("issue: %v", err)
	}
	if id, err := service.Verify(ctx, token); err != nil || id != user.ID {
		t.Fatalf("verify=%v %v", id, err)
	}
	if _, err := service.Verify(ctx, token+"x"); err == nil {
		t.Fatal("invalid token accepted")
	}
	other := tenantctx.WithScope(ctx, tenantctx.Scope{ActorUserID: uuid.New()})
	if err := service.SignOut(other, token); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Verify(ctx, token); err != nil {
		t.Fatalf("other actor revoked session: %v", err)
	}
	own := tenantctx.WithScope(ctx, tenantctx.Scope{ActorUserID: user.ID})
	if err := service.SignOut(own, token); err != nil {
		t.Fatal(err)
	}
	if err := service.SignOut(own, token); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if _, err := service.Verify(ctx, token); err == nil {
		t.Fatal("signed-out token accepted")
	}
	store.session.RevokedAt = nil
	clock.now = clock.now.Add(time.Hour)
	if _, err := service.Verify(ctx, token); err == nil {
		t.Fatal("expired token accepted")
	}
	clock.now = clock.now.Add(-time.Hour)
	revoked := clock.now
	store.session.RevokedAt = &revoked
	if _, err := service.Verify(ctx, token); err == nil {
		t.Fatal("revoked token accepted")
	}
	store.session.RevokedAt = nil
	user.EmailVerified = false
	if _, err := service.Verify(ctx, token); err == nil {
		t.Fatal("unverified user accepted")
	}
	if _, err := service.Issue(ctx, user, "valid"); err == nil {
		t.Fatal("session issued to unverified user")
	}
	user.EmailVerified = true
	failure := errors.New("database unavailable")
	store.err = failure
	if _, err := service.Verify(ctx, token); !errors.Is(err, failure) {
		t.Fatalf("error = %v", err)
	}
}
