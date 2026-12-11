// Package http exposes the WP06 communication, reporting and certification use
// cases. Business rules live in the application/domain layers; handlers resolve
// verified scope, decode input and map results.
package http

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	engagementApp "github.com/dexotic/dexotic-lms/backend/internal/engagement/application"
	engagementDomain "github.com/dexotic/dexotic-lms/backend/internal/engagement/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/httpapi"
)

// Handler wires engagement use cases to HTTP.
type Handler struct {
	svc        *engagementApp.Service
	workspaces engagementApp.WorkspaceAccessor
}

// NewHandler builds the engagement transport.
func NewHandler(svc *engagementApp.Service, workspaces engagementApp.WorkspaceAccessor) *Handler {
	return &Handler{svc: svc, workspaces: workspaces}
}

// PublicRoutes mounts the anonymous certificate verification route.
func (h *Handler) PublicRoutes(r chi.Router) {
	r.Get("/certificates/verify/{token}", h.VerifyCertificate)
}

// TenantRoutes mounts authenticated engagement routes. Reading a calendar needs
// a learning grant; mutations enforce role policy in the application layer.
func (h *Handler) TenantRoutes(r chi.Router) {
	r.Get("/tenants/{tenantSlug}/learning/calendar", h.Calendar)
	r.Post("/tenants/{tenantSlug}/learning/announcements", h.SaveAnnouncement)
	r.Post("/tenants/{tenantSlug}/learning/announcements/{announcementId}/publish", h.PublishAnnouncement)

	r.Get("/tenants/{tenantSlug}/learning/certificates", h.Certificates)
	r.Post("/tenants/{tenantSlug}/learning/certificates", h.ChangeCertificate)
	r.Post("/tenants/{tenantSlug}/learning/certificate-templates", h.SaveCertificateTemplate)
	r.Get("/tenants/{tenantSlug}/learning/my-certificates", h.LearnerCertificates)

	r.Get("/tenants/{tenantSlug}/learning/notifications", h.Notifications)
	r.Post("/tenants/{tenantSlug}/learning/notifications/{notificationId}/read", h.MarkNotificationRead)
	r.Put("/tenants/{tenantSlug}/learning/notifications/preferences/{category}", h.UpdateNotificationPreference)

	r.Get("/tenants/{tenantSlug}/reports/catalog", h.ReportCatalog)
	r.Get("/tenants/{tenantSlug}/reports/exports", h.ExportJobs)
	r.Post("/tenants/{tenantSlug}/reports/exports", h.RequestExport)
}

func (h *Handler) requireAccess(w http.ResponseWriter, r *http.Request) (engagementApp.WorkspaceAccess, authn.Actor, bool) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return engagementApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	slug := chi.URLParam(r, "tenantSlug")
	if slug == "" {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "tenant slug required"))
		return engagementApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	access, err := h.workspaces.WorkspaceAccess(r.Context(), actor, slug)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return engagementApp.WorkspaceAccess{}, authn.Actor{}, false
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

func optionalBranch(w http.ResponseWriter, r *http.Request) (*uuid.UUID, bool) {
	raw := strings.TrimSpace(r.URL.Query().Get("branchId"))
	if raw == "" {
		return nil, true
	}
	id, err := uuid.Parse(raw)
	if err != nil || id == uuid.Nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid branch filter"))
		return nil, false
	}
	return &id, true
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

type scopeDTO struct {
	TenantName string `json:"tenantName"`
	Slug       string `json:"slug"`
	Preset     string `json:"preset"`
	Lifecycle  string `json:"lifecycle"`
	Role       string `json:"role"`
}

func scopeOf(a engagementApp.WorkspaceAccess) scopeDTO {
	return scopeDTO{TenantName: a.TenantName, Slug: a.TenantSlug, Preset: a.Preset, Lifecycle: a.Lifecycle, Role: a.Role}
}

type calendarEventDTO struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Type        string `json:"type"`
	StartsAt    string `json:"startsAt"`
	EndsAt      string `json:"endsAt"`
	Timezone    string `json:"timezone"`
	Status      string `json:"status"`
	CourseTitle string `json:"courseTitle,omitempty"`
	Note        string `json:"note,omitempty"`
}

type audienceOptionDTO struct {
	Value          string `json:"value"`
	RecipientCount int    `json:"recipientCount"`
}

type announcementDTO struct {
	ID          string  `json:"id"`
	Subject     string  `json:"subject"`
	Body        string  `json:"body"`
	Audience    string  `json:"audience"`
	Status      string  `json:"status"`
	ScheduledAt *string `json:"scheduledAt"`
	PublishedAt *string `json:"publishedAt"`
}

