// Package http exposes the WP11 corporate training use cases. Business rules
// live in the application and domain layers; handlers resolve verified scope,
// decode input and map results. Every route is provisional and not a G0–G5
// approval.
package http

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	corpApp "github.com/dexotic/dexotic-lms/internal/corporate/application"
	corpDomain "github.com/dexotic/dexotic-lms/internal/corporate/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/httpapi"
)

// Handler wires corporate use cases to HTTP.
type Handler struct {
	svc        *corpApp.Service
	workspaces corpApp.WorkspaceAccessor
}

// NewHandler builds the corporate transport.
func NewHandler(svc *corpApp.Service, workspaces corpApp.WorkspaceAccessor) *Handler {
	return &Handler{svc: svc, workspaces: workspaces}
}

// TenantRoutes mounts authenticated corporate routes.
func (h *Handler) TenantRoutes(r chi.Router) {
	r.Get("/tenants/{tenantSlug}/corporate/overview", h.Overview)
	r.Get("/tenants/{tenantSlug}/corporate/groups", h.Groups)
	r.Post("/tenants/{tenantSlug}/corporate/groups", h.CreateGroup)
	r.Get("/tenants/{tenantSlug}/corporate/groups/{groupId}/members", h.GroupMembers)
	r.Post("/tenants/{tenantSlug}/corporate/groups/{groupId}/members", h.AddGroupMember)
	r.Delete("/tenants/{tenantSlug}/corporate/groups/{groupId}/members/{userId}", h.RemoveGroupMember)
	r.Post("/tenants/{tenantSlug}/corporate/groups/{groupId}/assignments", h.AssignGroup)
	r.Post("/tenants/{tenantSlug}/corporate/programs", h.CreateProgram)
	r.Post("/tenants/{tenantSlug}/corporate/competencies", h.CreateCompetency)
	r.Post("/tenants/{tenantSlug}/corporate/paths", h.CreatePath)
	r.Post("/tenants/{tenantSlug}/corporate/paths/{pathId}/transition", h.TransitionPath)
	r.Post("/tenants/{tenantSlug}/corporate/assignments", h.AssignPath)
	r.Post("/tenants/{tenantSlug}/corporate/assignments/{assignmentId}/extension", h.ExtendAssignment)
	r.Post("/tenants/{tenantSlug}/corporate/assignments/{assignmentId}/complete", h.CompleteAssignment)
	r.Get("/tenants/{tenantSlug}/corporate/evidence", h.Evidence)
	r.Post("/tenants/{tenantSlug}/corporate/evidence", h.RecordEvidence)
}

func (h *Handler) requireAccess(w http.ResponseWriter, r *http.Request) (corpApp.WorkspaceAccess, authn.Actor, bool) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return corpApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	slug := chi.URLParam(r, "tenantSlug")
	if slug == "" {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "tenant slug required"))
		return corpApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	access, err := h.workspaces.WorkspaceAccess(r.Context(), actor, slug)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return corpApp.WorkspaceAccess{}, authn.Actor{}, false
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

// ---------------------------------------------------------------------------
// DTOs
// ---------------------------------------------------------------------------

type programDTO struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	State       string `json:"state"`
	CreatedAt   string `json:"createdAt"`
}

func toProgramDTO(p corpDomain.Program) programDTO {
	return programDTO{ID: p.ID.String(), Name: p.Name, Description: p.Description, State: p.State, CreatedAt: p.CreatedAt.UTC().Format(time.RFC3339)}
}

type competencyDTO struct {
	ID          string `json:"id"`
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	ScaleMin    int    `json:"scaleMin"`
	ScaleMax    int    `json:"scaleMax"`
	CreatedAt   string `json:"createdAt"`
}

func toCompetencyDTO(c corpDomain.Competency) competencyDTO {
	return competencyDTO{
		ID: c.ID.String(), Code: c.Code, Name: c.Name, Description: c.Description,
		ScaleMin: c.ScaleMin, ScaleMax: c.ScaleMax, CreatedAt: c.CreatedAt.UTC().Format(time.RFC3339),
	}
}

type pathItemDTO struct {
	Sequence int     `json:"sequence"`
	Title    string  `json:"title"`
	CourseID *string `json:"courseId,omitempty"`
	Required bool    `json:"required"`
}

type pathDTO struct {
	ID           string        `json:"id"`
	ProgramID    string        `json:"programId"`
	Name         string        `json:"name"`
	Description  string        `json:"description"`
	ValidityDays int           `json:"validityDays"`
	State        string        `json:"state"`
	Items        []pathItemDTO `json:"items"`
	CreatedAt    string        `json:"createdAt"`
}

