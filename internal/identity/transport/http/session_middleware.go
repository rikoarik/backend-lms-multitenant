package http

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/identity/application/sessionctx"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/httpapi"
	"github.com/dexotic/dexotic-lms/internal/shared/tenantctx"
)

// SessionVerifier authenticates an opaque session credential.
type SessionVerifier interface {
	Verify(ctx context.Context, token string) (uuid.UUID, error)
}

// SessionCredential extracts a credential using the approved edge transport.
type SessionCredential interface {
	ExtractSession(r *http.Request) (string, error)
}

type authenticatedCredentialKey struct{}

// RequireSession creates actor context only after session verification.
// Tenant and branch must be resolved independently by later middleware.
func RequireSession(verifier SessionVerifier, credential SessionCredential) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if verifier == nil || credential == nil {
				httpapi.WriteError(w, r, apperror.New(apperror.CodeUnavailable, "session authentication unavailable"))
				return
			}
			token, err := credential.ExtractSession(r)
			if err != nil || token == "" {
				httpapi.WriteError(w, r, apperror.New(apperror.CodeDenied, "authenticated user required"))
				return
			}
			actor, err := verifier.Verify(r.Context(), token)
			if err != nil {
				httpapi.WriteError(w, r, err)
				return
			}
			if actor == uuid.Nil {
				httpapi.WriteError(w, r, apperror.New(apperror.CodeDenied, "authenticated user required"))
				return
			}
			correlationID := middleware.GetReqID(r.Context())
			if correlationID == "" {
				correlationID = uuid.NewString()
			}
			ctx := tenantctx.WithScope(r.Context(), tenantctx.Scope{ActorUserID: actor, CorrelationID: correlationID})
			ctx = sessionctx.WithVerifiedToken(ctx, token)
			ctx = context.WithValue(ctx, authenticatedCredentialKey{}, token)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
