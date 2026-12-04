// Package http provides thin chi handlers for tenancy — decode, call use cases, map apperror to HTTP envelope.
package http

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	tenancyApp "github.com/dexotic/dexotic-lms/internal/tenancy/application"
	tenancyDomain "github.com/dexotic/dexotic-lms/internal/tenancy/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/httpapi"
)

// Handler wires tenancy use cases to HTTP.
type Handler struct {
	tenantSvc *tenancyApp.TenantService
}

func NewHandler(ts *tenancyApp.TenantService) *Handler {
	return &Handler{tenantSvc: ts}
}

// Route mounts routes under /api/v1/tenants or /api/v1/account context.
func (h *Handler) Route(r chi.Router) {
	r.Get("/tenants/slug/check", h.CheckSlug)
	r.Post("/tenants/provision", h.Provision) // global account provisions tenant
	r.Post("/tenants/{tenantID}/invites", h.Invite)
	r.Post("/invitations/accept", h.AcceptInvitation)
}

type slugCheckResp struct {
	Slug      string `json:"slug"`
	Available bool   `json:"available"`
}

func (h *Handler) CheckSlug(w http.ResponseWriter, r *http.Request) {
	raw := r.URL.Query().Get("slug")
	if raw == "" {
		httpapi.WriteError(w, r, fmt.Errorf("slug query param required"))
		return
	}
	avail, norm, err := h.tenantSvc.CheckSlug(r.Context(), raw)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, slugCheckResp{Slug: norm, Available: avail})
}

type provisionReq struct {
	Slug   string               `json:"slug"`
	Name   string               `json:"name"`
	Preset tenancyDomain.Preset `json:"preset"`
}

type provisionResp struct {
	Tenant *tenancyDomain.Tenant `json:"tenant"`
}

func (h *Handler) Provision(w http.ResponseWriter, r *http.Request) {
	var req provisionReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	// Actor resolved from auth middleware later; for skeleton use zero UUID from header X-Actor-ID
	actorID := parseActorID(r)
	actorRef := r.Header.Get("X-Actor-Ref")
	corr := r.Header.Get("X-Correlation-ID")
	out, err := h.tenantSvc.Provision(r.Context(), tenancyApp.ProvisionInput{
		Slug:          req.Slug,
		Name:          req.Name,
		Preset:        req.Preset,
		ActorID:       actorID,
		ActorRef:      actorRef,
		CorrelationID: corr,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, provisionResp{Tenant: out.Tenant})
}

type inviteReq struct {
	Email string `json:"email"`
	Role  string `json:"role"`
}

type inviteResp struct {
	InvitationID string `json:"invitationId"`
	Email        string `json:"email"`
	Preview      string `json:"preview"`
}

func (h *Handler) Invite(w http.ResponseWriter, r *http.Request) {
	tenantIDStr := chi.URLParam(r, "tenantID")
	tenantID, err := uuid.Parse(tenantIDStr)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	var req inviteReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	actorID := parseActorID(r)
	actorRef := r.Header.Get("X-Actor-Ref")
	corr := r.Header.Get("X-Correlation-ID")
	var createdBy *uuid.UUID
	if actorID != uuid.Nil {
		createdBy = &actorID
	}
	out, err := h.tenantSvc.InviteMember(r.Context(), tenancyApp.InviteInput{
		TenantID:      tenantID,
		Email:         req.Email,
		Role:          req.Role,
		CreatedBy:     createdBy,
		ActorRef:      actorRef,
		CorrelationID: corr,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, inviteResp{
		InvitationID: out.Invitation.ID.String(),
		Email:        out.Invitation.Email,
		Preview:      out.TokenPreview,
	})
	// out.RawToken is for email dispatch, never returned to client
	_ = out.RawToken
}

type acceptReq struct {
	Token string `json:"token"` // raw invite token
}

func (h *Handler) AcceptInvitation(w http.ResponseWriter, r *http.Request) {
	var req acceptReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	actorID := parseActorID(r)
	actorRef := r.Header.Get("X-Actor-Ref")
	corr := r.Header.Get("X-Correlation-ID")
	mem, err := h.tenantSvc.AcceptInvitation(r.Context(), tenancyApp.AcceptInput{
		RawToken:      req.Token,
		UserID:        actorID,
		ActorRef:      actorRef,
		CorrelationID: corr,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, mem)
}

func parseActorID(r *http.Request) uuid.UUID {
	s := r.Header.Get("X-Actor-ID")
	if s == "" {
		return uuid.Nil
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil
	}
	return id
}