func announcementOf(a *engagementDomain.Announcement) *announcementDTO {
	if a == nil {
		return nil
	}
	return &announcementDTO{
		ID: a.ID.String(), Subject: a.Subject, Body: a.Body, Audience: a.Audience, Status: a.Status,
		ScheduledAt: timePtr(a.ScheduledAt), PublishedAt: timePtr(a.PublishedAt),
	}
}

type calendarDTO struct {
	Scope        scopeDTO            `json:"scope"`
	Events       []calendarEventDTO  `json:"events"`
	Announcement *announcementDTO    `json:"announcement"`
	Audiences    []audienceOptionDTO `json:"audiences"`
	Timezone     string              `json:"timezone"`
	From         string              `json:"from"`
	To           string              `json:"to"`
}

// Calendar returns derived events and the most recent draft announcement.
func (h *Handler) Calendar(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	branchID, ok := optionalBranch(w, r)
	if !ok {
		return
	}
	view, err := h.svc.Calendar(r.Context(), actor, access, branchID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	events := make([]calendarEventDTO, 0, len(view.Events))
	for _, e := range view.Events {
		events = append(events, calendarEventDTO{
			ID: e.ID.String(), Title: e.Title, Type: e.Type,
			StartsAt: timeRFC3339(e.StartsAt), EndsAt: timeRFC3339(e.EndsAt),
			Timezone: e.Timezone, Status: e.Status, CourseTitle: e.CourseTitle, Note: e.Note,
		})
	}
	audiences := make([]audienceOptionDTO, 0, len(view.Audiences))
	for _, a := range view.Audiences {
		audiences = append(audiences, audienceOptionDTO{Value: a.Value, RecipientCount: a.RecipientCount})
	}
	httpapi.WriteJSON(w, r, http.StatusOK, calendarDTO{
		Scope: scopeOf(access), Events: events, Announcement: announcementOf(view.Draft),
		Audiences: audiences, Timezone: view.TimeZone,
		From: timeRFC3339(view.From), To: timeRFC3339(view.To),
	})
}

type announcementInput struct {
	Subject     string  `json:"subject"`
	Body        string  `json:"body"`
	Audience    string  `json:"audience"`
	ScheduledAt *string `json:"scheduledAt"`
}

// SaveAnnouncement stores a draft. It never sends anything.
func (h *Handler) SaveAnnouncement(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in announcementInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	var scheduled *time.Time
	if in.ScheduledAt != nil && strings.TrimSpace(*in.ScheduledAt) != "" {
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(*in.ScheduledAt))
		if err != nil {
			httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "scheduledAt must be RFC3339"))
			return
		}
		scheduled = &parsed
	}
	saved, err := h.svc.SaveAnnouncement(r.Context(), actor, access, engagementApp.AnnouncementInput{
		Subject: in.Subject, Body: in.Body, Audience: in.Audience, ScheduledAt: scheduled,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{
		"scope": scopeOf(access), "announcement": announcementOf(saved),
	})
}

// PublishAnnouncement delivers an explicit in-app fan-out.
func (h *Handler) PublishAnnouncement(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "announcementId"), "announcementId")
	if !ok {
		return
	}
	result, err := h.svc.PublishAnnouncement(r.Context(), actor, access, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access), "status": result.Status, "recipients": result.Recipients,
	})
}

type certificateTemplateDTO struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Issuer         string   `json:"issuer"`
	Criteria       []string `json:"criteria"`
	ValidityMonths int      `json:"validityMonths"`
	Status         string   `json:"status"`
}

type certificateRowDTO struct {
	ID                string  `json:"id"`
	TemplateID        string  `json:"templateId"`
	LearnerName       string  `json:"learnerName"`
	OfferingTitle     string  `json:"offeringTitle"`
	BranchName        string  `json:"branchName"`
	CompletedAt       *string `json:"completedAt"`
	Eligibility       string  `json:"eligibility"`
	CertificateID     *string `json:"certificateId"`
	IssuedAt          *string `json:"issuedAt"`
	RevokedReason     string  `json:"revokedReason,omitempty"`
	CompletionPercent int     `json:"completionPercent"`
}

type certificatesDTO struct {
	Scope           scopeDTO                 `json:"scope"`
	Templates       []certificateTemplateDTO `json:"templates"`
	Rows            []certificateRowDTO      `json:"rows"`
	Counts          map[string]int           `json:"counts"`
	TemplateReady   bool                     `json:"templateReady"`
	IssueBlocked    string                   `json:"issueBlocked,omitempty"`
	RevokeNeedsText string                   `json:"revokeNeedsText"`
}

