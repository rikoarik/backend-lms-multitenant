// Package http exposes the entitlements platform catalog and tenant
// configuration use cases. Handlers only decode, resolve verified scope and map
// results; all business rules live in the application/domain layers.
package http

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	entApp "github.com/dexotic/dexotic-lms/internal/entitlements/application"
	entDomain "github.com/dexotic/dexotic-lms/internal/entitlements/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/httpapi"
)

// Handler wires entitlement use cases to HTTP.
type Handler struct {
	svc        *entApp.Service
	workspaces entApp.WorkspaceAccessor
}

func NewHandler(svc *entApp.Service, workspaces entApp.WorkspaceAccessor) *Handler {
	return &Handler{svc: svc, workspaces: workspaces}
}

// PublicRoutes mounts unauthenticated routes. Only catalog data that a
// platform operator has explicitly published is exposed here: the public
// pricing page needs plan names, prices, limits and modules, nothing else.
func (h *Handler) PublicRoutes(r chi.Router) {
	r.Get("/public/plans", h.PublicPlans)
}

// PlatformRoutes mounts platform-console routes. The caller must apply the
// platform operator policy; this handler additionally requires an actor.
func (h *Handler) PlatformRoutes(r chi.Router) {
	r.Get("/platform/modules", h.ListPlatformModules)
	r.Put("/platform/modules/{moduleKey}", h.UpsertModule)
	r.Get("/platform/plans", h.ListPlans)
	r.Post("/platform/plans", h.CreatePlan)
	r.Put("/platform/plans/{planId}", h.UpdatePlan)
	r.Post("/platform/plans/{planId}/publish", h.PublishPlan)
	r.Get("/platform/tenants", h.ListTenants)
	r.Post("/platform/tenants/{tenantId}/subscription", h.AssignSubscription)
}

// TenantRoutes mounts authenticated tenant routes. Membership and role are
// resolved from the slug through the tenancy module for every request.
func (h *Handler) TenantRoutes(r chi.Router) {
	r.Get("/tenants/{tenantSlug}/modules", h.TenantModules)
	r.Post("/tenants/{tenantSlug}/modules/{moduleKey}/activate", h.ActivateModule)
	r.Post("/tenants/{tenantSlug}/modules/{moduleKey}/deactivate", h.DeactivateModule)
	r.Get("/tenants/{tenantSlug}/subscription", h.Subscription)
	r.Get("/tenants/{tenantSlug}/branding", h.Branding)
	r.Put("/tenants/{tenantSlug}/branding", h.SaveBranding)
	r.Get("/tenants/{tenantSlug}/domains", h.ListDomains)
	r.Post("/tenants/{tenantSlug}/domains", h.RequestDomain)
	r.Post("/tenants/{tenantSlug}/domains/{domainId}/verify", h.VerifyDomain)
	r.Delete("/tenants/{tenantSlug}/domains/{domainId}", h.DeleteDomain)
	r.Get("/tenants/{tenantSlug}/change-log", h.ChangeLog)
}

// ---------------------------------------------------------------------------
// DTOs
// ---------------------------------------------------------------------------

type limitDTO struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Value *int64 `json:"value"`
	Unit  string `json:"unit"`
}

type planDTO struct {
	ID              string     `json:"id"`
	PlanKey         string     `json:"planKey"`
	PlanName        string     `json:"planName"`
	Version         int        `json:"version"`
	Status          string     `json:"status"`
	Currency        string     `json:"currency"`
	PriceMonthMinor *int64     `json:"priceMonthMinor"`
	PriceYearMinor  *int64     `json:"priceYearMinor"`
	TrialDays       *int       `json:"trialDays"`
	EffectiveAt     *string    `json:"effectiveAt"`
	PublishedAt     *string    `json:"publishedAt"`
	Modules         []string   `json:"modules"`
	Limits          []limitDTO `json:"limits"`
	CreatedAt       string     `json:"createdAt"`
	UpdatedAt       string     `json:"updatedAt"`
}

