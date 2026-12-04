package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/tenantctx"
)

type scopeResolverStub struct {
	tenant uuid.UUID
	err    error
	slug   string
}

func (s *scopeResolverStub) Resolve(ctx context.Context, slug string) (context.Context, error) {
	s.slug = slug
	if s.err != nil {
		return nil, s.err
	}
	scope, ok := tenantctx.FromContext(ctx)
	if !ok || scope.ActorUserID == uuid.Nil {
		return nil, apperror.New(apperror.CodeDenied, "authenticated user required")
	}
	return tenantctx.WithScope(ctx, tenantctx.Scope{ActorUserID: scope.ActorUserID, TenantID: s.tenant}), nil
}
func TestRequireTenantRejectsUnverifiedScope(t *testing.T) {
	actor, tenant := uuid.New(), uuid.New()
	for _, tc := range []struct {
		name     string
		hasActor bool
		err      error
		status   int
	}{
		{"verified", true, nil, http.StatusNoContent},
		{"missing actor", false, nil, http.StatusForbidden},
		{"denied membership", true, apperror.New(apperror.CodeDenied, "denied"), http.StatusForbidden},
		{"unavailable", true, errors.New("database unavailable"), http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resolver := &scopeResolverStub{tenant: tenant, err: tc.err}
			router := chi.NewRouter()
			router.With(RequireTenant(resolver)).Get("/tenants/{slug}", func(w http.ResponseWriter, r *http.Request) {
				scope, ok := tenantctx.FromContext(r.Context())
				if !ok || scope.TenantID != tenant || scope.ActorUserID != actor {
					t.Fatalf("scope=%+v", scope)
				}
				w.WriteHeader(http.StatusNoContent)
			})
			req := httptest.NewRequest(http.MethodGet, "/tenants/example", nil)
			req.Header.Set("X-Tenant-ID", uuid.NewString())
			if tc.hasActor {
				req = req.WithContext(tenantctx.WithScope(req.Context(), tenantctx.Scope{ActorUserID: actor}))
			}
			resp := httptest.NewRecorder()
			router.ServeHTTP(resp, req)
			if resp.Code != tc.status || resolver.slug != "example" {
				t.Fatalf("status=%d slug=%q", resp.Code, resolver.slug)
			}
		})
	}
}
