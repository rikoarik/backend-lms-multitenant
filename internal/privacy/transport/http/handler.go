// Package http exposes the WP14 privacy, support and incident use cases.
// Business rules live in the application/domain layers; handlers resolve
// verified scope, decode input and map results. Routes are provisional and
// are mounted by the lead in apps/api/main.go; this package only declares
// TenantRoutes and PlatformRoutes. Tenant reads of security incidents are
// never served; the platform console is the only incident surface.
package http

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	privacyApp "github.com/dexotic/dexotic-lms/internal/privacy/application"
	privacyDomain "github.com/dexotic/dexotic-lms/internal/privacy/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/httpapi"
	"github.com/dexotic/dexotic-lms/internal/shared/platformaccess"
)

// Handler wires privacy use cases to HTTP.
type Handler struct {
	svc        *privacyApp.Service
	workspaces privacyApp.WorkspaceAccessor
}

// NewHandler builds the privacy transport.
func NewHandler(svc *privacyApp.Service, workspaces privacyApp.WorkspaceAccessor) *Handler {
	return &Handler{svc: svc, workspaces: workspaces}
}

// TenantRoutes mounts authenticated tenant routes. Membership and role are
// resolved from the slug through the tenancy module for every request.
func (h *Handler) TenantRoutes(r chi.Router) {
	r.Post("/tenants/{tenantSlug}/privacy/requests", h.CreateRequest)
	r.Get("/tenants/{tenantSlug}/privacy/requests", h.ListRequests)
	r.Get("/tenants/{tenantSlug}/privacy/requests/{requestId}", h.GetRequest)
	r.Post("/tenants/{tenantSlug}/privacy/requests/{requestId}/verify", h.VerifyRequest)
	r.Post("/tenants/{tenantSlug}/privacy/requests/{requestId}/execute", h.ExecuteRequest)

	r.Post("/tenants/{tenantSlug}/privacy/legal-holds", h.CreateHold)
	r.Get("/tenants/{tenantSlug}/privacy/legal-holds", h.ListHolds)
	r.Post("/tenants/{tenantSlug}/privacy/legal-holds/{holdId}/revoke", h.RevokeHold)

	r.Get("/tenants/{tenantSlug}/privacy/retention-policies", h.RetentionPolicies)
	r.Put("/tenants/{tenantSlug}/privacy/retention-policies/{category}", h.UpdateRetention)

	r.Post("/tenants/{tenantSlug}/support/tickets", h.CreateTicket)
	r.Get("/tenants/{tenantSlug}/support/tickets", h.ListTickets)
	r.Get("/tenants/{tenantSlug}/support/tickets/{ticketId}", h.GetTicket)
	r.Post("/tenants/{tenantSlug}/support/tickets/{ticketId}/reply", h.ReplyTicket)
	r.Post("/tenants/{tenantSlug}/support/tickets/{ticketId}/close", h.CloseTicket)

	r.Post("/tenants/{tenantSlug}/abuse-reports", h.CreateAbuseReport)
	r.Get("/tenants/{tenantSlug}/abuse-reports", h.ListAbuseReports)
	r.Post("/tenants/{tenantSlug}/abuse-reports/{reportId}/triage", h.TriageAbuse)
	r.Post("/tenants/{tenantSlug}/abuse-reports/{reportId}/appeal", h.AppealAbuse)
}

// PlatformRoutes mounts platform-scoped incident routes. The caller must
// apply the platform operator policy; this handler additionally requires an
// actor.
func (h *Handler) PlatformRoutes(r chi.Router) {
	r.Post("/platform/security-incidents", h.CreateIncident)
	r.Get("/platform/security-incidents", h.ListIncidents)
	r.Get("/platform/security-incidents/{incidentId}", h.GetIncident)
	r.Post("/platform/security-incidents/{incidentId}/contain", h.ContainIncident)
	r.Post("/platform/security-incidents/{incidentId}/resolve", h.ResolveIncident)
	r.Post("/platform/security-incidents/{incidentId}/access", h.RecordIncidentAccess)

	// PL-07 support case queue. Read-only in this build: the support-grant
	// approval model needs the G1 platform role decision (ADR-004), so no write
	// route is exposed and the payload advertises no write grant.
	r.Get("/platform/support/cases", h.ListPlatformCases)
	r.Get("/platform/support/cases/{caseId}", h.GetPlatformCase)
}

