// Package http provides thin chi handlers for tenancy — decode, call use cases,
// map typed errors to the HTTP envelope. Identity comes only from verified
// bearer-token middleware context, never from client headers.
package http

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	orgDomain "github.com/dexotic/dexotic-lms/internal/organization/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/httpapi"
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

// PublicRoutes mounts unauthenticated routes (slug availability during sign-up).
func (h *Handler) PublicRoutes(r chi.Router) {
	r.Get("/tenants/check-slug", h.CheckSlugQuery)
	r.Post("/tenants/check-slug", h.CheckSlugBody)
}

// ProtectedRoutes mounts authenticated tenant routes.
func (h *Handler) ProtectedRoutes(r chi.Router) {
	r.Post("/tenants/provision", h.Provision)
	r.Get("/account/workspaces", h.Workspaces)
	r.Get("/tenants/{tenantSlug}/members", h.ListMembers)
	r.Post("/tenants/{tenantSlug}/invites", h.Invite)
	r.Post("/tenant-invitations/accept", h.AcceptInvitation)
	r.Post("/tenant-invitations/{invitationId}/decline", h.DeclineInvitation)
	r.Get("/account/invitations", h.ListInvitations)
	r.Get("/tenants/{tenantSlug}/branches", h.ListBranches)
	r.Post("/tenants/{tenantSlug}/branches", h.CreateBranch)
}

type tenantDTO struct {
	ID        string `json:"id"`
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	Preset    string `json:"preset"`
	Lifecycle string `json:"lifecycle"`
	PlanName  string `json:"planName"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

func toTenantDTO(t *tenancyDomain.Tenant) tenantDTO {
	return tenantDTO{
		ID: t.ID.String(), Slug: t.Slug, Name: t.Name, Preset: string(t.Preset),
		Lifecycle: string(t.Lifecycle), PlanName: t.PlanName,
		CreatedAt: t.CreatedAt.Format(time.RFC3339), UpdatedAt: t.UpdatedAt.Format(time.RFC3339),
	}
}

type branchDTO struct {
	ID       string `json:"id"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	Status   string `json:"status"`
	TimeZone string `json:"timeZone"`
	Address  string `json:"address"`
}

func toBranchDTO(b *orgDomain.Branch) branchDTO {
	return branchDTO{ID: b.ID.String(), Code: b.Code, Name: b.Name, Status: b.Status, TimeZone: b.Timezone, Address: b.Address}
}

type slugCheckResp struct {
	Slug      string `json:"slug"`
	Available bool   `json:"available"`
	Status    string `json:"status"`
	Message   string `json:"message"`
}

func (h *Handler) respondSlug(w http.ResponseWriter, r *http.Request, raw string) {
	available, normalized, err := h.tenantSvc.CheckSlug(r.Context(), raw)
	if err != nil {
		if ae, ok := apperror.As(err); ok && ae.Code == apperror.CodeValidation {
			httpapi.WriteJSON(w, r, http.StatusOK, slugCheckResp{
				Slug: normalized, Available: false, Status: reservedStatus(normalized), Message: ae.Message,
			})
			return
		}
		httpapi.WriteError(w, r, err)
		return
	}
	status, msg := "available", "Slug is available"
	if !available {
		status, msg = "taken", "Slug is already taken"
	}
	httpapi.WriteJSON(w, r, http.StatusOK, slugCheckResp{Slug: normalized, Available: available, Status: status, Message: msg})
}

func reservedStatus(slug string) string {
	if slug == "" {
		return "invalid"
	}
	return "invalid"
}

func (h *Handler) CheckSlugQuery(w http.ResponseWriter, r *http.Request) {
	raw := r.URL.Query().Get("slug")
	if raw == "" {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "slug query param required"))
		return
	}
	h.respondSlug(w, r, raw)
}

type slugCheckReq struct {
	Slug string `json:"slug"`
}

func (h *Handler) CheckSlugBody(w http.ResponseWriter, r *http.Request) {
	var req slugCheckReq
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	h.respondSlug(w, r, req.Slug)
}

type provisionReq struct {
	OrganizationName string `json:"organizationName"`
	Slug             string `json:"slug"`
	Preset           string `json:"preset"`
	OwnerEmail       string `json:"ownerEmail"`
	BranchName       string `json:"branchName"`
}