func toPathDTO(p corpDomain.Path) pathDTO {
	items := make([]pathItemDTO, 0, len(p.Items))
	for _, item := range p.Items {
		var courseID *string
		if item.CourseID != nil {
			s := item.CourseID.String()
			courseID = &s
		}
		items = append(items, pathItemDTO{Sequence: item.Sequence, Title: item.Title, CourseID: courseID, Required: item.Required})
	}
	return pathDTO{
		ID: p.ID.String(), ProgramID: p.ProgramID.String(), Name: p.Name, Description: p.Description,
		ValidityDays: p.ValidityDays, State: p.State, Items: items, CreatedAt: p.CreatedAt.UTC().Format(time.RFC3339),
	}
}

type assignmentDTO struct {
	ID              string  `json:"id"`
	PathID          string  `json:"pathId"`
	LearnerUserID   string  `json:"learnerUserId"`
	LearnerName     string  `json:"learnerName"`
	GroupID         *string `json:"groupId,omitempty"`
	DueAt           string  `json:"dueAt"`
	State           string  `json:"state"`
	CompletedAt     *string `json:"completedAt,omitempty"`
	ExtendedAt      *string `json:"extendedAt,omitempty"`
	ExtensionReason string  `json:"extensionReason,omitempty"`
	CreatedAt       string  `json:"createdAt"`
}

func toAssignmentDTO(a corpDomain.Assignment) assignmentDTO {
	dto := assignmentDTO{
		ID: a.ID.String(), PathID: a.PathID.String(), LearnerUserID: a.LearnerUserID.String(),
		LearnerName: a.LearnerName, DueAt: a.DueAt.UTC().Format(time.RFC3339), State: a.State,
		ExtensionReason: a.ExtensionReason, CreatedAt: a.CreatedAt.UTC().Format(time.RFC3339),
	}
	if a.GroupID != nil {
		s := a.GroupID.String()
		dto.GroupID = &s
	}
	if a.CompletedAt != nil {
		s := a.CompletedAt.UTC().Format(time.RFC3339)
		dto.CompletedAt = &s
	}
	if a.ExtendedAt != nil {
		s := a.ExtendedAt.UTC().Format(time.RFC3339)
		dto.ExtendedAt = &s
	}
	return dto
}

type assignmentViewDTO struct {
	assignmentDTO
	CompletionPercent int     `json:"completionPercent"`
	Compliance        string  `json:"compliance"`
	ValidityExpiresAt *string `json:"validityExpiresAt,omitempty"`
}

func toAssignmentViewDTO(v corpApp.AssignmentView) assignmentViewDTO {
	dto := assignmentViewDTO{
		assignmentDTO:     toAssignmentDTO(v.Assignment),
		CompletionPercent: v.CompletionPercent,
		Compliance:        v.Compliance,
	}
	if v.ValidityExpiresAt != nil {
		s := v.ValidityExpiresAt.UTC().Format(time.RFC3339)
		dto.ValidityExpiresAt = &s
	}
	return dto
}

type evidenceDTO struct {
	ID           string  `json:"id"`
	CompetencyID string  `json:"competencyId"`
	LearnerID    string  `json:"learnerId"`
	LearnerName  string  `json:"learnerName"`
	Score        int     `json:"score"`
	Source       string  `json:"source"`
	Note         string  `json:"note,omitempty"`
	AssessedBy   *string `json:"assessedBy,omitempty"`
	CreatedAt    string  `json:"createdAt"`
}

func toEvidenceDTO(e corpDomain.Evidence) evidenceDTO {
	dto := evidenceDTO{
		ID: e.ID.String(), CompetencyID: e.CompetencyID.String(), LearnerID: e.LearnerID.String(),
		LearnerName: e.LearnerName, Score: e.Score, Source: e.Source, Note: e.Note,
		CreatedAt: e.CreatedAt.UTC().Format(time.RFC3339),
	}
	if e.AssessedBy != nil {
		s := e.AssessedBy.String()
		dto.AssessedBy = &s
	}
	return dto
}

type overviewDTO struct {
	Programs     []programDTO        `json:"programs"`
	Groups       []groupDTO          `json:"groups"`
	Competencies []competencyDTO     `json:"competencies"`
	Paths        []pathDTO           `json:"paths"`
	Assignments  []assignmentViewDTO `json:"assignments"`
}