func fmtTime(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

func toPlanDTO(p entDomain.PlanVersion) planDTO {
	limits := make([]limitDTO, 0, len(p.Limits))
	for _, l := range p.Limits {
		limits = append(limits, limitDTO{Key: l.Key, Label: l.Label, Value: l.Value, Unit: l.Unit})
	}
	modules := p.Modules
	if modules == nil {
		modules = []string{}
	}
	return planDTO{
		ID: p.ID.String(), PlanKey: p.PlanKey, PlanName: p.PlanName, Version: p.Version,
		Status: string(p.Status), Currency: p.Currency,
		PriceMonthMinor: p.PriceMonthMinor, PriceYearMinor: p.PriceYearMinor,
		TrialDays: p.TrialDays, EffectiveAt: fmtTime(p.EffectiveAt), PublishedAt: fmtTime(p.PublishedAt),
		Modules: modules, Limits: limits,
		CreatedAt: p.CreatedAt.UTC().Format(time.RFC3339), UpdatedAt: p.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

type moduleDTO struct {
	Key            string   `json:"key"`
	Name           string   `json:"name"`
	Category       string   `json:"category"`
	Description    string   `json:"description"`
	State          string   `json:"state"`
	Source         string   `json:"source"`
	IncludedInPlan bool     `json:"includedInPlan"`
	Activated      bool     `json:"activated"`
	Dependencies   []string `json:"dependencies"`
	Dependents     []string `json:"dependents"`
}

type platformModuleDTO struct {
	Key          string             `json:"key"`
	Name         string             `json:"name"`
	Category     string             `json:"category"`
	Description  string             `json:"description"`
	Status       string             `json:"status"`
	Core         bool               `json:"core"`
	Dependencies []string           `json:"dependencies"`
	Dependents   []string           `json:"dependents"`
	Tenants      []entApp.TenantRef `json:"tenants"`
}

func toTenantModuleDTO(m entDomain.EffectiveModule) moduleDTO {
	deps := m.Module.Dependencies
	if deps == nil {
		deps = []string{}
	}
	dependents := m.Dependents
	if dependents == nil {
		dependents = []string{}
	}
	return moduleDTO{
		Key: m.Module.Key, Name: m.Module.Name, Category: m.Module.Category,
		Description: m.Module.Description, State: string(m.State), Source: string(m.Source),
		IncludedInPlan: m.IncludedInPlan, Activated: m.Activated,
		Dependencies: deps, Dependents: dependents,
	}
}

type domainDTO struct {
	ID          string  `json:"id"`
	Host        string  `json:"host"`
	Status      string  `json:"status"`
	Verified    bool    `json:"verified"`
	RecordName  string  `json:"recordName"`
	RecordValue string  `json:"recordValue"`
	CheckedAt   *string `json:"checkedAt"`
	LastError   string  `json:"lastError"`
	CreatedAt   string  `json:"createdAt"`
}

func toDomainDTO(d entDomain.CustomDomain) domainDTO {
	name, value := entDomain.VerificationRecord(d.Host, d.VerificationToken)
	checked := fmtTime(d.CheckedAt)
	return domainDTO{
		ID: d.ID.String(), Host: d.Host, Status: string(d.Status()), Verified: d.Verified,
		RecordName: name, RecordValue: value, CheckedAt: checked, LastError: d.LastError,
		CreatedAt: d.CreatedAt.UTC().Format(time.RFC3339),
	}
}

type brandingDTO struct {
	Accent      string            `json:"accent"`
	OnAccent    string            `json:"onAccent"`
	Terminology map[string]string `json:"terminology"`
	Locale      string            `json:"locale"`
	TimeZone    string            `json:"timeZone"`
	ProductName string            `json:"productName"`
	UpdatedAt   string            `json:"updatedAt"`
}

func toBrandingDTO(b entDomain.Branding) brandingDTO {
	terms := b.Terminology
	if terms == nil {
		terms = map[string]string{}
	}
	return brandingDTO{
		Accent: b.Accent, OnAccent: b.OnAccent, Terminology: terms, Locale: b.Locale,
		TimeZone: b.TimeZone, ProductName: b.ProductName,
		UpdatedAt: b.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

// ---------------------------------------------------------------------------
// Platform handlers
// ---------------------------------------------------------------------------

func (h *Handler) ListPlatformModules(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out, err := h.svc.ListPlatformModules(r.Context(), actor.UserID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	modules := make([]platformModuleDTO, 0, len(out.Modules))
	for _, m := range out.Modules {
		deps := m.Module.Dependencies
		if deps == nil {
			deps = []string{}
		}
		dependents := m.Dependents
		if dependents == nil {
			dependents = []string{}
		}
		tenants := m.Tenants
		if tenants == nil {
			tenants = []entApp.TenantRef{}
		}
		modules = append(modules, platformModuleDTO{
			Key: m.Module.Key, Name: m.Module.Name, Category: m.Module.Category,
			Description: m.Module.Description, Status: string(m.Module.Status), Core: m.Module.Core,
			Dependencies: deps, Dependents: dependents, Tenants: tenants,
		})
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"modules": modules,
		"summary": map[string]int{"enabled": out.Enabled, "available": out.Available, "locked": out.Locked},
	})
}

type moduleReq struct {
	Name         string   `json:"name"`
	Category     string   `json:"category"`
	Description  string   `json:"description"`
	Core         bool     `json:"core"`
	Status       string   `json:"status"`
	Dependencies []string `json:"dependencies"`
}

func (h *Handler) UpsertModule(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	var req moduleReq
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	m, err := h.svc.UpsertModule(r.Context(), actor, entApp.ModuleInput{
		Key: chi.URLParam(r, "moduleKey"), Name: req.Name, Category: req.Category,
		Description: req.Description, Core: req.Core, Status: req.Status, Dependencies: req.Dependencies,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"module": m})
}

func (h *Handler) ListPlans(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	plans, err := h.svc.ListPlans(r.Context(), actor.UserID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	items := make([]planDTO, 0, len(plans))
	for _, p := range plans {
		items = append(items, toPlanDTO(p))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"plans": items})
}

// PublicPlans serves the unauthenticated pricing page. It returns the latest
// published version of every plan and nothing that is still a draft.
func (h *Handler) PublicPlans(w http.ResponseWriter, r *http.Request) {
	plans, err := h.svc.PublicPlans(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	items := make([]planDTO, 0, len(plans))
	for _, p := range plans {
		items = append(items, toPlanDTO(p))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"plans": items})
}

type planReq struct {
	PlanKey         string     `json:"planKey"`
	PlanName        string     `json:"planName"`
	Version         int        `json:"version"`
	Currency        string     `json:"currency"`
	PriceMonthMinor *int64     `json:"priceMonthMinor"`
	PriceYearMinor  *int64     `json:"priceYearMinor"`
	TrialDays       *int       `json:"trialDays"`
	EffectiveAt     string     `json:"effectiveAt"`
	Modules         []string   `json:"modules"`
	Limits          []limitDTO `json:"limits"`
}

func (in planReq) input() (entApp.PlanInput, error) {
	out := entApp.PlanInput{
		PlanKey: in.PlanKey, PlanName: in.PlanName, Version: in.Version, Currency: in.Currency,
		PriceMonthMinor: in.PriceMonthMinor, PriceYearMinor: in.PriceYearMinor,
		TrialDays: in.TrialDays, Modules: in.Modules,
	}
	if in.EffectiveAt != "" {
		at, err := time.Parse(time.RFC3339, in.EffectiveAt)
		if err != nil {
			return entApp.PlanInput{}, apperror.New(apperror.CodeValidation, "effectiveAt must be RFC3339")
		}
		out.EffectiveAt = &at
	}
	for _, l := range in.Limits {
		out.Limits = append(out.Limits, entDomain.PlanLimit{Key: l.Key, Label: l.Label, Value: l.Value, Unit: l.Unit})
	}
	return out, nil
}

func (h *Handler) CreatePlan(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	var req planReq
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	in, err := req.input()
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	p, err := h.svc.CreatePlanVersion(r.Context(), actor, in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{"plan": toPlanDTO(p)})
}

func (h *Handler) UpdatePlan(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "planId"))
	if err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid planId"))
		return
	}
	var req planReq
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	in, err := req.input()
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	p, err := h.svc.UpdatePlanDraft(r.Context(), actor, id, in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"plan": toPlanDTO(p)})
}

func (h *Handler) PublishPlan(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "planId"))
	if err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid planId"))
		return
	}
	p, err := h.svc.PublishPlanVersion(r.Context(), actor, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"plan": toPlanDTO(p)})
}

