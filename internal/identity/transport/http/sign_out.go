package http

import (
	"context"
	"net/http"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/httpapi"
)

type SessionRevoker interface {
	SignOut(ctx context.Context, credential string) error
}

type SignOutHandler struct{ revoker SessionRevoker }

func NewSignOutHandler(revoker SessionRevoker) *SignOutHandler {
	return &SignOutHandler{revoker: revoker}
}

// SignOut requires RequireSession. Cookie clearing and CSRF protection remain
// responsibilities of the approved credential transport.
func (h *SignOutHandler) SignOut(w http.ResponseWriter, r *http.Request) {
	if h.revoker == nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeUnavailable, "session revocation unavailable"))
		return
	}
	credential, ok := r.Context().Value(authenticatedCredentialKey{}).(string)
	if !ok || credential == "" {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeDenied, "authenticated user required"))
		return
	}
	if err := h.revoker.SignOut(r.Context(), credential); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}
