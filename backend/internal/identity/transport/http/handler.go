// Package http provides thin handlers for identity (register, sign-in, session).
package http

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	identityApp "github.com/dexotic/dexotic-lms/backend/internal/identity/application"
	identityDomain "github.com/dexotic/dexotic-lms/backend/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/httpapi"
)

type Handler struct {
	userSvc        *identityApp.UserService
	exposeDevToken bool
	verification   verificationService
	publicLimit    func(http.Handler) http.Handler
	platformAccess func(email string) bool
}

type verificationService interface {
	Request(context.Context, string) error
	Confirm(context.Context, string) error
}

type resetRequester interface {
	RequestPasswordReset(context.Context, string, bool) (*identityApp.PasswordResetRequestOutput, error)
}

func serveResetRequest(w http.ResponseWriter, r *http.Request, svc resetRequester, exposeDevToken bool, reportFailure func()) {
	var req resetRequestReq
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out, err := svc.RequestPasswordReset(r.Context(), req.Email, exposeDevToken)
	body := map[string]any{"status": "sent_generic"}
	if err != nil {
		reportFailure()
	} else if out != nil && out.DevToken != "" {
		body["devToken"] = out.DevToken
	}
	httpapi.WriteJSON(w, r, http.StatusOK, body)
}

func NewHandler(us *identityApp.UserService, exposeDevToken bool) *Handler {
	return &Handler{userSvc: us, exposeDevToken: exposeDevToken}
}

// ConfigureVerification is called before the router starts serving requests.
func (h *Handler) ConfigureVerification(service verificationService) {
	h.verification = service
}

func (h *Handler) ConfigurePublicLimit(middleware func(http.Handler) http.Handler) {
	h.publicLimit = middleware
}

// ConfigurePlatformAccess wires the server-side platform operator check
// (ADR-004 allowlist). The result is reported on /auth/me so the web shell
// can surface the platform console; Go still re-checks every platform route.
func (h *Handler) ConfigurePlatformAccess(check func(email string) bool) {
	h.platformAccess = check
}

func (h *Handler) platformAccessFor(email string) bool {
	return h.platformAccess != nil && h.platformAccess(email)
}

// PublicRoutes mounts unauthenticated endpoints.
func (h *Handler) PublicRoutes(r chi.Router) {
	r.Group(func(public chi.Router) {
		if h.publicLimit != nil {
			public.Use(h.publicLimit)
		}
		public.Post("/auth/register", h.Register)
		public.Post("/auth/sign-in", h.SignIn)
		public.Post("/auth/login", h.SignIn)
		public.Post("/auth/password-reset/request", h.RequestPasswordReset)
		public.Post("/auth/password-reset/complete", h.CompletePasswordReset)
		public.Post("/auth/email-verification/request", h.RequestVerification)
		public.Post("/auth/email-verification/confirm", h.ConfirmVerification)
	})
}

// ProtectedRoutes mounts endpoints that require a valid bearer token.
func (h *Handler) ProtectedRoutes(r chi.Router) {
	r.Post("/auth/sign-out", h.SignOut)
	r.Get("/auth/me", h.Me)
	r.Patch("/account/workspace", h.SetWorkspace)
	r.Get("/account/preferences", h.GetPreferences)
	r.Put("/account/preferences", h.UpdatePreferences)
	r.Get("/account/sessions", h.ListSessions)
	r.Delete("/account/sessions/{sessionId}", h.RevokeSession)
	r.Get("/account/deletion-request", h.GetDeletionRequest)
	r.Post("/account/deletion-request", h.RequestDeletion)
}

type userDTO struct {
	ID             string `json:"id"`
	Email          string `json:"email"`
	DisplayName    string `json:"displayName"`
	EmailVerified  bool   `json:"emailVerified"`
	PlatformAccess bool   `json:"platformAccess"`
}

func (h *Handler) toUserDTO(u *identityDomain.User) userDTO {
	return userDTO{
		ID: u.ID.String(), Email: u.Email, DisplayName: u.DisplayName,
		EmailVerified: u.EmailVerified, PlatformAccess: h.platformAccessFor(u.Email),
	}
}

type registerReq struct {
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
	Password    string `json:"password"`
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req registerReq
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out, err := h.userSvc.Register(r.Context(), identityApp.RegisterInput{
		Email: req.Email, DisplayName: req.DisplayName, Password: req.Password,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{"user": h.toUserDTO(out.User)})
}

type signInReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *Handler) SignIn(w http.ResponseWriter, r *http.Request) {
	var req signInReq
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out, err := h.userSvc.SignIn(r.Context(), identityApp.SignInInput{Email: req.Email, Password: req.Password})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"token":     out.Token,
		"expiresAt": out.ExpiresAt.Format(time.RFC3339),
		"user":      h.toUserDTO(out.User),
	})
}

func (h *Handler) SignOut(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if err := h.userSvc.SignOut(r.Context(), actor); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteNoContent(w, r)
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	u, err := h.userSvc.CurrentUser(r.Context(), actor)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	session, err := h.userSvc.CurrentSession(r.Context(), actor)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	activeTenant := ""
	if session.ActiveTenantID != nil {
		activeTenant = session.ActiveTenantID.String()
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"user": h.toUserDTO(u),
		"workspace": map[string]any{
			"activeTenantId": activeTenant,
			"activeBranchId": session.ActiveBranchID,
			"mode":           session.Mode,
		},
	})
}

type workspaceReq struct {
	TenantID *string `json:"tenantId"`
	BranchID string  `json:"branchId"`
	Mode     string  `json:"mode"`
}

func (h *Handler) SetWorkspace(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	var req workspaceReq
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	var tenantID *uuid.UUID
	if req.TenantID != nil && *req.TenantID != "" {
		id, perr := uuid.Parse(*req.TenantID)
		if perr != nil {
			httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid tenantId"))
			return
		}
		tenantID = &id
	}
	if err := h.userSvc.SetWorkspace(r.Context(), actor, tenantID, req.BranchID, req.Mode); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"status": "updated"})
}

type resetRequestReq struct {
	Email string `json:"email"`
}

func (h *Handler) RequestPasswordReset(w http.ResponseWriter, r *http.Request) {
	serveResetRequest(w, r, h.userSvc, h.exposeDevToken, func() {
		log.Print("identity password reset request failed")
	})
}

func (h *Handler) RequestVerification(w http.ResponseWriter, r *http.Request) {
	var req resetRequestReq
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if h.verification == nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeUnavailable, "verification delivery unavailable"))
		return
	}
	if err := h.verification.Request(r.Context(), req.Email); err != nil {
		log.Print("identity verification request failed")
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]string{"status": "sent_generic"})
}

func (h *Handler) ConfirmVerification(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if h.verification == nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeUnavailable, "verification unavailable"))
		return
	}
	if err := h.verification.Confirm(r.Context(), req.Token); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]string{"status": "done"})
}

type resetCompleteReq struct {
	Token    string `json:"token"`
	Password string `json:"password"`
	Confirm  string `json:"confirm"`
}

func (h *Handler) CompletePasswordReset(w http.ResponseWriter, r *http.Request) {
	var req resetCompleteReq
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if err := h.userSvc.CompletePasswordReset(r.Context(), identityApp.CompletePasswordResetInput{
		Token: req.Token, Password: req.Password, Confirm: req.Confirm,
	}); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"status": "done"})
}