func (h *Handler) Provision(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	var req provisionReq
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out, err := h.tenantSvc.Provision(r.Context(), tenancyApp.ProvisionInput{
		Slug:          req.Slug,
		Name:          req.OrganizationName,
		Preset:        tenancyDomain.Preset(req.Preset),
		BranchName:    req.BranchName,
		OwnerEmail:    req.OwnerEmail,
		Actor:         actor,
		CorrelationID: r.Header.Get("X-Correlation-ID"),
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	body := map[string]any{"tenant": toTenantDTO(out.Tenant)}
	if out.Branch != nil {
		body["branch"] = toBranchDTO(out.Branch)
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, body)
}

type workspaceDTO struct {
	TenantID            string   `json:"tenantId"`
	TenantName          string   `json:"tenantName"`
	Slug                string   `json:"slug"`
	Preset              string   `json:"preset"`
	Lifecycle           string   `json:"lifecycle"`
	PlanName            string   `json:"planName"`
	Role                string   `json:"role"`
	Modes               []string `json:"modes"`
	Modules             []string `json:"modules"`
	UnreadNotifications int      `json:"unreadNotifications"`
	JoinedAt            string   `json:"joinedAt"`
}

func workspacePlanName(ws tenancyApp.Workspace) string {
	if ws.PlanName != "" {
		return ws.PlanName
	}
	return ws.Tenant.PlanName
}

func (h *Handler) Workspaces(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	workspaces, err := h.tenantSvc.ListWorkspaces(r.Context(), actor)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	// The invitations field used to be hardcoded to []. It now carries the
	// actor's real pending invitations so a client cannot read "none" when one
	// exists. A failure here must not silently report an empty inbox.
	pending, err := h.tenantSvc.ListInvitations(r.Context(), actor)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	items := make([]workspaceDTO, 0, len(workspaces))
	for _, ws := range workspaces {
		items = append(items, workspaceDTO{
			TenantID: ws.Tenant.ID.String(), TenantName: ws.Tenant.Name, Slug: ws.Tenant.Slug,
			Preset: string(ws.Tenant.Preset), Lifecycle: string(ws.Tenant.Lifecycle),
			PlanName: workspacePlanName(ws), Role: ws.Role, Modes: ws.Modes,
			Modules: ws.Modules, UnreadNotifications: 0,
			JoinedAt: ws.JoinedAt.Format(time.RFC3339),
		})
	}
	invitationItems := make([]invitationDTO, 0, len(pending))
	for _, item := range pending {
		invitationItems = append(invitationItems, toInvitationDTO(item))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"memberships": items,
		"invitations": invitationItems,
		"canCreate":   true,
	})
}

func (h *Handler) resolveTenant(w http.ResponseWriter, r *http.Request, actor authn.Actor) (*tenancyDomain.Tenant, bool) {
	slug := chi.URLParam(r, "tenantSlug")
	if slug == "" {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "tenant slug required"))
		return nil, false
	}
	t, err := h.tenantSvc.GetTenantBySlug(r.Context(), actor, slug)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return nil, false
	}
	return t, true
}

type memberDTO struct {
	MembershipID string `json:"id"`
	UserID       string `json:"userId"`
	Email        string `json:"email"`
	DisplayName  string `json:"displayName"`
	Role         string `json:"role"`
	Status       string `json:"status"`
	CreatedAt    string `json:"createdAt"`
}

func (h *Handler) ListMembers(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	t, ok := h.resolveTenant(w, r, actor)
	if !ok {
		return
	}
	members, err := h.tenantSvc.ListMembers(r.Context(), actor, t.ID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	items := make([]memberDTO, 0, len(members))
	for _, m := range members {
		items = append(items, memberDTO{
			MembershipID: m.MembershipID.String(), UserID: m.UserID.String(), Email: m.Email,
			DisplayName: m.DisplayName, Role: m.Role, Status: string(m.Status),
			CreatedAt: m.CreatedAt.Format(time.RFC3339),
		})
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"tenantSlug": t.Slug, "members": items})
}

type inviteReq struct {
	Email string `json:"email"`
	Role  string `json:"role"`
}

