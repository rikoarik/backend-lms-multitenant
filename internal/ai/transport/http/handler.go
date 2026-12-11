// Package http exposes the WP09 AI policy, authoring, tutor, usage and feedback
// use cases. Business rules live in application/domain; handlers resolve
// verified scope, decode input and map results.
package http

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	aiApp "github.com/dexotic/dexotic-lms/internal/ai/application"
	aiDomain "github.com/dexotic/dexotic-lms/internal/ai/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/httpapi"
)

// Handler wires AI use cases to HTTP.
type Handler struct {
	svc        *aiApp.Service
	workspaces aiApp.WorkspaceAccessor
}

// NewHandler builds the AI transport.
func NewHandler(svc *aiApp.Service, workspaces aiApp.WorkspaceAccessor) *Handler {
	return &Handler{svc: svc, workspaces: workspaces}
}

// TenantRoutes mounts authenticated AI routes under the shared tenant envelope.
// There is deliberately no publish, grade, billing or permission route.
func (h *Handler) TenantRoutes(r chi.Router) {
	r.Get("/tenants/{tenantSlug}/ai/policy", h.Policy)
	r.Put("/tenants/{tenantSlug}/ai/policy", h.UpdatePolicy)
	r.Patch("/tenants/{tenantSlug}/ai/policy", h.UpdateRetention)
	r.Post("/tenants/{tenantSlug}/ai/authoring/courses", h.AuthorCourseDraft)
	r.Post("/tenants/{tenantSlug}/ai/authoring/questions", h.AuthorQuestionDraft)
	r.Post("/tenants/{tenantSlug}/ai/tutor", h.Tutor)
	r.Get("/tenants/{tenantSlug}/ai/usage", h.Usage)
	r.Post("/tenants/{tenantSlug}/ai/feedback", h.Feedback)
	r.Get("/tenants/{tenantSlug}/ai/consent", h.Consents)
	r.Post("/tenants/{tenantSlug}/ai/consent", h.SetConsent)
}

func (h *Handler) requireAccess(w http.ResponseWriter, r *http.Request) (aiApp.WorkspaceAccess, authn.Actor, bool) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return aiApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	slug := chi.URLParam(r, "tenantSlug")
	if slug == "" {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "tenant slug required"))
		return aiApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	access, err := h.workspaces.WorkspaceAccess(r.Context(), actor, slug)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return aiApp.WorkspaceAccess{}, authn.Actor{}, false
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

func timeRFC3339(t time.Time) string { return t.UTC().Format(time.RFC3339) }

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

func scopeOf(a aiApp.WorkspaceAccess) scopeDTO {
	return scopeDTO{TenantName: a.TenantName, Slug: a.TenantSlug, Preset: a.Preset, Lifecycle: a.Lifecycle, Role: a.Role}
}

type policyDTO struct {
	Enabled               bool     `json:"enabled"`
	AllowedModels         []string `json:"allowedModels"`
	DefaultModel          string   `json:"defaultModel"`
	RetentionDays         int      `json:"retentionDays"`
	TutorInstructions     string   `json:"tutorInstructions"`
	AuthoringInstructions string   `json:"authoringInstructions"`
	UpdatedAt             string   `json:"updatedAt"`
}

func policyOf(p aiDomain.Policy) policyDTO {
	models := p.AllowedModels
	if models == nil {
		models = []string{}
	}
	updated := ""
	if !p.UpdatedAt.IsZero() {
		updated = timeRFC3339(p.UpdatedAt)
	}
	return policyDTO{
		Enabled: p.Enabled, AllowedModels: models, DefaultModel: p.DefaultModel,
		RetentionDays: p.RetentionDays, TutorInstructions: p.TutorInstructions,
		AuthoringInstructions: p.AuthoringInstructions, UpdatedAt: updated,
	}
}

// Policy returns the tenant AI policy.
func (h *Handler) Policy(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	policy, err := h.svc.Policy(r.Context(), actor, access)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access), "policy": policyOf(policy),
	})
}

