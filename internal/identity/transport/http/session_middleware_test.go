package http

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dexotic/dexotic-lms/internal/identity/application/sessionctx"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/tenantctx"
	"github.com/google/uuid"
)

type verifierStub struct {
	actor uuid.UUID
	err   error
	calls int
}

func (v *verifierStub) Verify(_ context.Context, _ string) (uuid.UUID, error) {
	v.calls++
	return v.actor, v.err
}

type credentialStub struct {
	token string
	err   error
}

func (c credentialStub) ExtractSession(*http.Request) (string, error) { return c.token, c.err }

func TestRequireSession(t *testing.T) {
	actor := uuid.New()
	for _, tc := range []struct {
		name       string
		verifier   *verifierStub
		credential credentialStub
		want       int
	}{
		{"valid", &verifierStub{actor: actor}, credentialStub{token: "opaque"}, http.StatusNoContent},
		{"missing", &verifierStub{actor: actor}, credentialStub{}, http.StatusForbidden},
		{"malformed", &verifierStub{actor: actor}, credentialStub{err: errors.New("bad credential")}, http.StatusForbidden},
		{"revoked", &verifierStub{err: apperror.New(apperror.CodeDenied, "invalid session")}, credentialStub{token: "opaque"}, http.StatusForbidden},
		{"database error", &verifierStub{err: errors.New("database failure")}, credentialStub{token: "opaque"}, http.StatusInternalServerError},
		{"empty actor", &verifierStub{}, credentialStub{token: "opaque"}, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			called := false
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called = true
				scope, ok := tenantctx.FromContext(r.Context())
				if !ok || scope.ActorUserID != actor || scope.TenantID != uuid.Nil || scope.BranchID != "" {
					t.Fatalf("unexpected scope: %+v", scope)
				}
				digest, ok := sessionctx.Digest(r.Context())
				expected := sha256.Sum256([]byte(tc.credential.token))
				if !ok || digest != hex.EncodeToString(expected[:]) {
					t.Fatal("verified session digest missing")
				}
				w.WriteHeader(http.StatusNoContent)
			})
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("X-Actor-ID", uuid.NewString())
			req = req.WithContext(tenantctx.WithScope(req.Context(), tenantctx.Scope{ActorUserID: uuid.New(), TenantID: uuid.New(), BranchID: "all"}))
			resp := httptest.NewRecorder()
			RequireSession(tc.verifier, tc.credential)(next).ServeHTTP(resp, req)
			if resp.Code != tc.want || called != (tc.want == http.StatusNoContent) {
				t.Fatalf("status=%d called=%v", resp.Code, called)
			}
			if tc.credential.token == "" && tc.verifier.calls != 0 {
				t.Fatal("verifier called without credential")
			}
		})
	}
}