type groupDTO struct {
	ID          string  `json:"id"`
	BranchID    *string `json:"branchId,omitempty"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	State       string  `json:"state"`
	Manager     string  `json:"manager"`
	Headcount   int     `json:"headcount"`
	CreatedAt   string  `json:"createdAt"`
}

func toGroupDTO(g corpDomain.Group) groupDTO {
	dto := groupDTO{
		ID: g.ID.String(), Name: g.Name, Description: g.Description, State: g.State,
		Manager: g.Manager, Headcount: g.Headcount, CreatedAt: g.CreatedAt.UTC().Format(time.RFC3339),
	}
	if g.BranchID != nil {
		s := g.BranchID.String()
		dto.BranchID = &s
	}
	return dto
}

type groupMemberDTO struct {
	UserID      string `json:"userId"`
	DisplayName string `json:"displayName"`
	Role        string `json:"role"`
	CreatedAt   string `json:"createdAt"`
}

func toGroupMemberDTO(m corpDomain.GroupMember) groupMemberDTO {
	return groupMemberDTO{
		UserID: m.UserID.String(), DisplayName: m.DisplayName, Role: m.Role,
		CreatedAt: m.CreatedAt.UTC().Format(time.RFC3339),
	}
}

// ---------------------------------------------------------------------------
// Handlers
// ---------------------------------------------------------------------------

// Overview returns the corporate workspace read model.
func (h *Handler) Overview(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	out, err := h.svc.Overview(r.Context(), actor, access)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	dto := overviewDTO{
		Programs:     make([]programDTO, 0, len(out.Programs)),
		Groups:       make([]groupDTO, 0, len(out.Groups)),
		Competencies: make([]competencyDTO, 0, len(out.Competencies)),
		Paths:        make([]pathDTO, 0, len(out.Paths)),
		Assignments:  make([]assignmentViewDTO, 0, len(out.Assignments)),
	}
	for _, p := range out.Programs {
		dto.Programs = append(dto.Programs, toProgramDTO(p))
	}
	for _, g := range out.Groups {
		dto.Groups = append(dto.Groups, toGroupDTO(g))
	}
	for _, c := range out.Competencies {
		dto.Competencies = append(dto.Competencies, toCompetencyDTO(c))
	}
	for _, p := range out.Paths {
		dto.Paths = append(dto.Paths, toPathDTO(p))
	}
	for _, a := range out.Assignments {
		dto.Assignments = append(dto.Assignments, toAssignmentViewDTO(a))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, dto)
}

type createProgramRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// CreateProgram creates a draft training program.
func (h *Handler) CreateProgram(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var req createProgramRequest
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	p, err := h.svc.CreateProgram(r.Context(), actor, access, corpApp.ProgramInput{Name: req.Name, Description: req.Description})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, toProgramDTO(*p))
}

type createCompetencyRequest struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Description string `json:"description"`
	ScaleMin    int    `json:"scaleMin"`
	ScaleMax    int    `json:"scaleMax"`
}

// CreateCompetency adds a competency to the tenant framework.
func (h *Handler) CreateCompetency(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var req createCompetencyRequest
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	c, err := h.svc.CreateCompetency(r.Context(), actor, access, corpApp.CompetencyInput{
		Code: req.Code, Name: req.Name, Description: req.Description, ScaleMin: req.ScaleMin, ScaleMax: req.ScaleMax,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, toCompetencyDTO(*c))
}

type pathItemRequest struct {
	Title    string  `json:"title"`
	CourseID *string `json:"courseId"`
	Required bool    `json:"required"`
}

type createPathRequest struct {
	ProgramID    string            `json:"programId"`
	Name         string            `json:"name"`
	Description  string            `json:"description"`
	ValidityDays int               `json:"validityDays"`
	Items        []pathItemRequest `json:"items"`
}

// CreatePath creates a learning path with ordered items.
func (h *Handler) CreatePath(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var req createPathRequest
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	programID, ok := parseUUID(w, r, req.ProgramID, "programId")
	if !ok {
		return
	}
	items := make([]corpApp.PathItemInput, 0, len(req.Items))
	for _, item := range req.Items {
		var courseID *uuid.UUID
		if item.CourseID != nil && strings.TrimSpace(*item.CourseID) != "" {
			id, ok := parseUUID(w, r, *item.CourseID, "courseId")
			if !ok {
				return
			}
			courseID = &id
		}
		items = append(items, corpApp.PathItemInput{Title: item.Title, CourseID: courseID, Required: item.Required})
	}
	p, err := h.svc.CreatePath(r.Context(), actor, access, corpApp.PathInput{
		ProgramID: programID, Name: req.Name, Description: req.Description, ValidityDays: req.ValidityDays, Items: items,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, toPathDTO(*p))
}

type transitionRequest struct {
	To string `json:"to"`
}

// TransitionPath activates or archives a path.
func (h *Handler) TransitionPath(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	pathID, ok := parseUUID(w, r, chi.URLParam(r, "pathId"), "pathId")
	if !ok {
		return
	}
	var req transitionRequest
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	to := strings.TrimSpace(req.To)
	if to != corpDomain.StateActive && to != corpDomain.StateArchived {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "the target state must be active or archived"))
		return
	}
	p, err := h.svc.TransitionPath(r.Context(), actor, access, pathID, to)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, toPathDTO(*p))
}

type assignRequest struct {
	PathID        string  `json:"pathId"`
	LearnerUserID string  `json:"learnerUserId"`
	GroupID       *string `json:"groupId"`
	DueAt         string  `json:"dueAt"`
}

// AssignPath assigns an active path to an employee.
func (h *Handler) AssignPath(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var req assignRequest
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	pathID, ok := parseUUID(w, r, req.PathID, "pathId")
	if !ok {
		return
	}
	learnerID, ok := parseUUID(w, r, req.LearnerUserID, "learnerUserId")
	if !ok {
		return
	}
	dueAt, ok := parseTime(w, r, req.DueAt, "dueAt")
	if !ok {
		return
	}
	var groupID *uuid.UUID
	if req.GroupID != nil && strings.TrimSpace(*req.GroupID) != "" {
		id, ok := parseUUID(w, r, *req.GroupID, "groupId")
		if !ok {
			return
		}
		groupID = &id
	}
	a, err := h.svc.AssignPath(r.Context(), actor, access, corpApp.AssignmentInput{
		PathID: pathID, LearnerUserID: learnerID, GroupID: groupID, DueAt: dueAt,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, toAssignmentDTO(*a))
}

type extensionRequest struct {
	DueAt  string `json:"dueAt"`
	Reason string `json:"reason"`
}

// ExtendAssignment moves an assignment's due date.
func (h *Handler) ExtendAssignment(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	assignmentID, ok := parseUUID(w, r, chi.URLParam(r, "assignmentId"), "assignmentId")
	if !ok {
		return
	}
	var req extensionRequest
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	dueAt, ok := parseTime(w, r, req.DueAt, "dueAt")
	if !ok {
		return
	}
	a, err := h.svc.ExtendAssignment(r.Context(), actor, access, assignmentID, corpApp.ExtensionInput{DueAt: dueAt, Reason: req.Reason})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, toAssignmentDTO(*a))
}

// CompleteAssignment re-derives completion from the learning projection.
func (h *Handler) CompleteAssignment(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	assignmentID, ok := parseUUID(w, r, chi.URLParam(r, "assignmentId"), "assignmentId")
	if !ok {
		return
	}
	view, err := h.svc.CompleteAssignment(r.Context(), actor, access, assignmentID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, toAssignmentViewDTO(*view))
}

// Evidence returns competency evidence, filtered by query parameters.
func (h *Handler) Evidence(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	learnerID, ok := optionalQuery(w, r, "learnerId")
	if !ok {
		return
	}
	competencyID, ok := optionalQuery(w, r, "competencyId")
	if !ok {
		return
	}
	items, err := h.svc.Evidence(r.Context(), actor, access, learnerID, competencyID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]evidenceDTO, 0, len(items))
	for _, e := range items {
		out = append(out, toEvidenceDTO(e))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, out)
}

type recordEvidenceRequest struct {
	CompetencyID string `json:"competencyId"`
	LearnerID    string `json:"learnerId"`
	Score        int    `json:"score"`
	Source       string `json:"source"`
	Note         string `json:"note"`
}

// RecordEvidence stores a competency score.
func (h *Handler) RecordEvidence(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var req recordEvidenceRequest
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	competencyID, ok := parseUUID(w, r, req.CompetencyID, "competencyId")
	if !ok {
		return
	}
	learnerID, ok := parseUUID(w, r, req.LearnerID, "learnerId")
	if !ok {
		return
	}
	e, err := h.svc.RecordEvidence(r.Context(), actor, access, corpApp.EvidenceInput{
		CompetencyID: competencyID, LearnerID: learnerID, Score: req.Score, Source: req.Source, Note: req.Note,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, toEvidenceDTO(*e))
}

// ---------------------------------------------------------------------------
// Query helpers
// ---------------------------------------------------------------------------

func optionalQuery(w http.ResponseWriter, r *http.Request, key string) (*uuid.UUID, bool) {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return nil, true
	}
	id, err := uuid.Parse(raw)
	if err != nil || id == uuid.Nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, key+" must be a valid id"))
		return nil, false
	}
	return &id, true
}

func parseTime(w http.ResponseWriter, r *http.Request, raw, field string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, field+" is required"))
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, field+" must be an RFC3339 timestamp"))
		return time.Time{}, false
	}
	return t.UTC(), true
}

// ---------------------------------------------------------------------------
// Employee groups
// ---------------------------------------------------------------------------

// Groups lists employee groups with their manager and headcount.
func (h *Handler) Groups(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	out, err := h.svc.Overview(r.Context(), actor, access)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	groups := make([]groupDTO, 0, len(out.Groups))
	for _, g := range out.Groups {
		groups = append(groups, toGroupDTO(g))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, groups)
}

type createGroupRequest struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	BranchID    *string `json:"branchId"`
}

// CreateGroup creates an employee group.
func (h *Handler) CreateGroup(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var req createGroupRequest
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	var branchID *uuid.UUID
	if req.BranchID != nil && strings.TrimSpace(*req.BranchID) != "" {
		id, ok := parseUUID(w, r, *req.BranchID, "branchId")
		if !ok {
			return
		}
		branchID = &id
	}
	g, err := h.svc.CreateGroup(r.Context(), actor, access, corpApp.GroupInput{
		Name: req.Name, Description: req.Description, BranchID: branchID,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, toGroupDTO(*g))
}

// GroupMembers lists one group's membership.
func (h *Handler) GroupMembers(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	groupID, ok := parseUUID(w, r, chi.URLParam(r, "groupId"), "groupId")
	if !ok {
		return
	}
	out, err := h.svc.GroupMembers(r.Context(), actor, access, groupID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	members := make([]groupMemberDTO, 0, len(out))
	for _, m := range out {
		members = append(members, toGroupMemberDTO(m))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, members)
}

type addGroupMemberRequest struct {
	UserID string `json:"userId"`
	Role   string `json:"role"`
}

// AddGroupMember adds or updates one group membership.
func (h *Handler) AddGroupMember(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	groupID, ok := parseUUID(w, r, chi.URLParam(r, "groupId"), "groupId")
	if !ok {
		return
	}
	var req addGroupMemberRequest
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	userID, ok := parseUUID(w, r, req.UserID, "userId")
	if !ok {
		return
	}
	m, err := h.svc.AddGroupMember(r.Context(), actor, access, groupID, corpApp.GroupMemberInput{
		UserID: userID, Role: req.Role,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, toGroupMemberDTO(*m))
}

// RemoveGroupMember removes one membership row.
func (h *Handler) RemoveGroupMember(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	groupID, ok := parseUUID(w, r, chi.URLParam(r, "groupId"), "groupId")
	if !ok {
		return
	}
	userID, ok := parseUUID(w, r, chi.URLParam(r, "userId"), "userId")
	if !ok {
		return
	}
	if err := h.svc.RemoveGroupMember(r.Context(), actor, access, groupID, userID); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteNoContent(w, r)
}

type assignGroupRequest struct {
	PathID string `json:"pathId"`
	DueAt  string `json:"dueAt"`
}

type groupAssignmentDTO struct {
	GroupID string `json:"groupId"`
	PathID  string `json:"pathId"`
	Created int    `json:"created"`
	Skipped int    `json:"skipped"`
}

// AssignGroup fans an active path out to every active group member.
func (h *Handler) AssignGroup(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	groupID, ok := parseUUID(w, r, chi.URLParam(r, "groupId"), "groupId")
	if !ok {
		return
	}
	var req assignGroupRequest
	if err := httpapi.DecodeJSON(w, r, &req); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	pathID, ok := parseUUID(w, r, req.PathID, "pathId")
	if !ok {
		return
	}
	dueAt, err := time.Parse(time.RFC3339, strings.TrimSpace(req.DueAt))
	if err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "dueAt must be an RFC3339 timestamp"))
		return
	}
	out, err := h.svc.AssignPathToGroup(r.Context(), actor, access, corpApp.GroupAssignmentInput{
		PathID: pathID, GroupID: groupID, DueAt: dueAt,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, groupAssignmentDTO{
		GroupID: out.GroupID.String(), PathID: out.PathID.String(),
		Created: out.Created, Skipped: out.Skipped,
	})
}