func (h *Handler) ListTenants(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	tenants, err := h.svc.ListTenants(r.Context(), actor.UserID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if tenants == nil {
		tenants = []entApp.TenantRef{}
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"tenants": tenants})
}

type assignReq struct {
	PlanVersionID string `json:"planVersionId"`
}

func (h *Handler) AssignSubscription(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	tenantID, err := uuid.Parse(chi.URLParam(r, "tenantId"))
	if err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid tenantId"))
		return
	}
	var req assignReq
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	planID, err := uuid.Parse(req.PlanVersionID)
	if err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid planVersionId"))
		return
	}
	sub, err := h.svc.AssignSubscription(r.Context(), actor, tenantID, planID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"subscription": map[string]any{
			"id": sub.ID.String(), "tenantId": sub.TenantID.String(), "planVersionId": sub.PlanVersionID.String(),
			"status": string(sub.Status), "trialEndsAt": fmtTime(sub.TrialEndsAt),
		},
	})
}

// ---------------------------------------------------------------------------
// Tenant handlers
// ---------------------------------------------------------------------------

func (h *Handler) tenantAccess(w http.ResponseWriter, r *http.Request, actor authn.Actor) (entApp.WorkspaceAccess, bool) {
	slug := chi.URLParam(r, "tenantSlug")
	if slug == "" {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "tenant slug required"))
		return entApp.WorkspaceAccess{}, false
	}
	access, err := h.workspaces.WorkspaceAccess(r.Context(), actor, slug)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return entApp.WorkspaceAccess{}, false
	}
	return access, true
}

