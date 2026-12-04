package http

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/httpapi"
)

type TenantScopeResolver interface {
	Resolve(ctx context.Context, slug string) (context.Context, error)
}

// RequireTenant resolves a route slug after session authentication.
// The resolver must enforce active membership and the applicable access policy.
func RequireTenant(resolver TenantScopeResolver) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if resolver == nil {
				httpapi.WriteError(w, r, apperror.New(apperror.CodeUnavailable, "tenant access unavailable"))
				return
			}
			ctx, err := resolver.Resolve(r.Context(), chi.URLParam(r, "slug"))
			if err != nil {
				httpapi.WriteError(w, r, err)
				return
			}
			if ctx == nil {
				httpapi.WriteError(w, r, apperror.New(apperror.CodeDenied, "tenant access denied"))
				return
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