type consentDTO struct {
	Feature       string  `json:"feature"`
	Granted       bool    `json:"granted"`
	NoticeVersion string  `json:"noticeVersion"`
	GrantedAt     *string `json:"grantedAt,omitempty"`
	RevokedAt     *string `json:"revokedAt,omitempty"`
	UpdatedAt     *string `json:"updatedAt,omitempty"`
}

func toConsentDTO(c aiDomain.Consent) consentDTO {
	dto := consentDTO{Feature: c.Feature, Granted: c.Granted, NoticeVersion: c.NoticeVersion}
	if c.GrantedAt != nil {
		at := c.GrantedAt.UTC().Format(time.RFC3339)
		dto.GrantedAt = &at
	}
	if c.RevokedAt != nil {
		at := c.RevokedAt.UTC().Format(time.RFC3339)
		dto.RevokedAt = &at
	}
	if !c.UpdatedAt.IsZero() {
		at := c.UpdatedAt.UTC().Format(time.RFC3339)
		dto.UpdatedAt = &at
	}
	return dto
}

// Consents returns the caller's own AI consent per feature.
func (h *Handler) Consents(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	consents, err := h.svc.Consents(r.Context(), actor, access)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]consentDTO, 0, len(consents))
	for _, c := range consents {
		out = append(out, toConsentDTO(c))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access), "consents": out,
	})
}

type setConsentInput struct {
	Feature       string `json:"feature"`
	Granted       bool   `json:"granted"`
	NoticeVersion string `json:"noticeVersion"`
}

// SetConsent records the caller's own grant or withdrawal.
func (h *Handler) SetConsent(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in setConsentInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	consent, err := h.svc.SetConsent(r.Context(), actor, access, aiApp.ConsentInput{
		Feature: in.Feature, Granted: in.Granted, NoticeVersion: in.NoticeVersion,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, toConsentDTO(*consent))
}

type updatePolicyInput struct {
	Enabled               bool     `json:"enabled"`
	AllowedModels         []string `json:"allowedModels"`
	DefaultModel          string   `json:"defaultModel"`
	RetentionDays         int      `json:"retentionDays"`
	TutorInstructions     string   `json:"tutorInstructions"`
	AuthoringInstructions string   `json:"authoringInstructions"`
}

// UpdatePolicy replaces the tenant AI policy.
func (h *Handler) UpdatePolicy(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in updatePolicyInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	policy, err := h.svc.UpdatePolicy(r.Context(), actor, access, aiApp.PolicyInput{
		Enabled: in.Enabled, AllowedModels: in.AllowedModels,
		DefaultModel: in.DefaultModel, RetentionDays: in.RetentionDays,
		TutorInstructions: in.TutorInstructions, AuthoringInstructions: in.AuthoringInstructions,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access), "policy": policyOf(policy),
	})
}

func (h *Handler) UpdateRetention(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in struct {
		RetentionDays int `json:"retentionDays"`
	}
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	policy, err := h.svc.UpdateRetention(r.Context(), actor, access, in.RetentionDays)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access), "policy": policyOf(policy),
	})
}

type courseDraftInput struct {
	Brief  string `json:"brief"`
	Locale string `json:"locale"`
	Model  string `json:"model"`
}

type draftDTO struct {
	ID           string `json:"id"`
	Status       string `json:"status"`
	Model        string `json:"model"`
	UsageEventID string `json:"usageEventId"`
	Remaining    *int64 `json:"remaining"`
}

func draftOf(result aiApp.DraftResult) draftDTO {
	return draftDTO{
		ID: result.DraftID.String(), Status: result.Status, Model: result.Model,
		UsageEventID: result.UsageEventID.String(), Remaining: result.Remaining,
	}
}

