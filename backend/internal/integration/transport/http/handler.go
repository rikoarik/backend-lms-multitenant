// Package http exposes the WP15 integration and automation use cases.
// Business rules live in the application/domain layers; handlers resolve
// verified scope, decode input and map results.
package http

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	integrationApp "github.com/dexotic/dexotic-lms/backend/internal/integration/application"
	integrationDomain "github.com/dexotic/dexotic-lms/backend/internal/integration/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/httpapi"
)

// Handler wires integration use cases to HTTP.
type Handler struct {
	svc        *integrationApp.Service
	workspaces integrationApp.WorkspaceAccessor
}

// NewHandler builds the integration transport.
func NewHandler(svc *integrationApp.Service, workspaces integrationApp.WorkspaceAccessor) *Handler {
	return &Handler{svc: svc, workspaces: workspaces}
}

// TenantRoutes mounts authenticated integration and automation routes. Reads
// need a staff grant; mutations need owner/admin. Nothing here is wired to
// main.go by this work package; the lead owns composition.
func (h *Handler) TenantRoutes(r chi.Router) {
	r.Get("/tenants/{tenantSlug}/integrations/credentials", h.ListCredentials)
	r.Post("/tenants/{tenantSlug}/integrations/credentials", h.CreateCredential)
	r.Post("/tenants/{tenantSlug}/integrations/credentials/{credentialId}/revoke", h.RevokeCredential)

	r.Get("/tenants/{tenantSlug}/integrations/webhooks", h.ListEndpoints)
	r.Post("/tenants/{tenantSlug}/integrations/webhooks", h.CreateEndpoint)
	r.Put("/tenants/{tenantSlug}/integrations/webhooks/{endpointId}", h.UpdateEndpoint)
	r.Get("/tenants/{tenantSlug}/integrations/webhooks/deliveries", h.ListDeliveries)
	r.Post("/tenants/{tenantSlug}/integrations/webhooks/{endpointId}/deliveries", h.QueueDelivery)
	r.Post("/tenants/{tenantSlug}/integrations/webhooks/deliveries/{deliveryId}/attempts", h.RecordAttempt)

	r.Get("/tenants/{tenantSlug}/integrations/csv-jobs", h.ListCSVJobs)
	r.Post("/tenants/{tenantSlug}/integrations/csv-jobs", h.CreateCSVJob)
	r.Post("/tenants/{tenantSlug}/integrations/csv-jobs/{jobId}/preview", h.PreviewCSVJob)
	r.Post("/tenants/{tenantSlug}/integrations/csv-jobs/{jobId}/execute", h.ExecuteCSVJob)
	r.Get("/tenants/{tenantSlug}/integrations/csv-jobs/{jobId}/rows", h.ListCSVRows)

	r.Get("/tenants/{tenantSlug}/automations/rules", h.ListRules)
	r.Post("/tenants/{tenantSlug}/automations/rules", h.CreateRule)
	r.Put("/tenants/{tenantSlug}/automations/rules/{ruleId}", h.UpdateRule)
	r.Post("/tenants/{tenantSlug}/automations/rules/{ruleId}/preview", h.PreviewRule)
	r.Post("/tenants/{tenantSlug}/automations/rules/{ruleId}/enable", h.EnableRule)
	r.Post("/tenants/{tenantSlug}/automations/rules/{ruleId}/disable", h.DisableRule)
	r.Post("/tenants/{tenantSlug}/automations/rules/{ruleId}/runs", h.RecordRun)
	r.Get("/tenants/{tenantSlug}/automations/rules/{ruleId}/runs", h.ListRuns)
}

func (h *Handler) requireAccess(w http.ResponseWriter, r *http.Request) (integrationApp.WorkspaceAccess, authn.Actor, bool) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return integrationApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	slug := chi.URLParam(r, "tenantSlug")
	if slug == "" {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "tenant slug required"))
		return integrationApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	access, err := h.workspaces.WorkspaceAccess(r.Context(), actor, slug)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return integrationApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	return access, actor, true
}

func parseUUID(w http.ResponseWriter, r *http.Request, raw, field string) (uuid.UUID, bool) {
	id, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil || id == uuid.Nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, field+" must be a valid id"))
		return uuid.Nil, false
	}
	return id, true
}

