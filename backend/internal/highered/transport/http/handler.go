// Package http exposes the WP10 higher-education use cases. Business rules live
// in the application and domain layers; handlers resolve verified scope, decode
// input and map results. Every route is provisional and not a G0–G5 approval.
package http

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	heApp "github.com/dexotic/dexotic-lms/backend/internal/highered/application"
	heDomain "github.com/dexotic/dexotic-lms/backend/internal/highered/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/httpapi"
)

// Handler wires higher-education use cases to HTTP.
type Handler struct {
	svc        *heApp.Service
	workspaces heApp.WorkspaceAccessor
}

// NewHandler builds the higher-education transport.
func NewHandler(svc *heApp.Service, workspaces heApp.WorkspaceAccessor) *Handler {
	return &Handler{svc: svc, workspaces: workspaces}
}

// TenantRoutes mounts authenticated higher-education routes.
func (h *Handler) TenantRoutes(r chi.Router) {
	r.Get("/tenants/{tenantSlug}/higher-education/academic", h.Academic)
	r.Get("/tenants/{tenantSlug}/higher-education/academic/setup", h.AcademicSetup)
	r.Post("/tenants/{tenantSlug}/higher-education/programs", h.CreateProgram)
	r.Get("/tenants/{tenantSlug}/higher-education/programs/{programId}/curriculum", h.Curriculum)
	r.Post("/tenants/{tenantSlug}/higher-education/programs/{programId}/curriculum", h.AddCurriculumCourse)
	r.Post("/tenants/{tenantSlug}/higher-education/semesters", h.CreateSemester)
	r.Post("/tenants/{tenantSlug}/higher-education/semesters/{semesterId}/transition", h.TransitionSemester)
	r.Get("/tenants/{tenantSlug}/higher-education/semesters/{semesterId}/offerings", h.Offerings)
	r.Post("/tenants/{tenantSlug}/higher-education/semesters/{semesterId}/offerings", h.CreateOffering)
	r.Post("/tenants/{tenantSlug}/higher-education/krs", h.SaveKRS)
	r.Get("/tenants/{tenantSlug}/higher-education/semesters/{semesterId}/krs", h.MyKRS)
	r.Post("/tenants/{tenantSlug}/higher-education/krs/{krsId}/decision", h.DecideKRS)
	r.Get("/tenants/{tenantSlug}/higher-education/semesters/{semesterId}/khs", h.KHS)
	r.Get("/tenants/{tenantSlug}/higher-education/transcript", h.Transcript)
}

func (h *Handler) requireAccess(w http.ResponseWriter, r *http.Request) (heApp.WorkspaceAccess, authn.Actor, bool) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return heApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	slug := chi.URLParam(r, "tenantSlug")
	if slug == "" {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "tenant slug required"))
		return heApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	access, err := h.workspaces.WorkspaceAccess(r.Context(), actor, slug)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return heApp.WorkspaceAccess{}, authn.Actor{}, false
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

func optionalUUID(w http.ResponseWriter, r *http.Request, raw *string, field string) (*uuid.UUID, bool) {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil, true
	}
	id, ok := parseUUID(w, r, *raw, field)
	if !ok {
		return nil, false
	}
	return &id, true
}

// parseDate accepts YYYY-MM-DD or RFC3339 and normalizes to UTC midnight.
func parseDate(raw, field string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, apperror.New(apperror.CodeValidation, field+" is required")
	}
	if t, err := time.Parse("2006-01-02", raw); err == nil {
		return t, nil
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		y, m, d := t.UTC().Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC), nil
	}
	return time.Time{}, apperror.New(apperror.CodeValidation, field+" must be YYYY-MM-DD or RFC3339")
}

func dateString(t time.Time) string { return t.UTC().Format("2006-01-02") }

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

func toScope(access heApp.WorkspaceAccess) scopeDTO {
	return scopeDTO{TenantName: access.TenantName, Slug: access.TenantSlug, Preset: access.Preset, Lifecycle: access.Lifecycle, Role: access.Role}
}

type gradeBandDTO struct {
	Min   int    `json:"min"`
	Label string `json:"label"`
}

func toBands(bands []heDomain.GradeBand) []gradeBandDTO {
	out := make([]gradeBandDTO, 0, len(bands))
	for _, b := range bands {
		out = append(out, gradeBandDTO{Min: b.Min, Label: b.Label})
	}
	return out
}

