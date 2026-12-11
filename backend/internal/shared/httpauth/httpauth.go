// Package httpauth provides the bearer-token authentication middleware.
package httpauth

import (
	"context"
	"net/http"
	"strings"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/httpapi"
)

// Resolver resolves a raw bearer token into a verified actor.
type Resolver interface {
	ResolveSession(ctx context.Context, rawToken string) (authn.Actor, error)
}

// Middleware authenticates every request in its group.
type Middleware struct {
	resolver Resolver
}

// New builds the middleware from a session resolver.
func New(r Resolver) *Middleware { return &Middleware{resolver: r} }

// Authenticate rejects requests without a valid Authorization: Bearer token.
func (m *Middleware) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, ok := bearer(r.Header.Get("Authorization"))
		if !ok {
			httpapi.WriteError(w, r, apperror.New(apperror.CodeDenied, "authentication required"))
			return
		}
		actor, err := m.resolver.ResolveSession(r.Context(), raw)
		if err != nil {
			httpapi.WriteError(w, r, err)
			return
		}
		next.ServeHTTP(w, r.WithContext(authn.WithActor(r.Context(), actor)))
	})
}

func bearer(header string) (string, bool) {
	const prefix = "Bearer "
	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return "", false
	}
	token := strings.TrimSpace(header[len(prefix):])
	if token == "" {
		return "", false
	}
	return token, true
}