func optionalUUID(raw string) *uuid.UUID {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	id, err := uuid.Parse(trimmed)
	if err != nil || id == uuid.Nil {
		return nil
	}
	return &id
}

// ---------------------------------------------------------------------------
// DTOs
// ---------------------------------------------------------------------------

type scopeDTO struct {
	TenantName string `json:"tenantName"`
	Slug       string `json:"slug"`
	Preset     string `json:"preset"`
	Lifecycle  string `json:"lifecycle"`
	Role       string `json:"role"`
}

func scopeOf(a integrationApp.WorkspaceAccess) scopeDTO {
	return scopeDTO{TenantName: a.TenantName, Slug: a.TenantSlug, Preset: a.Preset, Lifecycle: a.Lifecycle, Role: a.Role}
}

type credentialDTO struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Scopes         []string `json:"scopes"`
	Revoked        bool     `json:"revoked"`
	IdempotencyKey string   `json:"idempotencyKey"`
	CreatedAt      string   `json:"createdAt"`
}

func credentialOf(c integrationDomain.ServiceCredential) credentialDTO {
	scopes := c.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	return credentialDTO{
		ID: c.ID.String(), Name: c.Name, Scopes: scopes,
		Revoked: c.Revoked(), IdempotencyKey: c.IdempotencyKey,
		CreatedAt: c.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}
}

type credentialInput struct {
	Name           string   `json:"name"`
	Scopes         []string `json:"scopes"`
	IdempotencyKey string   `json:"idempotencyKey"`
}

// CreateCredential mints a scoped credential; the secret appears once.
func (h *Handler) CreateCredential(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in credentialInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	result, err := h.svc.CreateCredential(r.Context(), actor, access, integrationApp.CredentialInput{
		Name: in.Name, Scopes: in.Scopes, IdempotencyKey: in.IdempotencyKey,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{
		"scope": scopeOf(access), "credential": credentialOf(result.Credential),
		"secret": result.Secret,
	})
}

// ListCredentials lists credentials without secret material.
func (h *Handler) ListCredentials(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	rows, err := h.svc.ListCredentials(r.Context(), actor, access)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]credentialDTO, 0, len(rows))
	for _, c := range rows {
		out = append(out, credentialOf(c))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "credentials": out})
}

// RevokeCredential revokes a credential.
func (h *Handler) RevokeCredential(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "credentialId"), "credentialId")
	if !ok {
		return
	}
	if err := h.svc.RevokeCredential(r.Context(), actor, access, id); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "status": "revoked"})
}

type endpointDTO struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	URL            string   `json:"url"`
	Events         []string `json:"events"`
	Status         string   `json:"status"`
	IdempotencyKey string   `json:"idempotencyKey"`
	UpdatedAt      string   `json:"updatedAt"`
}

func endpointOf(e integrationDomain.WebhookEndpoint) endpointDTO {
	events := e.Events
	if events == nil {
		events = []string{}
	}
	return endpointDTO{
		ID: e.ID.String(), Name: e.Name, URL: e.URL, Events: events,
		Status: e.Status, IdempotencyKey: e.IdempotencyKey,
		UpdatedAt: e.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}
}

type endpointInput struct {
	Name           string   `json:"name"`
	URL            string   `json:"url"`
	Events         []string `json:"events"`
	Status         string   `json:"status"`
	IdempotencyKey string   `json:"idempotencyKey"`
}

// CreateEndpoint registers a webhook endpoint; the secret appears once.
func (h *Handler) CreateEndpoint(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in endpointInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	endpoint, secret, err := h.svc.CreateEndpoint(r.Context(), actor, access, integrationApp.EndpointInput{
		Name: in.Name, URL: in.URL, Events: in.Events, Status: in.Status, IdempotencyKey: in.IdempotencyKey,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{
		"scope": scopeOf(access), "endpoint": endpointOf(endpoint), "secret": secret,
	})
}

// ListEndpoints lists webhook endpoints.
func (h *Handler) ListEndpoints(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	rows, err := h.svc.ListEndpoints(r.Context(), actor, access)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]endpointDTO, 0, len(rows))
	for _, e := range rows {
		out = append(out, endpointOf(e))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "endpoints": out})
}