func (h *Handler) requireAccess(w http.ResponseWriter, r *http.Request) (privacyApp.WorkspaceAccess, authn.Actor, bool) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return privacyApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	slug := chi.URLParam(r, "tenantSlug")
	if slug == "" {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "tenant slug required"))
		return privacyApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	access, err := h.workspaces.WorkspaceAccess(r.Context(), actor, slug)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return privacyApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	return access, actor, true
}

func (h *Handler) requirePlatform(w http.ResponseWriter, r *http.Request) (authn.Actor, bool) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return authn.Actor{}, false
	}
	return actor, true
}

func parseID(w http.ResponseWriter, r *http.Request, raw, field string) (uuid.UUID, bool) {
	id, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil || id == uuid.Nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, field+" must be a valid id"))
		return uuid.Nil, false
	}
	return id, true
}

func optID(raw string) (*uuid.UUID, bool, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, true, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil || id == uuid.Nil {
		return nil, false, apperror.New(apperror.CodeValidation, "invalid subject id")
	}
	return &id, true, nil
}

// queryInt reads a bounded positive integer query parameter. An invalid or
// absent value falls back to the default instead of failing the read: the limit
// is a read convenience, not a business rule.
func queryInt(r *http.Request, key string, fallback int) int {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}

func timeRFC3339(t time.Time) string { return t.UTC().Format(time.RFC3339) }
func timePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

// ---------------------------------------------------------------------------
// DTOs
// ---------------------------------------------------------------------------

type requestInput struct {
	Kind           string  `json:"kind"`
	SubjectUserID  string  `json:"subjectUserId"`
	IdempotencyKey string  `json:"idempotencyKey"`
	Note           *string `json:"note"`
}

type verifyInput struct {
	Decision         string  `json:"decision"`
	Method           *string `json:"method"`
	GuardianEvidence *string `json:"guardianEvidence"`
	Reason           *string `json:"reason"`
}

