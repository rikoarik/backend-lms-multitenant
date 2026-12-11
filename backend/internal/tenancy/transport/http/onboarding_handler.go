// Assisted onboarding is a platform-support workflow. These routes are mounted
// inside the platform-policy group in apps/api/main.go, so a tenant role can
// never reach them: the middleware rejects any actor outside the operator
// allowlist before a handler runs.
package http

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/httpapi"
	tenancyApp "github.com/dexotic/dexotic-lms/backend/internal/tenancy/application"
	tenancyDomain "github.com/dexotic/dexotic-lms/backend/internal/tenancy/domain"
)

// OnboardingHandler wires assisted-onboarding cases to HTTP.
type OnboardingHandler struct {
	svc *tenancyApp.OnboardingService
}

func NewOnboardingHandler(svc *tenancyApp.OnboardingService) *OnboardingHandler {
	return &OnboardingHandler{svc: svc}
}

// PlatformRoutes mounts platform-scoped onboarding routes. The caller must
// apply the platform operator policy; this handler additionally requires an
// actor so a misconfigured mount still fails closed.
func (h *OnboardingHandler) PlatformRoutes(r chi.Router) {
	r.Get("/platform/onboarding/cases", h.ListCases)
	r.Post("/platform/onboarding/cases", h.CreateCase)
	r.Get("/platform/onboarding/cases/{caseId}", h.GetCase)
	r.Post("/platform/onboarding/cases/{caseId}/provision", h.RequestProvision)
}

type onboardingIssueDTO struct {
	Row      int    `json:"row"`
	Field    string `json:"field"`
	Message  string `json:"message"`
	Severity string `json:"severity"`
}

type onboardingCsvPreviewDTO struct {
	FileName string               `json:"fileName"`
	Columns  []string             `json:"columns"`
	Rows     []map[string]string  `json:"rows"`
	Issues   []onboardingIssueDTO `json:"issues"`
	Summary  onboardingSummaryDTO `json:"summary"`
}

type onboardingSummaryDTO struct {
	Valid    int `json:"valid"`
	Warnings int `json:"warnings"`
	Errors   int `json:"errors"`
}

type onboardingStepDTO struct {
	Label  string `json:"label"`
	State  string `json:"state"`
	Detail string `json:"detail,omitempty"`
}

type onboardingProvisioningDTO struct {
	ID         string              `json:"id"`
	Status     string              `json:"status"`
	Steps      []onboardingStepDTO `json:"steps"`
	StartedAt  string              `json:"startedAt,omitempty"`
	FinishedAt string              `json:"finishedAt,omitempty"`
}

type onboardingSupportAccessDTO struct {
	CaseID     string `json:"caseId"`
	Scope      string `json:"scope"`
	ExpiresAt  string `json:"expiresAt"`
	ApprovedBy string `json:"approvedBy"`
	Reason     string `json:"reason"`
}

type onboardingTimelineDTO struct {
	ID     string `json:"id"`
	Actor  string `json:"actor"`
	Action string `json:"action"`
	Target string `json:"target,omitempty"`
	At     string `json:"at"`
	Reason string `json:"reason,omitempty"`
	Scope  string `json:"scope,omitempty"`
}

type onboardingCaseDTO struct {
	CaseID         string                     `json:"caseId"`
	Customer       string                     `json:"customer"`
	TargetTenant   string                     `json:"targetTenant"`
	Preset         string                     `json:"preset"`
	AssignedTo     string                     `json:"assignedTo"`
	Status         string                     `json:"status"`
	StatusReason   string                     `json:"statusReason"`
	CSVPreview     onboardingCsvPreviewDTO    `json:"csvPreview"`
	Provisioning   onboardingProvisioningDTO  `json:"provisioning"`
	SupportAccess  onboardingSupportAccessDTO `json:"supportAccess"`
	Activity       []onboardingTimelineDTO    `json:"activity"`
	AllowedActions []string                   `json:"allowedActions"`
	CreatedAt      string                     `json:"createdAt"`
	UpdatedAt      string                     `json:"updatedAt"`
}

type onboardingCaseSummaryDTO struct {
	CaseID       string               `json:"caseId"`
	Customer     string               `json:"customer"`
	TargetTenant string               `json:"targetTenant"`
	Preset       string               `json:"preset"`
	AssignedTo   string               `json:"assignedTo"`
	Status       string               `json:"status"`
	StatusReason string               `json:"statusReason"`
	FileName     string               `json:"csvFileName"`
	Summary      onboardingSummaryDTO `json:"summary"`
	CreatedAt    string               `json:"createdAt"`
	UpdatedAt    string               `json:"updatedAt"`
}

// Support access is not implemented in this release. The handler returns an
// explicitly empty grant instead of inventing an approver or expiry; the screen
// renders "not granted" when the scope is empty.
func toSupportAccessDTO(c *tenancyDomain.OnboardingCase) onboardingSupportAccessDTO {
	return onboardingSupportAccessDTO{
		CaseID:     c.CaseRef,
		Scope:      "",
		ExpiresAt:  "",
		ApprovedBy: "",
		Reason:     "",
	}
}

