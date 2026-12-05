// Package http provides thin chi handlers for tenancy — decode, call use cases, map apperror to HTTP envelope.
package http

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/httpapi"
	"github.com/dexotic/dexotic-lms/internal/shared/tenantctx"
	tenancyApp "github.com/dexotic/dexotic-lms/internal/tenancy/application"
	tenancyDomain "github.com/dexotic/dexotic-lms/internal/tenancy/domain"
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
	r.Post("/tenants/check-slug", h.CheckSlugContract)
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
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "slug query param required"))
		return
	}
	avail, norm, err := h.tenantSvc.CheckSlug(r.Context(), raw)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, slugCheckResp{Slug: norm, Available: avail})
}

// CheckSlugContract implements the provisional checkSlug operation.
func (h *Handler) CheckSlugContract(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Slug string `json:"slug"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&request); err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request"))
		return
	}
	normalized := tenancyDomain.NormalizeSlug(request.Slug)
	status := "invalid"
	message := "Slug is invalid"
	if tenancyDomain.IsReservedSlug(normalized) {
		status, message = "reserved", "Slug is reserved"
	} else if len(normalized) <= 32 {
		available, slug, err := h.tenantSvc.CheckSlug(r.Context(), normalized)
		normalized = slug
		if err != nil {
			if appErr, ok := apperror.As(err); !ok || appErr.Code != apperror.CodeValidation {
				httpapi.WriteError(w, r, err)
				return
			}
		} else if available {
			status, message = "available", "Slug is available"
		} else {
			status, message = "taken", "Slug is already in use"
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(struct {
		Status  string `json:"status"`
		Slug    string `json:"slug"`
		Message string `json:"message"`
	}{Status: status, Slug: normalized, Message: message})
}

type provisionReq struct {
	Slug             string               `json:"slug"`
	OrganizationName string               `json:"organizationName"`
	Preset           tenancyDomain.Preset `json:"preset"`
	BranchName       string               `json:"branchName"`
	OwnerEmail       string               `json:"ownerEmail"`
}

type provisionResp struct {
	TenantID uuid.UUID `json:"tenantId"`
	Slug     string    `json:"slug"`
}

func (h *Handler) Provision(w http.ResponseWriter, r *http.Request) {
	scope, ok := tenantctx.FromContext(r.Context())
	if !ok || scope.ActorUserID == uuid.Nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeDenied, "authenticated user required"))
		return
	}
	var req provisionReq
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request"))
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request"))
		return
	}
	actorID := scope.ActorUserID
	actorRef := scope.ActorUserID.String()
	corr := scope.CorrelationID
	out, err := h.tenantSvc.Provision(r.Context(), tenancyApp.ProvisionInput{
		Slug:              req.Slug,
		Name:              req.OrganizationName,
		InitialBranchName: req.BranchName,
		OwnerEmail:        req.OwnerEmail,
		IdempotencyKey:    r.Header.Get("Idempotency-Key"),
		Preset:            req.Preset,
		ActorID:           actorID,
		ActorRef:          actorRef,
		CorrelationID:     corr,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, provisionResp{TenantID: out.TenantID, Slug: out.Slug})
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
	httpapi.WriteError(w, r, apperror.New(apperror.CodeUnavailable, "invitation authorization unavailable"))
}

type acceptReq struct {
	Token string `json:"token"` // raw invite token
}

func (h *Handler) AcceptInvitation(w http.ResponseWriter, r *http.Request) {
	httpapi.WriteError(w, r, apperror.New(apperror.CodeUnavailable, "invitation acceptance unavailable"))
}
