package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

type signOutStub struct{ called bool }

func (s *signOutStub) SignOut(context.Context, string) error { s.called = true; return nil }

func TestSignOutRequiresVerifiedSessionMiddleware(t *testing.T) {
	revoker := &signOutStub{}
	handler := NewSignOutHandler(revoker)
	resp := httptest.NewRecorder()
	handler.SignOut(resp, httptest.NewRequest(http.MethodPost, "/auth/sign-out", nil))
	if resp.Code != http.StatusForbidden || revoker.called {
		t.Fatalf("status=%d called=%v", resp.Code, revoker.called)
	}
}