// AuthorCourseDraft writes an AI-authored course as a draft only.
func (h *Handler) AuthorCourseDraft(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in courseDraftInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	result, err := h.svc.AuthorCourseDraft(r.Context(), actor, access, aiApp.CourseDraftRequest{
		Brief: in.Brief, Locale: in.Locale, Model: in.Model,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{
		"scope": scopeOf(access), "draft": draftOf(result),
	})
}

type questionDraftInput struct {
	Brief      string `json:"brief"`
	Kind       string `json:"kind"`
	Difficulty string `json:"difficulty"`
	Subject    string `json:"subject"`
	Model      string `json:"model"`
}

// AuthorQuestionDraft writes an AI-authored question as a draft only.
func (h *Handler) AuthorQuestionDraft(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in questionDraftInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	result, err := h.svc.AuthorQuestionDraft(r.Context(), actor, access, aiApp.QuestionDraftRequest{
		Brief: in.Brief, Kind: in.Kind,
		Difficulty: in.Difficulty, Subject: in.Subject, Model: in.Model,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{
		"scope": scopeOf(access), "draft": draftOf(result),
	})
}

type tutorInput struct {
	CourseID string `json:"courseId"`
	Question string `json:"question"`
	Model    string `json:"model"`
}

type citationDTO struct {
	ChunkRef      string `json:"chunkRef"`
	SourceTitle   string `json:"sourceTitle"`
	SourceLocator string `json:"sourceLocator"`
	Quote         string `json:"quote"`
}

type tutorAnswerDTO struct {
	Text         string        `json:"text"`
	Refused      bool          `json:"refused"`
	Model        string        `json:"model"`
	UsageEventID string        `json:"usageEventId"`
	Citations    []citationDTO `json:"citations"`
	Remaining    *int64        `json:"remaining"`
}

// Tutor returns a grounded answer or an explicit refusal.
func (h *Handler) Tutor(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in tutorInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	courseID, ok := parseUUID(w, r, in.CourseID, "courseId")
	if !ok {
		return
	}
	answer, err := h.svc.Tutor(r.Context(), actor, access, aiApp.TutorRequest{
		CourseID: courseID, Question: in.Question, Model: in.Model,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	citations := make([]citationDTO, 0, len(answer.Citations))
	for _, citation := range answer.Citations {
		citations = append(citations, citationDTO{
			ChunkRef: citation.ChunkRef, SourceTitle: citation.SourceTitle,
			SourceLocator: citation.SourceLocator, Quote: citation.Quote,
		})
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access),
		"answer": tutorAnswerDTO{
			Text: answer.Text, Refused: answer.Refused, Model: answer.Model,
			UsageEventID: answer.UsageEventID.String(), Citations: citations, Remaining: answer.Remaining,
		},
	})
}

type usageDTO struct {
	PeriodStart   string         `json:"periodStart"`
	PeriodEnd     string         `json:"periodEnd"`
	Limit         *int64         `json:"limit"`
	Used          int            `json:"used"`
	Remaining     *int64         `json:"remaining"`
	ByFeature     map[string]int `json:"byFeature"`
	Refused       int            `json:"refused"`
	RetentionDays int            `json:"retentionDays"`
	PolicyEnabled bool           `json:"policyEnabled"`
}

// Usage returns the tenant's current-period usage and remaining cap.
func (h *Handler) Usage(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	view, err := h.svc.Usage(r.Context(), actor, access)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	byFeature := view.ByFeature
	if byFeature == nil {
		byFeature = map[string]int{}
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access),
		"usage": usageDTO{
			PeriodStart: timeRFC3339(view.PeriodStart), PeriodEnd: timeRFC3339(view.PeriodEnd),
			Limit: view.Limit, Used: view.Used, Remaining: view.Remaining,
			ByFeature: byFeature, Refused: view.Refused,
			RetentionDays: view.RetentionDays, PolicyEnabled: view.PolicyEnabled,
		},
	})
}

type feedbackInput struct {
	UsageEventID string `json:"usageEventId"`
	Helpful      bool   `json:"helpful"`
	Comment      string `json:"comment"`
}

// Feedback records one rating for an answer the caller owns.
func (h *Handler) Feedback(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in feedbackInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	usageEventID, ok := parseUUID(w, r, in.UsageEventID, "usageEventId")
	if !ok {
		return
	}
	if err := h.svc.Feedback(r.Context(), actor, access, aiApp.FeedbackInput{
		UsageEventID: usageEventID, Helpful: in.Helpful, Comment: in.Comment,
	}); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{
		"scope": scopeOf(access), "recorded": true,
	})
}