func strVal(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func requestDTO(r privacyDomain.PrivacyRequest) map[string]any {
	return map[string]any{
		"id": r.ID.String(), "kind": r.Kind, "state": r.State,
		"subjectUserId": r.SubjectUserID.String(), "idempotencyKey": r.IdempotencyKey,
		"requestedBy":  r.RequestedBy.String(),
		"verifiedAt":   timePtr(r.VerifiedAt),
		"verifiedBy":   uuidPtr(r.VerifiedBy),
		"executedAt":   timePtr(r.ExecutedAt),
		"exportJobRef": r.ExportJobRef, "note": r.Note,
		"createdAt": timeRFC3339(r.CreatedAt), "updatedAt": timeRFC3339(r.UpdatedAt),
	}
}

func uuidPtr(id *uuid.UUID) *string {
	if id == nil {
		return nil
	}
	s := id.String()
	return &s
}

func eventDTO(e privacyDomain.PrivacyRequestEvent) map[string]any {
	return map[string]any{
		"id": e.ID.String(), "fromState": e.FromState, "toState": e.ToState,
		"actorId": uuidPtr(e.ActorID), "reason": e.Reason,
		"createdAt": timeRFC3339(e.CreatedAt),
	}
}

func holdDTO(h privacyDomain.LegalHold) map[string]any {
	return map[string]any{
		"id": h.ID.String(), "scope": h.Scope,
		"subjectUserId": uuidPtr(h.SubjectUserID), "reason": h.Reason, "active": h.Active,
		"createdBy": uuidPtr(h.CreatedBy), "revokedBy": uuidPtr(h.RevokedBy),
		"revokeReason": h.RevokeReason,
		"createdAt":    timeRFC3339(h.CreatedAt),
		"revokedAt":    timePtr(h.RevokedAt),
	}
}

func ticketDTO(t privacyDomain.SupportTicket) map[string]any {
	return map[string]any{
		"id": t.ID.String(), "requesterId": t.RequesterID.String(),
		"subject": t.Subject, "state": t.State, "idempotencyKey": t.IdempotencyKey,
		"createdAt": timeRFC3339(t.CreatedAt), "updatedAt": timeRFC3339(t.UpdatedAt),
	}
}

func ticketEventDTO(e privacyDomain.SupportTicketEvent) map[string]any {
	return map[string]any{
		"id": e.ID.String(), "kind": e.Kind, "body": e.Body,
		"fromState": e.FromState, "toState": e.ToState,
		"actorId": uuidPtr(e.ActorID), "createdAt": timeRFC3339(e.CreatedAt),
	}
}

func abuseDTO(r privacyDomain.AbuseReport) map[string]any {
	return map[string]any{
		"id": r.ID.String(), "reporterId": r.ReporterID.String(),
		"targetType": r.TargetType, "targetId": r.TargetID.String(),
		"reasonCode": r.ReasonCode, "note": r.Note, "state": r.State,
		"actionNote": r.ActionNote, "appealCount": r.AppealCount,
		"appealReason": r.AppealReason, "appealedBy": uuidPtr(r.AppealedBy),
		"appealedAt": timePtr(r.AppealedAt),
		"createdAt":  timeRFC3339(r.CreatedAt), "updatedAt": timeRFC3339(r.UpdatedAt),
	}
}

func incidentDTO(i privacyDomain.SecurityIncident) map[string]any {
	return map[string]any{
		"id": i.ID.String(), "tenantId": uuidPtr(i.TenantID),
		"title": i.Title, "severity": i.Severity, "state": i.State,
		"summary": i.Summary, "accessReason": i.AccessReason,
		"accessBy": uuidPtr(i.AccessBy), "accessedAt": timePtr(i.AccessedAt),
		"createdBy": uuidPtr(i.CreatedBy),
		"createdAt": timeRFC3339(i.CreatedAt), "updatedAt": timeRFC3339(i.UpdatedAt),
	}
}

// ---------------------------------------------------------------------------
// Privacy requests
// ---------------------------------------------------------------------------

// CreateRequest opens a data-subject request.
func (h *Handler) CreateRequest(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in requestInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	subject, good, err := optID(in.SubjectUserID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if !good || subject == nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "subjectUserId must be a valid id"))
		return
	}
	row, err := h.svc.CreateRequest(r.Context(), actor, access, privacyApp.CreateRequestInput{
		Kind: in.Kind, SubjectUserID: *subject, IdempotencyKey: in.IdempotencyKey, Note: strVal(in.Note),
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, requestDTO(*row))
}

// ListRequests returns requests in the tenant.
func (h *Handler) ListRequests(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	rows, err := h.svc.ListRequests(r.Context(), actor, access, r.URL.Query().Get("state"), 100)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, requestDTO(row))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, out)
}

// GetRequest returns one request plus its history.
func (h *Handler) GetRequest(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, good := parseID(w, r, chi.URLParam(r, "requestId"), "requestId")
	if !good {
		return
	}
	row, events, err := h.svc.GetRequest(r.Context(), actor, access, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	history := make([]map[string]any, 0, len(events))
	for _, e := range events {
		history = append(history, eventDTO(e))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"request": requestDTO(*row), "events": history})
}

// VerifyRequest walks the verification workflow.
func (h *Handler) VerifyRequest(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, good := parseID(w, r, chi.URLParam(r, "requestId"), "requestId")
	if !good {
		return
	}
	var in verifyInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	row, err := h.svc.VerifyRequest(r.Context(), actor, access, id, privacyApp.VerifyInput{
		Decision: in.Decision, Method: strVal(in.Method),
		GuardianEvidence: strVal(in.GuardianEvidence), Reason: strVal(in.Reason),
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, requestDTO(*row))
}

// ExecuteRequest runs the verified request.
func (h *Handler) ExecuteRequest(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, good := parseID(w, r, chi.URLParam(r, "requestId"), "requestId")
	if !good {
		return
	}
	row, err := h.svc.ExecuteRequest(r.Context(), actor, access, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, requestDTO(*row))
}

// ---------------------------------------------------------------------------
// Legal holds
// ---------------------------------------------------------------------------

type holdInput struct {
	Scope         string  `json:"scope"`
	SubjectUserID *string `json:"subjectUserId"`
	Reason        string  `json:"reason"`
}

// CreateHold places a legal hold.
func (h *Handler) CreateHold(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in holdInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	var subject *uuid.UUID
	if in.SubjectUserID != nil {
		id, good, err := optID(*in.SubjectUserID)
		if err != nil || !good {
			httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid subject id"))
			return
		}
		subject = id
	}
	row, err := h.svc.CreateHold(r.Context(), actor, access, privacyApp.CreateHoldInput{
		Scope: in.Scope, SubjectUserID: subject, Reason: in.Reason,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, holdDTO(*row))
}

// ListHolds returns holds in the tenant.
func (h *Handler) ListHolds(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	rows, err := h.svc.ListHolds(r.Context(), actor, access)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, holdDTO(row))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, out)
}

