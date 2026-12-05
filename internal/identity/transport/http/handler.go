// Package http provides thin handlers for identity (register/auth).
package http

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	identityApp "github.com/dexotic/dexotic-lms/internal/identity/application"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/httpapi"
)

type Handler struct {
	userSvc *identityApp.UserService
}

func NewHandler(us *identityApp.UserService) *Handler {
	return &Handler{userSvc: us}
}

func (h *Handler) Route(r chi.Router) {
	r.Post("/auth/login", h.Login)
}

type registerReq struct {
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
	Password    string `json:"password"`
}

// RegisterWithVerification uses a generic response for new and existing
// accounts and queues verification through the guarded, asynchronous path.
func (h *Handler) RegisterWithVerification(verification *EmailVerificationHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if verification == nil || h.userSvc == nil {
			httpapi.WriteError(w, r, apperror.New(apperror.CodeUnavailable, "registration unavailable"))
			return
		}
		network, ok := verification.prepare(w, r)
		if !ok {
			return
		}
		var req registerReq
		if !decodeVerificationJSON(w, r, &req) {
			return
		}
		_, err := h.userSvc.Register(r.Context(), identityApp.RegisterInput{Email: req.Email, DisplayName: req.DisplayName, Password: req.Password})
		if err != nil {
			appErr, ok := apperror.As(err)
			if ok && appErr.Code == apperror.CodeValidation {
				httpapi.WriteError(w, r, appErr)
				return
			}
			if !ok || appErr.Code != apperror.CodeConflict {
				verification.observer.RegistrationFailed(r.Context())
				httpapi.WriteError(w, r, apperror.New(apperror.CodeUnavailable, "registration unavailable"))
				return
			}
		}
		if err := verification.service.Request(r.Context(), req.Email, network); err != nil {
			var limit *identityApp.AttemptLimitError
			if !errors.As(err, &limit) {
				verification.observer.VerificationRequestFailed(r.Context())
			}
		}
		w.WriteHeader(http.StatusAccepted)
	}
}

type loginReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginReq
	if !decodeVerificationJSON(w, r, &req) {
		return
	}
	// A password check alone does not establish a session or the required MFA.
	httpapi.WriteError(w, r, apperror.New(apperror.CodeUnavailable, "sign-in unavailable"))
}