// UpdateEndpoint changes URL, event filter or status.
func (h *Handler) UpdateEndpoint(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "endpointId"), "endpointId")
	if !ok {
		return
	}
	var in endpointInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	endpoint, err := h.svc.UpdateEndpoint(r.Context(), actor, access, id, integrationApp.EndpointInput{
		Name: in.Name, URL: in.URL, Events: in.Events, Status: in.Status, IdempotencyKey: in.IdempotencyKey,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "endpoint": endpointOf(endpoint)})
}

type deliveryDTO struct {
	ID             string  `json:"id"`
	EndpointID     string  `json:"endpointId"`
	EventID        string  `json:"eventId"`
	EventType      string  `json:"eventType"`
	Status         string  `json:"status"`
	Attempt        int     `json:"attempt"`
	NextRetryAt    *string `json:"nextRetryAt"`
	LastError      string  `json:"lastError,omitempty"`
	IdempotencyKey string  `json:"idempotencyKey"`
	UpdatedAt      string  `json:"updatedAt"`
}

func deliveryOf(d integrationDomain.WebhookDelivery) deliveryDTO {
	var next *string
	if d.NextRetryAt != nil {
		s := d.NextRetryAt.UTC().Format("2006-01-02T15:04:05Z07:00")
		next = &s
	}
	return deliveryDTO{
		ID: d.ID.String(), EndpointID: d.EndpointID.String(), EventID: d.EventID,
		EventType: d.EventType, Status: d.Status, Attempt: d.Attempt,
		NextRetryAt: next, LastError: d.LastError, IdempotencyKey: d.IdempotencyKey,
		UpdatedAt: d.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}
}

type deliveryInput struct {
	EventID   string         `json:"eventId"`
	EventType string         `json:"eventType"`
	Payload   map[string]any `json:"payload"`
}

// QueueDelivery records one outbound delivery. The raw payload is hashed, not stored.
func (h *Handler) QueueDelivery(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	endpointID, ok := parseUUID(w, r, chi.URLParam(r, "endpointId"), "endpointId")
	if !ok {
		return
	}
	var in deliveryInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	payload := []byte("{}")
	if in.Payload != nil {
		payload = []byte(`{}`)
		for k := range in.Payload {
			if k != "" {
				payload = []byte(`{"event":"` + in.EventID + `"}`)
				break
			}
		}
	}
	delivery, err := h.svc.QueueDelivery(r.Context(), actor, access, integrationApp.DeliveryInput{
		EndpointID: endpointID, EventID: in.EventID, EventType: in.EventType, Payload: payload,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{
		"scope": scopeOf(access), "delivery": deliveryOf(delivery),
	})
}

// ListDeliveries lists deliveries, optionally filtered by endpoint.
func (h *Handler) ListDeliveries(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	endpointID := optionalUUID(r.URL.Query().Get("endpointId"))
	rows, err := h.svc.ListDeliveries(r.Context(), actor, access, endpointID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]deliveryDTO, 0, len(rows))
	for _, d := range rows {
		out = append(out, deliveryOf(d))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "deliveries": out})
}

type attemptInput struct {
	Success bool   `json:"success"`
	Error   string `json:"error"`
}

// RecordAttempt advances delivery retry state (manual retry hook).
func (h *Handler) RecordAttempt(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "deliveryId"), "deliveryId")
	if !ok {
		return
	}
	var in attemptInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	delivery, err := h.svc.RecordDeliveryAttempt(r.Context(), actor, access, id, integrationApp.AttemptInput{
		Success: in.Success, Error: in.Error,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "delivery": deliveryOf(delivery)})
}

type csvJobDTO struct {
	ID             string `json:"id"`
	Kind           string `json:"kind"`
	Entity         string `json:"entity"`
	State          string `json:"state"`
	TotalRows      int    `json:"totalRows"`
	ValidRows      int    `json:"validRows"`
	InvalidRows    int    `json:"invalidRows"`
	AppliedRows    int    `json:"appliedRows"`
	Error          string `json:"error,omitempty"`
	IdempotencyKey string `json:"idempotencyKey"`
	UpdatedAt      string `json:"updatedAt"`
}