type revokeInput struct {
	Reason string `json:"reason"`
}

// RevokeHold revokes a hold with a reason.
func (h *Handler) RevokeHold(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, good := parseID(w, r, chi.URLParam(r, "holdId"), "holdId")
	if !good {
		return
	}
	var in revokeInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	row, err := h.svc.RevokeHold(r.Context(), actor, access, id, in.Reason)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, holdDTO(*row))
}

// ---------------------------------------------------------------------------
// Retention policies
// ---------------------------------------------------------------------------

// RetentionPolicies returns the effective retention per category.
func (h *Handler) RetentionPolicies(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	view, err := h.svc.RetentionView(r.Context(), actor, access)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, view)
}

type retentionInput struct {
	RetentionDays int `json:"retentionDays"`
}

// UpdateRetention narrows one retention category.
func (h *Handler) UpdateRetention(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in retentionInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	row, err := h.svc.UpdateRetention(r.Context(), actor, access, chi.URLParam(r, "category"), in.RetentionDays)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"dataCategory": row.DataCategory, "retentionDays": row.RetentionDays,
		"updatedAt": timeRFC3339(row.UpdatedAt),
	})
}

// ---------------------------------------------------------------------------
// Support tickets
// ---------------------------------------------------------------------------

type ticketInput struct {
	Subject        string `json:"subject"`
	Body           string `json:"body"`
	IdempotencyKey string `json:"idempotencyKey"`
}

// CreateTicket opens a support ticket.
func (h *Handler) CreateTicket(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in ticketInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	row, err := h.svc.CreateTicket(r.Context(), actor, access, privacyApp.CreateTicketInput{
		Subject: in.Subject, Body: in.Body, IdempotencyKey: in.IdempotencyKey,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, ticketDTO(*row))
}

// ListTickets returns cases in the tenant.
func (h *Handler) ListTickets(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	rows, err := h.svc.ListTickets(r.Context(), actor, access, r.URL.Query().Get("state"), 100)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, ticketDTO(row))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, out)
}

// GetTicket returns one case plus its visible history.
func (h *Handler) GetTicket(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, good := parseID(w, r, chi.URLParam(r, "ticketId"), "ticketId")
	if !good {
		return
	}
	row, events, err := h.svc.GetTicket(r.Context(), actor, access, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	history := make([]map[string]any, 0, len(events))
	for _, e := range events {
		history = append(history, ticketEventDTO(e))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"ticket": ticketDTO(*row), "events": history})
}

type replyInput struct {
	Body     string `json:"body"`
	Internal *bool  `json:"internal"`
}

// ReplyTicket appends a reply or internal note.
func (h *Handler) ReplyTicket(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, good := parseID(w, r, chi.URLParam(r, "ticketId"), "ticketId")
	if !good {
		return
	}
	var in replyInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	internal := false
	if in.Internal != nil {
		internal = *in.Internal
	}
	row, err := h.svc.ReplyTicket(r.Context(), actor, access, id, privacyApp.ReplyInput{Body: in.Body, Internal: internal})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, ticketDTO(*row))
}

// CloseTicket closes a case.
func (h *Handler) CloseTicket(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, good := parseID(w, r, chi.URLParam(r, "ticketId"), "ticketId")
	if !good {
		return
	}
	row, err := h.svc.CloseTicket(r.Context(), actor, access, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, ticketDTO(*row))
}

// ---------------------------------------------------------------------------
// Abuse reports
// ---------------------------------------------------------------------------

type abuseInput struct {
	TargetType string  `json:"targetType"`
	TargetID   string  `json:"targetId"`
	ReasonCode string  `json:"reasonCode"`
	Note       *string `json:"note"`
}