func (h *Handler) Invite(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	t, ok := h.resolveTenant(w, r, actor)
	if !ok {
		return
	}
	var req inviteReq
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out, err := h.tenantSvc.InviteMember(r.Context(), tenancyApp.InviteInput{
		TenantID: t.ID, Email: req.Email, Role: req.Role, Actor: actor,
		CorrelationID: r.Header.Get("X-Correlation-ID"),
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	// Provisional: the raw token is returned because the email dispatch provider
	// is not connected yet. ADR-003 records this and the follow-up work.
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{
		"invitationId": out.Invitation.ID.String(),
		"email":        out.Invitation.Email,
		"role":         out.Invitation.Role,
		"expiresAt":    out.ExpiresAt.Format(time.RFC3339),
		"token":        out.RawToken,
	})
}

type acceptReq struct {
	Token        string `json:"token"`
	InvitationID string `json:"invitationId"`
}

func (h *Handler) AcceptInvitation(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	var req acceptReq
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	in := tenancyApp.AcceptInput{RawToken: req.Token, Actor: actor, CorrelationID: r.Header.Get("X-Correlation-ID")}
	if req.InvitationID != "" {
		id, perr := uuid.Parse(req.InvitationID)
		if perr != nil {
			httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid invitationId"))
			return
		}
		in.InvitationID = &id
	}
	out, err := h.tenantSvc.AcceptInvitation(r.Context(), in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"status":     "accepted",
		"tenantId":   out.Tenant.ID.String(),
		"tenantSlug": out.Tenant.Slug,
		"tenantName": out.Tenant.Name,
		"role":       out.Membership.Role,
	})
}

type invitationDTO struct {
	ID         string `json:"id"`
	TenantName string `json:"tenantName"`
	Slug       string `json:"slug"`
	Preset     string `json:"preset"`
	Role       string `json:"role"`
	// InvitedBy is empty: the inviter's profile is not readable by a
	// non-member, and the API never guesses an identity from a UUID.
	InvitedBy string `json:"invitedBy"`
	ExpiresAt string `json:"expiresAt"`
	Status    string `json:"status"`
}

func toInvitationDTO(item tenancyApp.PendingInvitation) invitationDTO {
	status := "pending"
	if item.Expired {
		status = "expired"
	}
	name, slug, preset := "", "", ""
	if item.Tenant != nil {
		name, slug, preset = item.Tenant.Name, item.Tenant.Slug, string(item.Tenant.Preset)
	}
	return invitationDTO{
		ID: item.Invitation.ID.String(), TenantName: name, Slug: slug, Preset: preset,
		Role: item.Invitation.Role, InvitedBy: "",
		ExpiresAt: item.Invitation.ExpiresAt.UTC().Format(time.RFC3339), Status: status,
	}
}

// ListInvitations returns invitations addressed to the signed-in account.
func (h *Handler) ListInvitations(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	invitations, err := h.tenantSvc.ListInvitations(r.Context(), actor)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	items := make([]invitationDTO, 0, len(invitations))
	for _, item := range invitations {
		items = append(items, toInvitationDTO(item))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"invitations": items})
}

// DeclineInvitation records the recipient's refusal. It does not delete the
// invitation row: the response is kept for the workspace audit trail.
func (h *Handler) DeclineInvitation(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	id, perr := uuid.Parse(chi.URLParam(r, "invitationId"))
	if perr != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid invitationId"))
		return
	}
	inv, err := h.tenantSvc.DeclineInvitation(r.Context(), actor, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"status":       "declined",
		"invitationId": inv.ID.String(),
	})
}

func (h *Handler) ListBranches(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	t, ok := h.resolveTenant(w, r, actor)
	if !ok {
		return
	}
	branches, err := h.tenantSvc.ListBranches(r.Context(), actor, t.ID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	items := make([]branchDTO, 0, len(branches))
	for i := range branches {
		items = append(items, toBranchDTO(&branches[i]))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"tenantSlug": t.Slug, "branches": items})
}

type createBranchReq struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	TimeZone string `json:"timeZone"`
	Address  string `json:"address"`
}

func (h *Handler) CreateBranch(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	t, ok := h.resolveTenant(w, r, actor)
	if !ok {
		return
	}
	var req createBranchReq
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	b, err := h.tenantSvc.CreateBranch(r.Context(), tenancyApp.CreateBranchInput{
		TenantID: t.ID, Code: req.Code, Name: req.Name, Timezone: req.TimeZone, Address: req.Address, Actor: actor,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{"branch": toBranchDTO(b)})
}