func fromBands(bands []gradeBandDTO) []heDomain.GradeBand {
	out := make([]heDomain.GradeBand, 0, len(bands))
	for _, b := range bands {
		out = append(out, heDomain.GradeBand{Min: b.Min, Label: b.Label})
	}
	return out
}

type programDTO struct {
	ID            string  `json:"id"`
	BranchID      *string `json:"branchId,omitempty"`
	Code          string  `json:"code"`
	Name          string  `json:"name"`
	DegreeLevel   string  `json:"degreeLevel"`
	TotalCredits  int     `json:"totalCredits"`
	SemesterCount int     `json:"semesterCount"`
	State         string  `json:"state"`
}

func toProgramDTO(p heDomain.Program) programDTO {
	out := programDTO{
		ID: p.ID.String(), Code: p.Code, Name: p.Name, DegreeLevel: p.DegreeLevel,
		TotalCredits: p.TotalCredits, SemesterCount: p.SemesterCount, State: p.State,
	}
	if p.BranchID != nil {
		id := p.BranchID.String()
		out.BranchID = &id
	}
	return out
}

type semesterDTO struct {
	ID             string         `json:"id"`
	ProgramID      string         `json:"programId"`
	Code           string         `json:"code"`
	Name           string         `json:"name"`
	StartsAt       string         `json:"startsAt"`
	EndsAt         string         `json:"endsAt"`
	MaxSKS         int            `json:"maxSks"`
	GradingScale   []gradeBandDTO `json:"gradingScale"`
	State          string         `json:"state"`
	ReopenedReason string         `json:"reopenedReason"`
}

func toSemesterDTO(s heDomain.Semester) semesterDTO {
	return semesterDTO{
		ID: s.ID.String(), ProgramID: s.ProgramID.String(), Code: s.Code, Name: s.Name,
		StartsAt: dateString(s.StartsAt), EndsAt: dateString(s.EndsAt),
		MaxSKS: s.MaxSKS, GradingScale: toBands(s.GradingScale), State: s.State,
		ReopenedReason: s.ReopenedReason,
	}
}

type curriculumDTO struct {
	ID            string `json:"id"`
	ProgramID     string `json:"programId"`
	Code          string `json:"code"`
	Title         string `json:"title"`
	SKS           int    `json:"sks"`
	SemesterIndex int    `json:"semesterIndex"`
	Prerequisite  string `json:"prerequisite"`
	Required      bool   `json:"required"`
}

func toCurriculumDTO(c heDomain.CurriculumCourse) curriculumDTO {
	return curriculumDTO{
		ID: c.ID.String(), ProgramID: c.ProgramID.String(), Code: c.Code, Title: c.Title,
		SKS: c.SKS, SemesterIndex: c.SemesterIndex, Prerequisite: c.Prerequisite, Required: c.Required,
	}
}

type offeringDTO struct {
	ID                 string  `json:"id"`
	SemesterID         string  `json:"semesterId"`
	ProgramID          string  `json:"programId"`
	CurriculumCourseID *string `json:"curriculumCourseId,omitempty"`
	CourseID           *string `json:"courseId,omitempty"`
	Code               string  `json:"code"`
	Title              string  `json:"title"`
	SKS                int     `json:"sks"`
	LecturerUserID     *string `json:"lecturerUserId,omitempty"`
	Capacity           int     `json:"capacity"`
	State              string  `json:"state"`
}

func toOfferingDTO(o heDomain.Offering) offeringDTO {
	out := offeringDTO{
		ID: o.ID.String(), SemesterID: o.SemesterID.String(), ProgramID: o.ProgramID.String(),
		Code: o.Code, Title: o.Title, SKS: o.SKS, Capacity: o.Capacity, State: o.State,
	}
	if o.CurriculumCourseID != nil {
		id := o.CurriculumCourseID.String()
		out.CurriculumCourseID = &id
	}
	if o.CourseID != nil {
		id := o.CourseID.String()
		out.CourseID = &id
	}
	if o.LecturerUserID != nil {
		id := o.LecturerUserID.String()
		out.LecturerUserID = &id
	}
	return out
}

type krsItemDTO struct {
	OfferingID string `json:"offeringId"`
	SKS        int    `json:"sks"`
}

type krsDTO struct {
	ID             string       `json:"id"`
	SemesterID     string       `json:"semesterId"`
	LearnerID      string       `json:"learnerId"`
	LearnerName    string       `json:"learnerName"`
	State          string       `json:"state"`
	TotalSKS       int          `json:"totalSks"`
	Note           string       `json:"note"`
	DecisionReason string       `json:"decisionReason"`
	DecidedAt      *string      `json:"decidedAt,omitempty"`
	Items          []krsItemDTO `json:"items"`
}