// CreateAbuseReport files an abuse report.
func (h *Handler) CreateAbuseReport(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in abuseInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	target, good := parseID(w, r, in.TargetID, "targetId")
	if !good {
		return
	}
	row, err := h.svc.CreateAbuseReport(r.Context(), actor, access, privacyApp.CreateAbuseInput{
		TargetType: in.TargetType, TargetID: target, ReasonCode: in.ReasonCode, Note: strVal(in.Note),
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, abuseDTO(*row))
}

// ListAbuseReports returns reports in the tenant.
func (h *Handler) ListAbuseReports(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	rows, err := h.svc.ListAbuseReports(r.Context(), actor, access, r.URL.Query().Get("state"), 100)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, abuseDTO(row))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, out)
}

type triageInput struct {
	To         string  `json:"to"`
	ActionNote *string `json:"actionNote"`
}

// TriageAbuse moves a report along its state graph.
func (h *Handler) TriageAbuse(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, good := parseID(w, r, chi.URLParam(r, "reportId"), "reportId")
	if !good {
		return
	}
	var in triageInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	row, err := h.svc.TriageAbuse(r.Context(), actor, access, id, privacyApp.TriageInput{To: in.To, ActionNote: strVal(in.ActionNote)})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, abuseDTO(*row))
}

type appealInput struct {
	Reason string `json:"reason"`
}

// AppealAbuse reopens a decided report for re-review.
func (h *Handler) AppealAbuse(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, good := parseID(w, r, chi.URLParam(r, "reportId"), "reportId")
	if !good {
		return
	}
	var in appealInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	row, err := h.svc.AppealAbuse(r.Context(), actor, access, id, in.Reason)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, abuseDTO(*row))
}

// ---------------------------------------------------------------------------
// Platform support case queue (PL-07)
// ---------------------------------------------------------------------------

type platformCaseDTO struct {
	ID         string `json:"id"`
	TenantID   string `json:"tenantId"`
	TenantName string `json:"tenantName"`
	TenantSlug string `json:"tenantSlug"`
	Subject    string `json:"subject"`
	Severity   string `json:"severity"`
	Status     string `json:"status"`
	Assignee   string `json:"assignee"`
	OpenedAt   string `json:"openedAt"`
	UpdatedAt  string `json:"updatedAt"`
	// Summary is only set on the single-case read; the queue carries metadata
	// only.
	Summary *string `json:"summary,omitempty"`
}

func toPlatformCaseDTO(c privacyDomain.SupportCase, summary *string) platformCaseDTO {
	return platformCaseDTO{
		ID: c.TicketID.String(), TenantID: c.TenantID.String(),
		TenantName: c.TenantName, TenantSlug: c.TenantSlug,
		Subject: c.Subject, Severity: c.Severity, Status: c.Status(),
		Assignee: c.AssigneeName,
		OpenedAt: timeRFC3339(c.OpenedAt), UpdatedAt: timeRFC3339(c.UpdatedAt),
		Summary: summary,
	}
}

type platformAuditDTO struct {
	ID     string `json:"id"`
	Actor  string `json:"actor"`
	Action string `json:"action"`
	Target string `json:"target"`
	Reason string `json:"reason"`
	At     string `json:"at"`
}

func toPlatformAuditDTO(e privacyDomain.PlatformAuditEntry) platformAuditDTO {
	actor := e.Actor
	if actor == "" {
		actor = "System"
	}
	return platformAuditDTO{
		ID: e.ID.String(), Actor: actor, Action: e.Action,
		Target: e.Target, Reason: e.Reason, At: timeRFC3339(e.At),
	}
}

// platformReadOnlyAccess reports the capabilities the support surface actually
// enforces: none are writable in this build, so every write grant is false.
// The client disables the action instead of guessing.
func platformReadOnlyAccess() platformaccess.Access {
	return platformaccess.Operator(platformaccess.Grants{})
}