func (h *Handler) TenantModules(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	access, ok := h.tenantAccess(w, r, actor)
	if !ok {
		return
	}
	cat, err := h.svc.Catalog(r.Context(), actor.UserID, access.TenantID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	modules := make([]moduleDTO, 0, len(cat.Resolution.Modules))
	included := make([]string, 0, len(cat.Resolution.Modules))
	for _, m := range cat.Resolution.Modules {
		modules = append(modules, toTenantModuleDTO(m))
		if m.IncludedInPlan {
			included = append(included, m.Module.Key)
		}
	}
	summary := map[string]int{"enabled": 0, "available": 0, "locked": 0, "dependency": 0}
	for _, m := range cat.Resolution.Modules {
		switch m.State {
		case entDomain.ModuleStateEnabled:
			summary["enabled"]++
		case entDomain.ModuleStateAvailable:
			summary["available"]++
		case entDomain.ModuleStateLocked:
			summary["locked"]++
		case entDomain.ModuleStateDependency:
			summary["dependency"]++
		}
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"tenantSlug": access.TenantSlug,
		"role":       access.Role,
		"canManage":  entDomain.CanManageEntitlements(access.Role),
		"plan": map[string]any{
			"name": cat.Resolution.PlanName, "included": included,
			"status": cat.Resolution.SubscriptionStatus, "trialEndsAt": fmtTime(cat.Resolution.TrialEndsAt),
		},
		"modules": modules,
		"summary": summary,
	})
}

type reasonReq struct {
	Reason string `json:"reason"`
}

func (h *Handler) ActivateModule(w http.ResponseWriter, r *http.Request) {
	h.toggleModule(w, r, true)
}

func (h *Handler) DeactivateModule(w http.ResponseWriter, r *http.Request) {
	h.toggleModule(w, r, false)
}

func (h *Handler) toggleModule(w http.ResponseWriter, r *http.Request, activate bool) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	access, ok := h.tenantAccess(w, r, actor)
	if !ok {
		return
	}
	var req reasonReq
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	key := chi.URLParam(r, "moduleKey")
	var out entApp.ActivationResult
	if activate {
		out, err = h.svc.ActivateModule(r.Context(), actor.UserID, access.TenantID, access.Role, key, req.Reason, r.Header.Get("X-Correlation-ID"))
	} else {
		out, err = h.svc.DeactivateModule(r.Context(), actor.UserID, access.TenantID, access.Role, key, req.Reason, r.Header.Get("X-Correlation-ID"))
	}
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"moduleKey": out.ModuleKey, "state": string(out.State),
	})
}

