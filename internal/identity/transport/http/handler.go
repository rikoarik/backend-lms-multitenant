// Package http provides thin handlers for identity (register/auth).
package http

import (
	"encoding/json"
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
	r.Post("/auth/register", h.Register)
	r.Post("/auth/login", h.Login)
}

type registerReq struct {
	Email       string `json:"email"`
	DisplayName string `json:"displayName"`
	Password    string `json:"password"`
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req registerReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request"))
		return
	}
	out, err := h.userSvc.Register(r.Context(), identityApp.RegisterInput{
		Email:       req.Email,
		DisplayName: req.DisplayName,
		Password:    req.Password,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	// Never return password hash.
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{"id": out.User.ID, "email": out.User.Email})
}

type loginReq struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request"))
		return
	}
	out, err := h.userSvc.Authenticate(r.Context(), identityApp.AuthenticateInput{
		Email:    req.Email,
		Password: req.Password,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"id": out.User.ID, "email": out.User.Email})
}
