// Package http provides thin handlers for identity (register, sign-in, session).
package http

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	identityApp "github.com/dexotic/dexotic-lms/internal/identity/application"
	identityDomain "github.com/dexotic/dexotic-lms/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/httpapi"
)

type Handler struct {
	userSvc        *identityApp.UserService
	exposeDevToken bool
}

func NewHandler(us *identityApp.UserService, exposeDevToken bool) *Handler {
	return &Handler{userSvc: us, exposeDevToken: exposeDevToken}
}

// PublicRoutes mounts unauthenticated endpoints.
func (h *Handler) PublicRoutes(r chi.Router) {
	r.Post("/auth/register", h.Register)
	r.Post("/auth/sign-in", h.SignIn)
	r.Post("/auth/login", h.SignIn) // compatibility alias
	r.Post("/auth/password-reset/request", h.RequestPasswordReset)
	r.Post("/auth/password-reset/complete", h.CompletePasswordReset)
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
	ID            string `json:"id"`
	Email         string `json:"email"`
	DisplayName   string `json:"displayName"`
	EmailVerified bool   `json:"emailVerified"`
}

func toUserDTO(u *identityDomain.User) userDTO {
	return userDTO{ID: u.ID.String(), Email: u.Email, DisplayName: u.DisplayName, EmailVerified: u.EmailVerified}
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
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{"user": toUserDTO(out.User)})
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
		"user":      toUserDTO(out.User),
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
		"user": toUserDTO(u),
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
	var req resetRequestReq
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out, err := h.userSvc.RequestPasswordReset(r.Context(), req.Email, h.exposeDevToken)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	body := map[string]any{"status": "sent_generic"}
	if out.DevToken != "" {
		body["devToken"] = out.DevToken
	}
	httpapi.WriteJSON(w, r, http.StatusOK, body)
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