func (h *Handler) Subscription(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	access, ok := h.tenantAccess(w, r, actor)
	if !ok {
		return
	}
	sub, err := h.svc.Subscription(r.Context(), actor.UserID, access.TenantID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if sub == nil {
		httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"subscription": nil})
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"subscription": map[string]any{
		"id": sub.ID.String(), "planVersionId": sub.PlanVersionID.String(), "status": string(sub.Status),
		"trialEndsAt": fmtTime(sub.TrialEndsAt), "cancelAtPeriodEnd": sub.CancelAtPeriodEnd,
	}})
}

func (h *Handler) Branding(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	access, ok := h.tenantAccess(w, r, actor)
	if !ok {
		return
	}
	state, err := h.svc.Branding(r.Context(), actor.UserID, access.TenantID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	domains := make([]domainDTO, 0, len(state.Domains))
	for _, d := range state.Domains {
		domains = append(domains, toDomainDTO(d))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"tenantSlug": access.TenantSlug, "role": access.Role,
		"canEdit":  entDomain.CanManageEntitlements(access.Role),
		"branding": toBrandingDTO(state.Branding), "domains": domains,
	})
}

type termReq struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type brandingReq struct {
	Accent      string    `json:"accent"`
	Terminology []termReq `json:"terminology"`
	Locale      string    `json:"locale"`
	TimeZone    string    `json:"timeZone"`
	ProductName string    `json:"productName"`
}

func (h *Handler) SaveBranding(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	access, ok := h.tenantAccess(w, r, actor)
	if !ok {
		return
	}
	var req brandingReq
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	terms := make(map[string]string, len(req.Terminology))
	for _, t := range req.Terminology {
		terms[t.Key] = t.Value
	}
	state, err := h.svc.SaveBranding(r.Context(), actor.UserID, access.TenantID, access.Role, entDomain.Branding{
		Accent: req.Accent, Terminology: terms, Locale: req.Locale, TimeZone: req.TimeZone, ProductName: req.ProductName,
	}, r.Header.Get("X-Correlation-ID"))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"branding": toBrandingDTO(state.Branding)})
}

func (h *Handler) ListDomains(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	access, ok := h.tenantAccess(w, r, actor)
	if !ok {
		return
	}
	domains, err := h.svc.ListDomains(r.Context(), actor.UserID, access.TenantID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	items := make([]domainDTO, 0, len(domains))
	for _, d := range domains {
		items = append(items, toDomainDTO(d))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"domains": items})
}

type domainReq struct {
	Host string `json:"host"`
}

func (h *Handler) RequestDomain(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	access, ok := h.tenantAccess(w, r, actor)
	if !ok {
		return
	}
	var req domainReq
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	d, err := h.svc.RequestDomain(r.Context(), actor.UserID, access.TenantID, access.Role, req.Host, r.Header.Get("X-Correlation-ID"))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{
		"domain":    toDomainDTO(d),
		"canVerify": access.Role == "owner" || access.Role == "admin",
	})
}

func (h *Handler) VerifyDomain(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	access, ok := h.tenantAccess(w, r, actor)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "domainId"))
	if err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid domainId"))
		return
	}
	out, err := h.svc.VerifyDomain(r.Context(), actor.UserID, access.TenantID, access.Role, id, r.Header.Get("X-Correlation-ID"))
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"domain": toDomainDTO(out.Domain), "recordName": out.RecordName, "recordValue": out.RecordValue,
		"matched": out.Matched, "message": out.Message,
	})
}

func (h *Handler) DeleteDomain(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	access, ok := h.tenantAccess(w, r, actor)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "domainId"))
	if err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid domainId"))
		return
	}
	if err := h.svc.RemoveDomain(r.Context(), actor.UserID, access.TenantID, access.Role, id, r.Header.Get("X-Correlation-ID")); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteNoContent(w, r)
}

func (h *Handler) ChangeLog(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	access, ok := h.tenantAccess(w, r, actor)
	if !ok {
		return
	}
	changes, err := h.svc.ChangeLog(r.Context(), actor.UserID, access.TenantID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	items := make([]map[string]any, 0, len(changes))
	for _, c := range changes {
		items = append(items, map[string]any{
			"id": c.ID.String(), "area": c.Area, "action": c.Action, "target": c.Target,
			"reason": c.Reason, "detail": c.Detail, "createdAt": c.CreatedAt.UTC().Format(time.RFC3339),
		})
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"changes": items})
}
