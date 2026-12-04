package http

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/httpapi"
	"github.com/dexotic/dexotic-lms/internal/tenancy/application"
)

type WorkspaceHandler struct {
	service     *application.WorkspaceService
	invitations *application.InvitationService
}

func NewWorkspaceHandler(service *application.WorkspaceService, invitations *application.InvitationService) *WorkspaceHandler {
	return &WorkspaceHandler{service: service, invitations: invitations}
}

// List implements the provisional /account/workspaces response contract.
// The composition root must attach session middleware before exposing it.
func (h *WorkspaceHandler) List(w http.ResponseWriter, r *http.Request) {
	items, err := h.service.List(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if h.invitations == nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeUnavailable, "invitations unavailable"))
		return
	}
	invitations, err := h.invitations.ListPending(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	type workspace struct {
		TenantID   string `json:"tenantId"`
		TenantName string `json:"tenantName"`
		Slug       string `json:"slug"`
		Preset     string `json:"preset"`
	}
	type invitation struct {
		ID         string    `json:"id"`
		TenantID   string    `json:"tenantId"`
		TenantName string    `json:"tenantName"`
		TenantSlug string    `json:"tenantSlug"`
		Role       string    `json:"role"`
		ExpiresAt  time.Time `json:"expiresAt"`
	}
	response := struct {
		Memberships []workspace  `json:"memberships"`
		Invitations []invitation `json:"invitations"`
	}{Memberships: make([]workspace, 0, len(items)), Invitations: make([]invitation, 0, len(invitations))}
	for _, item := range items {
		response.Memberships = append(response.Memberships, workspace{TenantID: item.TenantID.String(), TenantName: item.TenantName, Slug: item.Slug, Preset: item.Preset})
	}
	for _, item := range invitations {
		response.Invitations = append(response.Invitations, invitation{ID: item.ID.String(), TenantID: item.TenantID.String(), TenantName: item.TenantName, TenantSlug: item.TenantSlug, Role: item.Role, ExpiresAt: item.ExpiresAt})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
}