// Certificates returns the staff register.
func (h *Handler) Certificates(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	branchID, ok := optionalBranch(w, r)
	if !ok {
		return
	}
	view, err := h.svc.Certificates(r.Context(), actor, access, branchID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	templates := make([]certificateTemplateDTO, 0, len(view.Templates))
	for _, t := range view.Templates {
		criteria := t.Criteria
		if criteria == nil {
			criteria = []string{}
		}
		templates = append(templates, certificateTemplateDTO{
			ID: t.ID.String(), Name: t.Name, Issuer: t.Issuer, Criteria: criteria,
			ValidityMonths: t.ValidityMonths, Status: t.Status,
		})
	}
	rows := make([]certificateRowDTO, 0, len(view.Rows))
	for _, row := range view.Rows {
		rows = append(rows, certificateRowDTO{
			ID: row.ID, TemplateID: row.TemplateID, LearnerName: row.LearnerName,
			OfferingTitle: row.OfferingTitle, BranchName: row.BranchName,
			CompletedAt: timePtr(row.CompletedAt), Eligibility: row.Eligibility,
			CertificateID: row.CertificateID, IssuedAt: timePtr(row.IssuedAt),
			RevokedReason: row.RevokedReason, CompletionPercent: row.CompletionPercent,
		})
	}
	httpapi.WriteJSON(w, r, http.StatusOK, certificatesDTO{
		Scope: scopeOf(access), Templates: templates, Rows: rows, Counts: view.Counts,
		TemplateReady: view.TemplateReady, IssueBlocked: view.IssueBlocked,
		RevokeNeedsText: view.RevokeNeedsText,
	})
}

type certificateChangeInput struct {
	Intent string `json:"intent"`
	Reason string `json:"reason"`
}

// ChangeCertificate issues or revokes one credential.
func (h *Handler) ChangeCertificate(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in struct {
		RowID  string `json:"rowId"`
		Intent string `json:"intent"`
		Reason string `json:"reason"`
	}
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	rowID, ok := parseUUID(w, r, in.RowID, "rowId")
	if !ok {
		return
	}
	result, err := h.svc.ChangeCertificate(r.Context(), actor, access, engagementApp.CertificateChangeInput{
		RowID: rowID, Intent: in.Intent, Reason: in.Reason,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access), "rowId": rowID.String(), "certificateId": result.CertificateID.String(),
		"status": result.Status, "message": result.Message,
	})
}

type certificateTemplateInput struct {
	Name           string   `json:"name"`
	Issuer         string   `json:"issuer"`
	Criteria       []string `json:"criteria"`
	ValidityMonths int      `json:"validityMonths"`
}