// ListPlatformCases returns the cross-tenant support queue plus recent platform
// audit rows. It never reads learner rows, tenant messages, media or AI content.
func (h *Handler) ListPlatformCases(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requirePlatform(w, r)
	if !ok {
		return
	}
	cases, err := h.svc.ListPlatformCases(
		r.Context(), actor,
		r.URL.Query().Get("status"), r.URL.Query().Get("severity"),
		queryInt(r, "limit", 50),
	)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	audit, err := h.svc.PlatformAudit(r.Context(), actor, 50)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	items := make([]platformCaseDTO, 0, len(cases))
	for _, c := range cases {
		items = append(items, toPlatformCaseDTO(c, nil))
	}
	events := make([]platformAuditDTO, 0, len(audit))
	for _, e := range audit {
		events = append(events, toPlatformAuditDTO(e))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"asOf":   timeRFC3339(time.Now().UTC()),
		"access": platformReadOnlyAccess(),
		"cases":  items,
		"audit":  events,
	})
}

// GetPlatformCase returns one case and its support-authored summary.
func (h *Handler) GetPlatformCase(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requirePlatform(w, r)
	if !ok {
		return
	}
	id, good := parseID(w, r, chi.URLParam(r, "caseId"), "caseId")
	if !good {
		return
	}
	row, summary, err := h.svc.GetPlatformCase(r.Context(), actor, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"asOf":   timeRFC3339(time.Now().UTC()),
		"access": platformReadOnlyAccess(),
		"case":   toPlatformCaseDTO(*row, &summary),
	})
}

// ---------------------------------------------------------------------------
// Security incidents (platform)
// ---------------------------------------------------------------------------

type incidentInput struct {
	TenantID *string `json:"tenantId"`
	Title    string  `json:"title"`
	Severity string  `json:"severity"`
	Summary  *string `json:"summary"`
}

// CreateIncident opens a platform security incident.
func (h *Handler) CreateIncident(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requirePlatform(w, r)
	if !ok {
		return
	}
	var in incidentInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	var tenant *uuid.UUID
	if in.TenantID != nil {
		id, good, err := optID(*in.TenantID)
		if err != nil || !good {
			httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid tenant id"))
			return
		}
		tenant = id
	}
	row, err := h.svc.CreateIncident(r.Context(), actor, privacyApp.CreateIncidentInput{
		TenantID: tenant, Title: in.Title, Severity: in.Severity, Summary: strVal(in.Summary),
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, incidentDTO(*row))
}

// ListIncidents returns platform incidents.
func (h *Handler) ListIncidents(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requirePlatform(w, r)
	if !ok {
		return
	}
	var tenant *uuid.UUID
	if raw := strings.TrimSpace(r.URL.Query().Get("tenantId")); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil || id == uuid.Nil {
			httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid tenant id"))
			return
		}
		tenant = &id
	}
	rows, err := h.svc.ListIncidents(r.Context(), actor, tenant, r.URL.Query().Get("state"), 100)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, incidentDTO(row))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, out)
}

// GetIncident returns one platform incident.
func (h *Handler) GetIncident(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requirePlatform(w, r)
	if !ok {
		return
	}
	id, good := parseID(w, r, chi.URLParam(r, "incidentId"), "incidentId")
	if !good {
		return
	}
	row, err := h.svc.GetIncident(r.Context(), actor, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, incidentDTO(*row))
}

// ContainIncident moves a platform incident to contained.
func (h *Handler) ContainIncident(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requirePlatform(w, r)
	if !ok {
		return
	}
	id, good := parseID(w, r, chi.URLParam(r, "incidentId"), "incidentId")
	if !good {
		return
	}
	row, err := h.svc.ContainIncident(r.Context(), actor, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, incidentDTO(*row))
}

// ResolveIncident moves a contained incident to resolved.
func (h *Handler) ResolveIncident(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requirePlatform(w, r)
	if !ok {
		return
	}
	id, good := parseID(w, r, chi.URLParam(r, "incidentId"), "incidentId")
	if !good {
		return
	}
	row, err := h.svc.ResolveIncident(r.Context(), actor, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, incidentDTO(*row))
}

type accessInput struct {
	Reason string `json:"reason"`
}

// RecordIncidentAccess records break-glass/support access on the row.
func (h *Handler) RecordIncidentAccess(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.requirePlatform(w, r)
	if !ok {
		return
	}
	id, good := parseID(w, r, chi.URLParam(r, "incidentId"), "incidentId")
	if !good {
		return
	}
	var in accessInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	row, err := h.svc.RecordIncidentAccess(r.Context(), actor, id, in.Reason)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, incidentDTO(*row))
}