func toKRSDTO(k heDomain.KRS) krsDTO {
	items := make([]krsItemDTO, 0, len(k.Items))
	for _, item := range k.Items {
		items = append(items, krsItemDTO{OfferingID: item.OfferingID.String(), SKS: item.SKS})
	}
	return krsDTO{
		ID: k.ID.String(), SemesterID: k.SemesterID.String(), LearnerID: k.LearnerUserID.String(),
		LearnerName: k.LearnerName, State: k.State, TotalSKS: k.TotalSKS, Note: k.Note,
		DecisionReason: k.DecisionReason, DecidedAt: timePtr(k.DecidedAt), Items: items,
	}
}

// ---------------------------------------------------------------------------
// Academic structure
// ---------------------------------------------------------------------------

type academicResponse struct {
	Scope     scopeDTO      `json:"scope"`
	Programs  []programDTO  `json:"programs"`
	Semesters []semesterDTO `json:"semesters"`
}

func (h *Handler) Academic(w http.ResponseWriter, r *http.Request) {
	h.readAcademic(w, r, h.svc.Academic)
}

func (h *Handler) AcademicSetup(w http.ResponseWriter, r *http.Request) {
	h.readAcademic(w, r, h.svc.AcademicSetup)
}

func (h *Handler) readAcademic(
	w http.ResponseWriter, r *http.Request,
	read func(context.Context, authn.Actor, heApp.WorkspaceAccess) (heApp.AcademicView, error),
) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	view, err := read(r.Context(), actor, access)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	resp := academicResponse{
		Scope:     toScope(access),
		Programs:  make([]programDTO, 0, len(view.Programs)),
		Semesters: make([]semesterDTO, 0, len(view.Semesters)),
	}
	for _, p := range view.Programs {
		resp.Programs = append(resp.Programs, toProgramDTO(p))
	}
	for _, s := range view.Semesters {
		resp.Semesters = append(resp.Semesters, toSemesterDTO(s))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, resp)
}

type programInput struct {
	BranchID      *string `json:"branchId"`
	Code          string  `json:"code"`
	Name          string  `json:"name"`
	DegreeLevel   string  `json:"degreeLevel"`
	TotalCredits  int     `json:"totalCredits"`
	SemesterCount int     `json:"semesterCount"`
}