func toOnboardingCaseDTO(c *tenancyDomain.OnboardingCase, events []tenancyDomain.OnboardingEvent) onboardingCaseDTO {
	issues := make([]onboardingIssueDTO, 0, len(c.CSV.Issues))
	for _, issue := range c.CSV.Issues {
		issues = append(issues, onboardingIssueDTO{
			Row: issue.Row, Field: issue.Field, Message: issue.Message, Severity: string(issue.Severity),
		})
	}
	steps := make([]onboardingStepDTO, 0, len(c.Steps))
	for _, step := range c.Steps {
		steps = append(steps, onboardingStepDTO{Label: step.Label, State: step.State, Detail: step.Detail})
	}
	activity := make([]onboardingTimelineDTO, 0, len(events))
	for _, event := range events {
		activity = append(activity, onboardingTimelineDTO{
			ID: event.ID.String(), Actor: event.ActorLabel, Action: event.Action,
			Target: event.Target, At: formatTime(event.CreatedAt), Reason: event.Reason, Scope: event.Scope,
		})
	}
	rows := c.CSV.Rows
	if rows == nil {
		rows = []map[string]string{}
	}
	columns := c.CSV.Columns
	if columns == nil {
		columns = []string{}
	}
	return onboardingCaseDTO{
		CaseID:       c.CaseRef,
		Customer:     c.CustomerName,
		TargetTenant: c.TargetTenantSlug,
		Preset:       string(c.Preset),
		AssignedTo:   c.AssignedTo,
		Status:       string(c.Status),
		StatusReason: c.StatusReason,
		CSVPreview: onboardingCsvPreviewDTO{
			FileName: c.CSV.FileName, Columns: columns, Rows: rows, Issues: issues,
			Summary: onboardingSummaryDTO{Valid: c.CSV.Valid, Warnings: c.CSV.Warnings, Errors: c.CSV.Errors},
		},
		Provisioning: onboardingProvisioningDTO{
			ID: c.ProvisioningID.String(), Status: string(c.Status), Steps: steps,
			StartedAt: formatOptionalTime(c.StartedAt), FinishedAt: formatOptionalTime(c.FinishedAt),
		},
		SupportAccess:  toSupportAccessDTO(c),
		Activity:       activity,
		AllowedActions: c.AllowedActions(),
		CreatedAt:      formatTime(c.CreatedAt),
		UpdatedAt:      formatTime(c.UpdatedAt),
	}
}

func toOnboardingCaseSummaryDTO(c *tenancyDomain.OnboardingCase) onboardingCaseSummaryDTO {
	return onboardingCaseSummaryDTO{
		CaseID: c.CaseRef, Customer: c.CustomerName, TargetTenant: c.TargetTenantSlug,
		Preset: string(c.Preset), AssignedTo: c.AssignedTo, Status: string(c.Status),
		StatusReason: c.StatusReason, FileName: c.CSV.FileName,
		Summary:   onboardingSummaryDTO{Valid: c.CSV.Valid, Warnings: c.CSV.Warnings, Errors: c.CSV.Errors},
		CreatedAt: formatTime(c.CreatedAt), UpdatedAt: formatTime(c.UpdatedAt),
	}
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func formatOptionalTime(t *time.Time) string {
	if t == nil || t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

type createOnboardingCaseReq struct {
	CustomerName string `json:"customerName"`
	TargetTenant string `json:"targetTenant"`
	Preset       string `json:"preset"`
	AssignedTo   string `json:"assignedTo"`
	CSVFileName  string `json:"csvFileName"`
	CSV          string `json:"csv"`
}

func (h *OnboardingHandler) CreateCase(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	var req createOnboardingCaseReq
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	view, err := h.svc.CreateCase(r.Context(), tenancyApp.CreateOnboardingCaseInput{
		CustomerName: req.CustomerName,
		TargetTenant: req.TargetTenant,
		Preset:       tenancyDomain.Preset(strings.TrimSpace(req.Preset)),
		AssignedTo:   req.AssignedTo,
		CSVFileName:  req.CSVFileName,
		CSV:          req.CSV,
		Actor:        actor,
		// Correlation is carried by the response header; the outbox is not
		// written for this provisional workflow.
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{"case": toOnboardingCaseDTO(view.Case, view.Events)})
}

func (h *OnboardingHandler) ListCases(w http.ResponseWriter, r *http.Request) {
	if _, err := authn.RequireActor(r.Context()); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	cases, err := h.svc.ListCases(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	items := make([]onboardingCaseSummaryDTO, 0, len(cases))
	for _, c := range cases {
		items = append(items, toOnboardingCaseSummaryDTO(c))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"cases": items})
}

func (h *OnboardingHandler) GetCase(w http.ResponseWriter, r *http.Request) {
	if _, err := authn.RequireActor(r.Context()); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	caseRef := chi.URLParam(r, "caseId")
	view, err := h.svc.GetCase(r.Context(), caseRef)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"case": toOnboardingCaseDTO(view.Case, view.Events)})
}

func (h *OnboardingHandler) RequestProvision(w http.ResponseWriter, r *http.Request) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	caseRef := chi.URLParam(r, "caseId")
	view, err := h.svc.RequestProvision(r.Context(), actor, caseRef)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	// The request is recorded in the case activity, but nothing executed: the
	// response says so explicitly instead of reporting a simulated success.
	httpapi.WriteJSON(w, r, http.StatusAccepted, map[string]any{
		"case": toOnboardingCaseDTO(view.Case, view.Events),
		"execution": map[string]any{
			"status":           string(view.Case.Status),
			"workerConfigured": false,
			"message":          tenancyApp.NoProvisioningWorker,
		},
	})
}