func csvJobOf(j integrationDomain.CSVJob) csvJobDTO {
	return csvJobDTO{
		ID: j.ID.String(), Kind: j.Kind, Entity: j.Entity, State: j.State,
		TotalRows: j.TotalRows, ValidRows: j.ValidRows, InvalidRows: j.InvalidRows,
		AppliedRows: j.AppliedRows, Error: j.Error, IdempotencyKey: j.IdempotencyKey,
		UpdatedAt: j.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}
}

type csvRowDTO struct {
	RowNo  int               `json:"rowNo"`
	Status string            `json:"status"`
	Error  string            `json:"error,omitempty"`
	Data   map[string]string `json:"data"`
}

type csvJobInput struct {
	Kind           string            `json:"kind"`
	Entity         string            `json:"entity"`
	Mapping        map[string]string `json:"mapping"`
	IdempotencyKey string            `json:"idempotencyKey"`
}

// CreateCSVJob creates an import/export job draft.
func (h *Handler) CreateCSVJob(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in csvJobInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	job, err := h.svc.CreateCSVJob(r.Context(), actor, access, integrationApp.CSVJobInput{
		Kind: in.Kind, Entity: in.Entity, Mapping: in.Mapping, IdempotencyKey: in.IdempotencyKey,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{"scope": scopeOf(access), "job": csvJobOf(job)})
}

type csvPreviewInput struct {
	Rows []map[string]string `json:"rows"`
}

// PreviewCSVJob validates rows without writing.
func (h *Handler) PreviewCSVJob(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "jobId"), "jobId")
	if !ok {
		return
	}
	var in csvPreviewInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	job, err := h.svc.PreviewCSVJob(r.Context(), actor, access, id, in.Rows)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "job": csvJobOf(job)})
}

// ExecuteCSVJob applies previewed valid rows through the import sink.
func (h *Handler) ExecuteCSVJob(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "jobId"), "jobId")
	if !ok {
		return
	}
	job, err := h.svc.ExecuteCSVJob(r.Context(), actor, access, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "job": csvJobOf(job)})
}

// ListCSVJobs lists jobs newest first.
func (h *Handler) ListCSVJobs(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	rows, err := h.svc.ListCSVJobs(r.Context(), actor, access)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]csvJobDTO, 0, len(rows))
	for _, j := range rows {
		out = append(out, csvJobOf(j))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "jobs": out})
}

// ListCSVRows returns per-row preview/apply results.
func (h *Handler) ListCSVRows(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "jobId"), "jobId")
	if !ok {
		return
	}
	rows, err := h.svc.ListCSVRows(r.Context(), actor, access, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]csvRowDTO, 0, len(rows))
	for _, row := range rows {
		data := row.Data
		if data == nil {
			data = map[string]string{}
		}
		out = append(out, csvRowDTO{RowNo: row.RowNo, Status: row.Status, Error: row.Error, Data: data})
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "rows": out})
}

type ruleDTO struct {
	ID            string            `json:"id"`
	Template      string            `json:"template"`
	Name          string            `json:"name"`
	TriggerEvent  string            `json:"triggerEvent"`
	Filter        map[string]string `json:"filter"`
	Action        string            `json:"action"`
	Enabled       bool              `json:"enabled"`
	RespectOptOut bool              `json:"respectOptOut"`
	UpdatedAt     string            `json:"updatedAt"`
}

func ruleOf(rule integrationDomain.AutomationRule) ruleDTO {
	filter := rule.Filter
	if filter == nil {
		filter = map[string]string{}
	}
	return ruleDTO{
		ID: rule.ID.String(), Template: rule.Template, Name: rule.Name,
		TriggerEvent: rule.TriggerEvent, Filter: filter, Action: rule.Action,
		Enabled: rule.Enabled, RespectOptOut: rule.RespectOptOut,
		UpdatedAt: rule.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}
}

type ruleInput struct {
	Template       string            `json:"template"`
	Name           string            `json:"name"`
	TriggerEvent   string            `json:"triggerEvent"`
	Filter         map[string]string `json:"filter"`
	Action         string            `json:"action"`
	RespectOptOut  *bool             `json:"respectOptOut"`
	IdempotencyKey string            `json:"idempotencyKey"`
}