func (h *Handler) CreateProgram(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in programInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	branchID, ok := optionalUUID(w, r, in.BranchID, "branchId")
	if !ok {
		return
	}
	p, err := h.svc.CreateProgram(r.Context(), actor, access, heApp.ProgramInput{
		BranchID: branchID, Code: in.Code, Name: in.Name, DegreeLevel: in.DegreeLevel,
		TotalCredits: in.TotalCredits, SemesterCount: in.SemesterCount,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, toProgramDTO(*p))
}

type curriculumResponse struct {
	Program     programDTO      `json:"program"`
	Curriculums []curriculumDTO `json:"curriculum"`
}

func (h *Handler) Curriculum(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	programID, ok := parseUUID(w, r, chi.URLParam(r, "programId"), "programId")
	if !ok {
		return
	}
	courses, err := h.svc.Curriculum(r.Context(), actor, access, programID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	items := make([]curriculumDTO, 0, len(courses))
	for _, c := range courses {
		items = append(items, toCurriculumDTO(c))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"programId": programID.String(), "curriculum": items})
}

type curriculumInput struct {
	Code          string `json:"code"`
	Title         string `json:"title"`
	SKS           int    `json:"sks"`
	SemesterIndex int    `json:"semesterIndex"`
	Prerequisite  string `json:"prerequisite"`
	Required      bool   `json:"required"`
}

func (h *Handler) AddCurriculumCourse(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	programID, ok := parseUUID(w, r, chi.URLParam(r, "programId"), "programId")
	if !ok {
		return
	}
	var in curriculumInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	c, err := h.svc.AddCurriculumCourse(r.Context(), actor, access, programID, heApp.CurriculumInput{
		Code: in.Code, Title: in.Title, SKS: in.SKS, SemesterIndex: in.SemesterIndex,
		Prerequisite: in.Prerequisite, Required: in.Required,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, toCurriculumDTO(*c))
}

type semesterInput struct {
	ProgramID    string         `json:"programId"`
	Code         string         `json:"code"`
	Name         string         `json:"name"`
	StartsAt     string         `json:"startsAt"`
	EndsAt       string         `json:"endsAt"`
	MaxSKS       int            `json:"maxSks"`
	GradingScale []gradeBandDTO `json:"gradingScale"`
}

func (h *Handler) CreateSemester(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in semesterInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	programID, ok := parseUUID(w, r, in.ProgramID, "programId")
	if !ok {
		return
	}
	starts, err := parseDate(in.StartsAt, "startsAt")
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	ends, err := parseDate(in.EndsAt, "endsAt")
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	s, err := h.svc.CreateSemester(r.Context(), actor, access, heApp.SemesterInput{
		ProgramID: programID, Code: in.Code, Name: in.Name, StartsAt: starts, EndsAt: ends,
		MaxSKS: in.MaxSKS, GradingScale: fromBands(in.GradingScale),
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, toSemesterDTO(*s))
}

type transitionInput struct {
	To     string `json:"to"`
	Reason string `json:"reason"`
}

func (h *Handler) TransitionSemester(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	semesterID, ok := parseUUID(w, r, chi.URLParam(r, "semesterId"), "semesterId")
	if !ok {
		return
	}
	var in transitionInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	s, err := h.svc.TransitionSemester(r.Context(), actor, access, semesterID, strings.TrimSpace(in.To), in.Reason)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, toSemesterDTO(*s))
}

type offeringsResponse struct {
	SemesterID string        `json:"semesterId"`
	Offerings  []offeringDTO `json:"offerings"`
}

func (h *Handler) Offerings(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	semesterID, ok := parseUUID(w, r, chi.URLParam(r, "semesterId"), "semesterId")
	if !ok {
		return
	}
	list, err := h.svc.Offerings(r.Context(), actor, access, semesterID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	resp := offeringsResponse{SemesterID: semesterID.String(), Offerings: make([]offeringDTO, 0, len(list))}
	for _, o := range list {
		resp.Offerings = append(resp.Offerings, toOfferingDTO(o))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, resp)
}

type offeringInput struct {
	CurriculumCourseID *string `json:"curriculumCourseId"`
	CourseID           *string `json:"courseId"`
	Code               string  `json:"code"`
	Title              string  `json:"title"`
	SKS                int     `json:"sks"`
	LecturerUserID     *string `json:"lecturerUserId"`
	Capacity           int     `json:"capacity"`
}

func (h *Handler) CreateOffering(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	semesterID, ok := parseUUID(w, r, chi.URLParam(r, "semesterId"), "semesterId")
	if !ok {
		return
	}
	var in offeringInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	curriculumID, ok := optionalUUID(w, r, in.CurriculumCourseID, "curriculumCourseId")
	if !ok {
		return
	}
	courseID, ok := optionalUUID(w, r, in.CourseID, "courseId")
	if !ok {
		return
	}
	lecturerID, ok := optionalUUID(w, r, in.LecturerUserID, "lecturerUserId")
	if !ok {
		return
	}
	o, err := h.svc.CreateOffering(r.Context(), actor, access, semesterID, heApp.OfferingInput{
		CurriculumCourseID: curriculumID, CourseID: courseID, Code: in.Code, Title: in.Title,
		SKS: in.SKS, LecturerUserID: lecturerID, Capacity: in.Capacity,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, toOfferingDTO(*o))
}

// ---------------------------------------------------------------------------
// KRS
// ---------------------------------------------------------------------------

type krsInput struct {
	SemesterID    string   `json:"semesterId"`
	LearnerUserID *string  `json:"learnerUserId"`
	OfferingIDs   []string `json:"offeringIds"`
	Note          string   `json:"note"`
}

func (h *Handler) SaveKRS(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in krsInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	semesterID, ok := parseUUID(w, r, in.SemesterID, "semesterId")
	if !ok {
		return
	}
	learnerID, ok := optionalUUID(w, r, in.LearnerUserID, "learnerUserId")
	if !ok {
		return
	}
	offeringIDs := make([]uuid.UUID, 0, len(in.OfferingIDs))
	for _, raw := range in.OfferingIDs {
		id, ok := parseUUID(w, r, raw, "offeringIds")
		if !ok {
			return
		}
		offeringIDs = append(offeringIDs, id)
	}
	k, err := h.svc.SaveKRS(r.Context(), actor, access, heApp.KRSInput{
		SemesterID: semesterID, LearnerUserID: learnerID, OfferingIDs: offeringIDs, Note: in.Note,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, toKRSDTO(*k))
}

func (h *Handler) MyKRS(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	semesterID, ok := parseUUID(w, r, chi.URLParam(r, "semesterId"), "semesterId")
	if !ok {
		return
	}
	k, err := h.svc.MyKRS(r.Context(), actor, access, semesterID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, toKRSDTO(*k))
}

type decisionInput struct {
	Approve bool   `json:"approve"`
	Reason  string `json:"reason"`
}

func (h *Handler) DecideKRS(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	krsID, ok := parseUUID(w, r, chi.URLParam(r, "krsId"), "krsId")
	if !ok {
		return
	}
	var in decisionInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	k, err := h.svc.DecideKRS(r.Context(), actor, access, krsID, heApp.DecisionInput{Approve: in.Approve, Reason: in.Reason})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, toKRSDTO(*k))
}

// ---------------------------------------------------------------------------
// KHS and transcript
// ---------------------------------------------------------------------------

type resultDTO struct {
	OfferingID   string `json:"offeringId"`
	Code         string `json:"code"`
	Title        string `json:"title"`
	SKS          int    `json:"sks"`
	ScorePercent *int   `json:"scorePercent,omitempty"`
	Grade        string `json:"grade"`
}

func toResultDTOs(results []heDomain.SemesterResult) []resultDTO {
	out := make([]resultDTO, 0, len(results))
	for _, r := range results {
		out = append(out, resultDTO{
			OfferingID: r.OfferingID.String(), Code: r.Code, Title: r.Title,
			SKS: r.SKS, ScorePercent: r.ScorePercent, Grade: r.Grade,
		})
	}
	return out
}

type khsResponse struct {
	Semester    semesterDTO `json:"semester"`
	LearnerID   string      `json:"learnerId"`
	LearnerName string      `json:"learnerName"`
	State       string      `json:"state"`
	TotalSKS    int         `json:"totalSks"`
	Measured    int         `json:"measured"`
	Results     []resultDTO `json:"results"`
}

func (h *Handler) KHS(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	semesterID, ok := parseUUID(w, r, chi.URLParam(r, "semesterId"), "semesterId")
	if !ok {
		return
	}
	var learnerID *uuid.UUID
	if raw := strings.TrimSpace(r.URL.Query().Get("learnerId")); raw != "" {
		id, ok := parseUUID(w, r, raw, "learnerId")
		if !ok {
			return
		}
		learnerID = &id
	}
	view, err := h.svc.KHS(r.Context(), actor, access, semesterID, learnerID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	khs := view.KHS
	httpapi.WriteJSON(w, r, http.StatusOK, khsResponse{
		Semester: toSemesterDTO(khs.Semester), LearnerID: khs.LearnerID.String(),
		LearnerName: khs.LearnerName, State: khs.State, TotalSKS: khs.TotalSKS,
		Measured: khs.Measured, Results: toResultDTOs(khs.Results),
	})
}

type transcriptRowDTO struct {
	SemesterCode string      `json:"semesterCode"`
	SemesterName string      `json:"semesterName"`
	TotalSKS     int         `json:"totalSks"`
	Results      []resultDTO `json:"results"`
}

func (h *Handler) Transcript(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	programID, ok := parseUUID(w, r, r.URL.Query().Get("programId"), "programId")
	if !ok {
		return
	}
	learnerID, ok := parseUUID(w, r, r.URL.Query().Get("learnerId"), "learnerId")
	if !ok {
		return
	}
	view, err := h.svc.Transcript(r.Context(), actor, access, programID, &learnerID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("format")), "csv") {
		csv, err := heApp.TranscriptCSV(view.Transcript)
		if err != nil {
			httpapi.WriteError(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=transcript-"+learnerID.String()+".csv")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(csv))
		return
	}
	rows := make([]transcriptRowDTO, 0, len(view.Transcript.Rows))
	for _, row := range view.Transcript.Rows {
		rows = append(rows, transcriptRowDTO{
			SemesterCode: row.SemesterCode, SemesterName: row.SemesterName,
			TotalSKS: row.TotalSKS, Results: toResultDTOs(row.Results),
		})
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"learnerId":   view.Transcript.LearnerID.String(),
		"learnerName": view.Transcript.LearnerName,
		"programCode": view.Transcript.ProgramCode,
		"programName": view.Transcript.ProgramName,
		"rows":        rows,
	})
}