// SaveCertificateTemplate creates the tenant's certificate authority record.
func (h *Handler) SaveCertificateTemplate(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in certificateTemplateInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	template, err := h.svc.SaveTemplate(r.Context(), actor, access, engagementApp.CertificateTemplateInput{
		Name: in.Name, Issuer: in.Issuer, Criteria: in.Criteria, ValidityMonths: in.ValidityMonths,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	criteria := template.Criteria
	if criteria == nil {
		criteria = []string{}
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{
		"scope": scopeOf(access),
		"template": certificateTemplateDTO{
			ID: template.ID.String(), Name: template.Name, Issuer: template.Issuer,
			Criteria: criteria, ValidityMonths: template.ValidityMonths, Status: template.Status,
		},
	})
}

type learnerCertificateDTO struct {
	ID                string  `json:"id"`
	CourseTitle       string  `json:"courseTitle"`
	State             string  `json:"state"`
	IssuedAt          *string `json:"issuedAt"`
	VerificationToken string  `json:"verificationToken,omitempty"`
	RevokedReason     string  `json:"revokedReason,omitempty"`
}

type learnerPendingDTO struct {
	OfferingID  string `json:"offeringId"`
	CourseTitle string `json:"courseTitle"`
}

type learnerCertificatesDTO struct {
	Scope        scopeDTO                `json:"scope"`
	Certificates []learnerCertificateDTO `json:"certificates"`
	Pending      []learnerPendingDTO     `json:"pending"`
	Policy       string                  `json:"policy"`
}

// LearnerCertificates returns the caller's own credentials.
func (h *Handler) LearnerCertificates(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	view, err := h.svc.LearnerCertificates(r.Context(), actor, access)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	certificates := make([]learnerCertificateDTO, 0, len(view.Certificates))
	for _, c := range view.Certificates {
		certificates = append(certificates, learnerCertificateDTO{
			ID: c.ID, CourseTitle: c.CourseTitle, State: c.State, IssuedAt: timePtr(c.IssuedAt),
			VerificationToken: c.VerificationToken, RevokedReason: c.RevokedReason,
		})
	}
	pending := make([]learnerPendingDTO, 0, len(view.Pending))
	for _, p := range view.Pending {
		pending = append(pending, learnerPendingDTO{OfferingID: p.OfferingID, CourseTitle: p.CourseTitle})
	}
	httpapi.WriteJSON(w, r, http.StatusOK, learnerCertificatesDTO{
		Scope: scopeOf(access), Certificates: certificates, Pending: pending, Policy: view.Policy,
	})
}

type notificationDTO struct {
	ID        string  `json:"id"`
	Title     string  `json:"title"`
	Body      string  `json:"body"`
	Category  string  `json:"category"`
	Href      string  `json:"href,omitempty"`
	ReadAt    *string `json:"readAt"`
	CreatedAt string  `json:"createdAt"`
}

type preferenceDTO struct {
	Category  string `json:"category"`
	InApp     bool   `json:"inApp"`
	Email     bool   `json:"email"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

type notificationsDTO struct {
	Scope         scopeDTO          `json:"scope"`
	Notifications []notificationDTO `json:"notifications"`
	Preferences   []preferenceDTO   `json:"preferences"`
	QuietHours    struct {
		From     string `json:"from"`
		To       string `json:"to"`
		TimeZone string `json:"timeZone"`
	} `json:"quietHours"`
}

// Notifications returns the caller's own messages and preferences.
func (h *Handler) Notifications(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	view, err := h.svc.Notifications(r.Context(), actor, access)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	items := make([]notificationDTO, 0, len(view.Notifications))
	for _, n := range view.Notifications {
		items = append(items, notificationDTO{
			ID: n.ID.String(), Title: n.Title, Body: n.Body, Category: n.Category,
			Href: n.Href, ReadAt: timePtr(n.ReadAt), CreatedAt: timeRFC3339(n.CreatedAt),
		})
	}
	prefs := make([]preferenceDTO, 0, len(view.Preferences))
	for _, p := range view.Preferences {
		updated := ""
		if !p.UpdatedAt.IsZero() {
			updated = timeRFC3339(p.UpdatedAt)
		}
		prefs = append(prefs, preferenceDTO{Category: p.Category, InApp: p.InApp, Email: p.Email, UpdatedAt: updated})
	}
	out := notificationsDTO{Scope: scopeOf(access), Notifications: items, Preferences: prefs}
	out.QuietHours.From = view.QuietHours.From
	out.QuietHours.To = view.QuietHours.To
	out.QuietHours.TimeZone = view.QuietHours.TimeZone
	httpapi.WriteJSON(w, r, http.StatusOK, out)
}

// MarkNotificationRead marks one of the caller's own notifications.
func (h *Handler) MarkNotificationRead(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "notificationId"), "notificationId")
	if !ok {
		return
	}
	if err := h.svc.MarkNotificationRead(r.Context(), actor, access, id); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "status": "read"})
}

type preferenceInput struct {
	InApp bool `json:"inApp"`
	Email bool `json:"email"`
}

// UpdateNotificationPreference stores the caller's channel choice.
func (h *Handler) UpdateNotificationPreference(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in preferenceInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	category := chi.URLParam(r, "category")
	if err := h.svc.UpdateNotificationPreference(r.Context(), actor, access, category, in.InApp, in.Email); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access), "category": category, "inApp": in.InApp, "email": in.Email,
	})
}

type reportDefinitionDTO struct {
	ID          string   `json:"id"`
	Label       string   `json:"label"`
	Description string   `json:"description"`
	Metric      string   `json:"metric"`
	Aggregation string   `json:"aggregation"`
	Period      string   `json:"period"`
	Exclusions  string   `json:"exclusions"`
	Unit        string   `json:"unit"`
	Value       *float64 `json:"value"`
	Note        string   `json:"note,omitempty"`
}

type reportCatalogDTO struct {
	Scope  scopeDTO `json:"scope"`
	Period struct {
		Label string `json:"label"`
		From  string `json:"from"`
		To    string `json:"to"`
	} `json:"period"`
	Definitions []reportDefinitionDTO `json:"definitions"`
}

// ReportCatalog returns scoped measurements; unmeasured reports stay null.
func (h *Handler) ReportCatalog(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	branchID, ok := optionalBranch(w, r)
	if !ok {
		return
	}
	view, err := h.svc.ReportCatalog(r.Context(), actor, access, branchID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	defs := make([]reportDefinitionDTO, 0, len(view.Definitions))
	for _, m := range view.Definitions {
		defs = append(defs, reportDefinitionDTO{
			ID: m.Definition.ID, Label: m.Definition.Label, Description: m.Definition.Description,
			Metric: m.Definition.Metric, Aggregation: m.Definition.Aggregation,
			Period: m.Definition.Period, Exclusions: m.Definition.Exclusions, Unit: m.Definition.Unit,
			Value: m.Value, Note: m.Note,
		})
	}
	out := reportCatalogDTO{Scope: scopeOf(access), Definitions: defs}
	out.Period.Label = view.PeriodLabel
	out.Period.From = timeRFC3339(view.From)
	out.Period.To = timeRFC3339(view.To)
	httpapi.WriteJSON(w, r, http.StatusOK, out)
}

type exportJobDTO struct {
	ID              string  `json:"id"`
	DefinitionID    string  `json:"definitionId"`
	DefinitionLabel string  `json:"definitionLabel"`
	Format          string  `json:"format"`
	State           string  `json:"state"`
	RowCount        int     `json:"rowCount"`
	RequestedBy     string  `json:"requestedBy,omitempty"`
	RequestedAt     string  `json:"requestedAt"`
	CompletedAt     *string `json:"completedAt"`
	ExpiresAt       *string `json:"expiresAt"`
	Error           string  `json:"error,omitempty"`
}

type exportJobsDTO struct {
	Scope       scopeDTO              `json:"scope"`
	Jobs        []exportJobDTO        `json:"jobs"`
	Definitions []reportDefinitionDTO `json:"definitions"`
}

// ExportJobs lists scoped jobs. No file exists until a worker is connected.
func (h *Handler) ExportJobs(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	view, err := h.svc.ExportJobs(r.Context(), actor, access)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	jobs := make([]exportJobDTO, 0, len(view.Jobs))
	for _, j := range view.Jobs {
		jobs = append(jobs, exportJobDTO{
			ID: j.ID.String(), DefinitionID: j.DefinitionID, DefinitionLabel: j.DefinitionLabel,
			Format: j.Format, State: j.State, RowCount: j.RowCount, RequestedBy: j.RequestedBy,
			RequestedAt: timeRFC3339(j.RequestedAt), CompletedAt: timePtr(j.CompletedAt),
			ExpiresAt: timePtr(j.ExpiresAt), Error: j.Error,
		})
	}
	defs := make([]reportDefinitionDTO, 0, len(view.Definitions))
	for _, d := range view.Definitions {
		defs = append(defs, reportDefinitionDTO{
			ID: d.ID, Label: d.Label, Description: d.Description, Metric: d.Metric,
			Aggregation: d.Aggregation, Period: d.Period, Exclusions: d.Exclusions, Unit: d.Unit,
		})
	}
	httpapi.WriteJSON(w, r, http.StatusOK, exportJobsDTO{Scope: scopeOf(access), Jobs: jobs, Definitions: defs})
}

type exportRequestInput struct {
	DefinitionID string `json:"definitionId"`
	Format       string `json:"format"`
}

// RequestExport queues an idempotent export job.
func (h *Handler) RequestExport(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in exportRequestInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	result, err := h.svc.RequestExport(r.Context(), actor, access, in.DefinitionID, in.Format)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	status := http.StatusOK
	if result.Created {
		status = http.StatusCreated
	}
	httpapi.WriteJSON(w, r, status, map[string]any{
		"scope": scopeOf(access), "jobId": result.JobID.String(), "definitionId": result.DefinitionID, "format": result.Format,
		"created": result.Created, "status": result.Status, "message": result.Message,
	})
}

type verificationDTO struct {
	State       string  `json:"state"`
	HolderName  *string `json:"holderName"`
	CourseTitle *string `json:"courseTitle"`
	Issuer      *string `json:"issuer"`
	IssuedAt    *string `json:"issuedAt"`
	ExpiresAt   *string `json:"expiresAt"`
}

// VerifyCertificate is the anonymous verification route.
func (h *Handler) VerifyCertificate(w http.ResponseWriter, r *http.Request) {
	token := chi.URLParam(r, "token")
	public, err := h.svc.VerifyCertificate(r.Context(), token)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := verificationDTO{State: public.State}
	if public.Found {
		out.HolderName = &public.HolderName
		out.CourseTitle = &public.CourseTitle
		out.Issuer = &public.Issuer
		out.IssuedAt = timePtr(public.IssuedAt)
		out.ExpiresAt = timePtr(public.ExpiresAt)
	}
	httpapi.WriteJSON(w, r, http.StatusOK, out)
}
