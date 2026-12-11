package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

type verificationFake struct {
	token    *VerificationToken
	raw      string
	locked   func()
	issueErr error
	confirms int
}

func (f *verificationFake) Issue(_ context.Context, _ db.Executor, token VerificationToken, raw string, _ time.Time) error {
	f.token = &token
	f.raw = raw
	return f.issueErr
}
func (f *verificationFake) FindByHash(_ context.Context, _ db.Executor, hash string) (*VerificationToken, error) {
	if f.token == nil || f.token.Hash != hash {
		return nil, apperror.New(apperror.CodeNotFound, "not found")
	}
	return f.token, nil
}
func (f *verificationFake) LockByID(_ context.Context, _ db.Executor, id uuid.UUID) (*VerificationToken, error) {
	if f.locked != nil {
		f.locked()
	}
	if f.token == nil || f.token.ID != id {
		return nil, apperror.New(apperror.CodeNotFound, "not found")
	}
	return f.token, nil
}
func (f *verificationFake) Confirm(_ context.Context, _ db.Executor, token VerificationToken, now time.Time) error {
	f.confirms++
	f.token.UsedAt = &now
	return nil
}

func TestVerificationLifecycle(t *testing.T) {
	h := newHarness()
	u := h.registeredUser(t, "owner@example.com", "correct1horse")
	store := &verificationFake{}
	svc := VerificationService{Repos: h.svc.repos, Tx: h.svc.tx, Clock: h.svc.clock, Store: store}
	if err := svc.Request(context.Background(), " OWNER@example.com "); err != nil {
		t.Fatal(err)
	}
	if store.token == nil || store.raw == "" || store.token.Hash != domain.HashToken(store.raw) || store.token.Hash == store.raw || store.token.UserID != u.ID {
		t.Fatal("invalid verification issuance")
	}
	if err := svc.Confirm(context.Background(), store.raw); err != nil {
		t.Fatal(err)
	}
	if store.confirms != 1 || store.token.UsedAt == nil {
		t.Fatal("confirmation not persisted")
	}
	if err := svc.Confirm(context.Background(), store.raw); err == nil || store.confirms != 1 {
		t.Fatal("replay accepted")
	}
}

func TestVerificationEligibilityAndExpiry(t *testing.T) {
	t.Run("unknown and verified accounts do not issue", func(t *testing.T) {
		h := newHarness()
		u := h.registeredUser(t, "owner@example.com", "correct1horse")
		u.EmailVerified = true
		store := &verificationFake{}
		svc := VerificationService{Repos: h.svc.repos, Tx: h.svc.tx, Clock: h.svc.clock, Store: store}
		for _, email := range []string{"unknown@example.com", u.Email, "bad"} {
			if err := svc.Request(context.Background(), email); err != nil {
				t.Fatal(err)
			}
		}
		if store.token != nil {
			t.Fatal("issued to ineligible account")
		}
	})
	t.Run("expiry sampled after token lock", func(t *testing.T) {
		h := newHarness()
		u := h.registeredUser(t, "owner@example.com", "correct1horse")
		store := &verificationFake{}
		svc := VerificationService{Repos: h.svc.repos, Tx: h.svc.tx, Clock: h.svc.clock, Store: store}
		if err := svc.Request(context.Background(), u.Email); err != nil {
			t.Fatal(err)
		}
		store.locked = func() { svc.Clock = fixedClock{at: store.token.ExpiresAt} }
		if err := svc.Confirm(context.Background(), store.raw); err == nil || store.confirms != 0 {
			t.Fatal("expired token accepted")
		}
	})
	t.Run("another outstanding code cannot confirm an already verified account", func(t *testing.T) {
		h := newHarness()
		u := h.registeredUser(t, "owner@example.com", "correct1horse")
		store := &verificationFake{}
		svc := VerificationService{Repos: h.svc.repos, Tx: h.svc.tx, Clock: h.svc.clock, Store: store}
		if err := svc.Request(context.Background(), u.Email); err != nil {
			t.Fatal(err)
		}
		u.EmailVerified = true
		if err := svc.Confirm(context.Background(), store.raw); err == nil || store.confirms != 0 {
			t.Fatal("outstanding code confirmed an already verified account")
		}
	})
	t.Run("changed email cannot be verified", func(t *testing.T) {
		h := newHarness()
		u := h.registeredUser(t, "owner@example.com", "correct1horse")
		store := &verificationFake{}
		svc := VerificationService{Repos: h.svc.repos, Tx: h.svc.tx, Clock: h.svc.clock, Store: store}
		if err := svc.Request(context.Background(), u.Email); err != nil {
			t.Fatal(err)
		}
		u.Email = "other@example.com"
		if err := svc.Confirm(context.Background(), store.raw); err == nil || store.confirms != 0 {
			t.Fatal("old email verified")
		}
	})
	t.Run("issuance failure propagates", func(t *testing.T) {
		h := newHarness()
		u := h.registeredUser(t, "owner@example.com", "correct1horse")
		failure := errors.New("failed")
		store := &verificationFake{issueErr: failure}
		svc := VerificationService{Repos: h.svc.repos, Tx: h.svc.tx, Clock: fixedClock{at: time.Now()}, Store: store}
		if err := svc.Request(context.Background(), u.Email); !errors.Is(err, failure) {
			t.Fatalf("error=%v", err)
		}
	})
}
