package httpauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
)

type fakeResolver struct {
	actor authn.Actor
	err   error
	calls int
}

func (f *fakeResolver) ResolveSession(context.Context, string) (authn.Actor, error) {
	f.calls++
	return f.actor, f.err
}

func TestAuthenticateRejectsMissingToken(t *testing.T) {
	resolver := &fakeResolver{}
	mw := New(resolver)
	handler := mw.Authenticate(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("protected handler must not run without a token")
	}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
	if resolver.calls != 0 {
		t.Fatalf("resolver called %d times without a token, want 0", resolver.calls)
	}
}

func TestAuthenticateRejectsInvalidToken(t *testing.T) {
	resolver := &fakeResolver{err: apperror.New(apperror.CodeDenied, "invalid or expired session")}
	mw := New(resolver)
	handler := mw.Authenticate(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("protected handler must not run with an invalid token")
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	req.Header.Set("Authorization", "Bearer nope")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

func TestAuthenticateInjectsVerifiedActor(t *testing.T) {
	userID := uuid.New()
	resolver := &fakeResolver{actor: authn.Actor{UserID: userID, Email: "owner@example.com"}}
	mw := New(resolver)
	var seen authn.Actor
	handler := mw.Authenticate(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		actor, ok := authn.ActorFrom(r.Context())
		if !ok {
			t.Fatal("actor missing from request context")
		}
		seen = actor
	}))
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/me", nil)
	// Scheme matching must be case-insensitive per RFC 7235.
	req.Header.Set("Authorization", "bearer abc123")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if seen.UserID != userID || seen.Email != "owner@example.com" {
		t.Fatalf("actor = %+v, want injected user", seen)
	}
}

func TestBearerParsing(t *testing.T) {
	cases := map[string]bool{
		"":             false,
		"Bearer":       false,
		"Bearer ":      false,
		"Bearer  abc":  true,
		"bearer abc":   true,
		"Basic abc":    false,
		"Bearer abc x": true,
	}
	for header, want := range cases {
		if _, ok := bearer(header); ok != want {
			t.Errorf("bearer(%q) ok = %v, want %v", header, ok, want)
		}
	}
}