// CreateRule creates a disabled-by-default template rule.
func (h *Handler) CreateRule(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in ruleInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	respect := true
	if in.RespectOptOut != nil {
		respect = *in.RespectOptOut
	}
	rule, err := h.svc.CreateRule(r.Context(), actor, access, integrationApp.RuleInput{
		Template: in.Template, Name: in.Name, TriggerEvent: in.TriggerEvent,
		Filter: in.Filter, Action: in.Action, RespectOptOut: respect,
		IdempotencyKey: in.IdempotencyKey,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{"scope": scopeOf(access), "rule": ruleOf(rule)})
}

// ListRules lists automation rules.
func (h *Handler) ListRules(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	rows, err := h.svc.ListRules(r.Context(), actor, access)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]ruleDTO, 0, len(rows))
	for _, rule := range rows {
		out = append(out, ruleOf(rule))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "rules": out})
}

// UpdateRule changes template, trigger, filter or action.
func (h *Handler) UpdateRule(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "ruleId"), "ruleId")
	if !ok {
		return
	}
	var in ruleInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	respect := true
	if in.RespectOptOut != nil {
		respect = *in.RespectOptOut
	}
	rule, err := h.svc.UpdateRule(r.Context(), actor, access, id, integrationApp.RuleInput{
		Template: in.Template, Name: in.Name, TriggerEvent: in.TriggerEvent,
		Filter: in.Filter, Action: in.Action, RespectOptOut: respect,
		IdempotencyKey: in.IdempotencyKey,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "rule": ruleOf(rule)})
}

// PreviewRule estimates recipients before enable.
func (h *Handler) PreviewRule(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "ruleId"), "ruleId")
	if !ok {
		return
	}
	preview, err := h.svc.PreviewRule(r.Context(), actor, access, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access),
		"preview": map[string]any{
			"template": preview.Template, "triggerEvent": preview.TriggerEvent,
			"estimatedCount": preview.EstimatedCount, "resolved": preview.Resolved, "note": preview.Note,
		},
	})
}

// EnableRule enables a rule explicitly after preview.
func (h *Handler) EnableRule(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "ruleId"), "ruleId")
	if !ok {
		return
	}
	rule, err := h.svc.SetRuleEnabled(r.Context(), actor, access, id, true)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "rule": ruleOf(rule)})
}

// DisableRule disables a rule.
func (h *Handler) DisableRule(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "ruleId"), "ruleId")
	if !ok {
		return
	}
	rule, err := h.svc.SetRuleEnabled(r.Context(), actor, access, id, false)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "rule": ruleOf(rule)})
}

type runDTO struct {
	ID        string `json:"id"`
	RuleID    string `json:"ruleId"`
	EventID   string `json:"eventId"`
	Status    string `json:"status"`
	Detail    string `json:"detail,omitempty"`
	CreatedAt string `json:"createdAt"`
}

func runOf(run integrationDomain.AutomationRun) runDTO {
	return runDTO{
		ID: run.ID.String(), RuleID: run.RuleID.String(), EventID: run.EventID,
		Status: run.Status, Detail: run.Detail,
		CreatedAt: run.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}
}

type runInput struct {
	EventID   string `json:"eventId"`
	Recipient string `json:"recipient"`
	OptedOut  bool   `json:"optedOut"`
}

// RecordRun records one automation execution for an event (idempotent).
func (h *Handler) RecordRun(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	ruleID, ok := parseUUID(w, r, chi.URLParam(r, "ruleId"), "ruleId")
	if !ok {
		return
	}
	var in runInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	result, err := h.svc.RecordRun(r.Context(), actor, access, ruleID, integrationApp.RunInput{
		EventID: in.EventID, Recipient: in.Recipient, OptedOut: in.OptedOut,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	status := http.StatusCreated
	if result.Duplicate {
		status = http.StatusOK
	}
	httpapi.WriteJSON(w, r, status, map[string]any{
		"scope": scopeOf(access), "run": runOf(result.Run), "duplicate": result.Duplicate,
	})
}

// ListRuns lists executions for a rule.
func (h *Handler) ListRuns(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	ruleID, ok := parseUUID(w, r, chi.URLParam(r, "ruleId"), "ruleId")
	if !ok {
		return
	}
	rows, err := h.svc.ListRuns(r.Context(), actor, access, ruleID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]runDTO, 0, len(rows))
	for _, run := range rows {
		out = append(out, runOf(run))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "runs": out})
}
