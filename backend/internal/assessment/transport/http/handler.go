// Package http exposes the WP05 evaluation use cases. Business rules live in
// the application/domain layers; handlers resolve verified scope, decode input
// and map results.
package http

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	assessmentApp "github.com/dexotic/dexotic-lms/backend/internal/assessment/application"
	assessmentDomain "github.com/dexotic/dexotic-lms/backend/internal/assessment/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/httpapi"
)

// Handler wires assessment use cases to HTTP.
type Handler struct {
	svc        *assessmentApp.Service
	workspaces assessmentApp.WorkspaceAccessor
}

// NewHandler builds the assessment transport.
func NewHandler(svc *assessmentApp.Service, workspaces assessmentApp.WorkspaceAccessor) *Handler {
	return &Handler{svc: svc, workspaces: workspaces}
}

// TenantRoutes mounts authenticated assessment routes.
func (h *Handler) TenantRoutes(r chi.Router) {
	r.Get("/tenants/{tenantSlug}/learning/question-bank", h.QuestionBank)
	r.Post("/tenants/{tenantSlug}/learning/questions", h.CreateQuestion)
	r.Put("/tenants/{tenantSlug}/learning/questions/{questionId}", h.UpdateQuestion)
	r.Get("/tenants/{tenantSlug}/learning/pools", h.ListPools)
	r.Post("/tenants/{tenantSlug}/learning/pools", h.CreatePool)
	r.Put("/tenants/{tenantSlug}/learning/pools/{poolId}/questions", h.ReplacePoolMembers)

	r.Get("/tenants/{tenantSlug}/learning/assessments", h.ListAssessments)
	r.Post("/tenants/{tenantSlug}/learning/assessments", h.CreateAssessment)
	r.Get("/tenants/{tenantSlug}/learning/assessments/{assessmentId}", h.GetAssessment)
	r.Put("/tenants/{tenantSlug}/learning/assessments/{assessmentId}/rules", h.SaveAssessmentRules)
	r.Post("/tenants/{tenantSlug}/learning/assessments/{assessmentId}/publish", h.PublishAssessment)

	r.Get("/tenants/{tenantSlug}/learning/assessments/{assessmentId}/attempt", h.GetAttempt)
	r.Post("/tenants/{tenantSlug}/learning/assessments/{assessmentId}/attempts", h.StartAttempt)
	r.Get("/tenants/{tenantSlug}/learning/attempts/{attemptId}", h.GetAttemptByID)
	r.Put("/tenants/{tenantSlug}/learning/attempts/{attemptId}", h.SaveAttempt)
	r.Post("/tenants/{tenantSlug}/learning/attempts/{attemptId}/submit", h.SubmitAttempt)
	r.Get("/tenants/{tenantSlug}/learning/assessments/{assessmentId}/result", h.LearnerResult)

	r.Get("/tenants/{tenantSlug}/learning/assessments/{assessmentId}/evaluation", h.ListEvaluation)
	r.Get("/tenants/{tenantSlug}/learning/attempts/{attemptId}/evaluation", h.GetEvaluation)
	r.Post("/tenants/{tenantSlug}/learning/attempts/{attemptId}/grade", h.GradeAttempt)
	r.Get("/tenants/{tenantSlug}/learning/gradebook", h.Gradebook)
	r.Post("/tenants/{tenantSlug}/learning/assessments/{assessmentId}/grades/publish", h.PublishGrades)

	r.Get("/tenants/{tenantSlug}/learning/assignments", h.ListAssignments)
	r.Post("/tenants/{tenantSlug}/learning/assignments", h.CreateAssignment)
	r.Get("/tenants/{tenantSlug}/learning/assignments/{assignmentId}", h.GetAssignment)
	r.Put("/tenants/{tenantSlug}/learning/assignments/{assignmentId}", h.SaveAssignment)
	r.Get("/tenants/{tenantSlug}/learning/assignments/{assignmentId}/learner", h.LearnerAssignment)
	r.Post("/tenants/{tenantSlug}/learning/assignments/{assignmentId}/submissions", h.SaveLearnerSubmission)
	r.Get("/tenants/{tenantSlug}/learning/assignments/{assignmentId}/submissions", h.ListSubmissions)
	r.Post("/tenants/{tenantSlug}/learning/submissions/{submissionId}/grade", h.GradeSubmission)

	r.Get("/tenants/{tenantSlug}/learning/exam-sessions", h.ListExamSessions)
	r.Post("/tenants/{tenantSlug}/learning/exam-sessions", h.ScheduleExamSession)
	r.Post("/tenants/{tenantSlug}/learning/exam-sessions/{sessionId}/incidents", h.RecordExamIncident)
	r.Get("/tenants/{tenantSlug}/learning/exam-incidents", h.ListExamIncidents)
	r.Post("/tenants/{tenantSlug}/learning/exam-incidents/{incidentId}/decision", h.DecideExamIncident)
	r.Post("/tenants/{tenantSlug}/learning/exam-incidents/{incidentId}/accommodation", h.GrantExamAccommodation)
}

func (h *Handler) requireAccess(w http.ResponseWriter, r *http.Request) (assessmentApp.WorkspaceAccess, authn.Actor, bool) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return assessmentApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	slug := chi.URLParam(r, "tenantSlug")
	if slug == "" {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "tenant slug required"))
		return assessmentApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	access, err := h.workspaces.WorkspaceAccess(r.Context(), actor, slug)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return assessmentApp.WorkspaceAccess{}, authn.Actor{}, false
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

func uuidStringPtr(id *uuid.UUID) *string {
	if id == nil || *id == uuid.Nil {
		return nil
	}
	s := id.String()
	return &s
}

func timePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

func timeString(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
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

func scopeOf(a assessmentApp.WorkspaceAccess) scopeDTO {
	return scopeDTO{TenantName: a.TenantName, Slug: a.TenantSlug, Preset: a.Preset, Lifecycle: a.Lifecycle, Role: a.Role}
}

type optionDTO struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type rubricLevelDTO struct {
	Label      string `json:"label"`
	Descriptor string `json:"descriptor"`
}

type rubricRowDTO struct {
	ID        string           `json:"id"`
	Criterion string           `json:"criterion"`
	Weight    int              `json:"weight"`
	Levels    []rubricLevelDTO `json:"levels"`
}

func rubricOf(rows []assessmentDomain.RubricRow) []rubricRowDTO {
	out := make([]rubricRowDTO, 0, len(rows))
	for _, row := range rows {
		levels := make([]rubricLevelDTO, 0, len(row.Levels))
		for _, level := range row.Levels {
			levels = append(levels, rubricLevelDTO{Label: level.Label, Descriptor: level.Descriptor})
		}
		out = append(out, rubricRowDTO{ID: row.ID, Criterion: row.Criterion, Weight: row.Weight, Levels: levels})
	}
	return out
}

func rubricInput(rows []rubricRowDTO) []assessmentDomain.RubricRow {
	out := make([]assessmentDomain.RubricRow, 0, len(rows))
	for _, row := range rows {
		levels := make([]assessmentDomain.RubricLevel, 0, len(row.Levels))
		for _, level := range row.Levels {
			levels = append(levels, assessmentDomain.RubricLevel{Label: level.Label, Descriptor: level.Descriptor})
		}
		out = append(out, assessmentDomain.RubricRow{ID: row.ID, Criterion: row.Criterion, Weight: row.Weight, Levels: levels})
	}
	return out
}

type questionDTO struct {
	ID                string      `json:"id"`
	Kind              string      `json:"kind"`
	Prompt            string      `json:"prompt"`
	Options           []optionDTO `json:"options"`
	CorrectOptions    []string    `json:"correctOptions,omitempty"`
	AcceptableAnswers []string    `json:"acceptableAnswers,omitempty"`
	Points            int         `json:"points"`
	Subject           string      `json:"subject"`
	Difficulty        string      `json:"difficulty"`
	Status            string      `json:"status"`
	Explanation       string      `json:"explanation"`
	PoolIDs           []string    `json:"poolIds"`
	CourseID          *string     `json:"courseId,omitempty"`
	CreatedAt         string      `json:"createdAt"`
	UpdatedAt         string      `json:"updatedAt"`
}

func questionOf(v assessmentApp.QuestionView) questionDTO {
	q := v.Question
	out := questionDTO{
		ID: q.ID.String(), Kind: string(q.Kind), Prompt: q.Prompt,
		Options: []optionDTO{}, CorrectOptions: q.CorrectOptions,
		AcceptableAnswers: q.AcceptableAnswers, Points: q.Points, Subject: q.Subject,
		Difficulty: q.Difficulty, Status: string(q.Status), Explanation: q.Explanation,
		PoolIDs: []string{}, CourseID: uuidStringPtr(q.CourseID),
		CreatedAt: timeString(q.CreatedAt), UpdatedAt: timeString(q.UpdatedAt),
	}
	for _, option := range q.Options {
		out.Options = append(out.Options, optionDTO{ID: option.ID, Label: option.Label})
	}
	for _, id := range v.PoolIDs {
		out.PoolIDs = append(out.PoolIDs, id.String())
	}
	return out
}

type poolDTO struct {
	ID            string  `json:"id"`
	Title         string  `json:"title"`
	Description   string  `json:"description"`
	CourseID      *string `json:"courseId,omitempty"`
	QuestionCount int     `json:"questionCount"`
	ApprovedCount int     `json:"approvedCount"`
	CreatedAt     string  `json:"createdAt"`
	UpdatedAt     string  `json:"updatedAt"`
}

func poolOf(v assessmentApp.PoolView) poolDTO {
	p := v.Pool
	return poolDTO{
		ID: p.ID.String(), Title: p.Title, Description: p.Description, CourseID: uuidStringPtr(p.CourseID),
		QuestionCount: p.QuestionCount, ApprovedCount: v.ApprovedCount,
		CreatedAt: timeString(p.CreatedAt), UpdatedAt: timeString(p.UpdatedAt),
	}
}

type assessmentDTO struct {
	ID               string   `json:"id"`
	CourseID         string   `json:"courseId"`
	CourseTitle      string   `json:"courseTitle"`
	PoolID           *string  `json:"poolId,omitempty"`
	Title            string   `json:"title"`
	Status           string   `json:"status"`
	AttemptsAllowed  int      `json:"attemptsAllowed"`
	TimeLimitMinutes int      `json:"timeLimitMinutes"`
	QuestionCount    int      `json:"questionCount"`
	Randomize        bool     `json:"randomize"`
	PassScore        int      `json:"passScore"`
	TotalPoints      int      `json:"totalPoints"`
	Release          string   `json:"release"`
	AllowedResources []string `json:"allowedResources"`
	AIRestriction    string   `json:"aiRestriction"`
	PoolSize         int      `json:"poolSize"`
	ApprovedCount    int      `json:"approvedCount"`
	PublishedAt      *string  `json:"publishedAt,omitempty"`
	CreatedAt        string   `json:"createdAt"`
	UpdatedAt        string   `json:"updatedAt"`
}

func assessmentOf(v assessmentApp.AssessmentView) assessmentDTO {
	a := v.Assessment
	return assessmentDTO{
		ID: a.ID.String(), CourseID: a.CourseID.String(), CourseTitle: v.CourseTitle,
		PoolID: uuidStringPtr(a.PoolID), Title: a.Title, Status: string(a.Status),
		AttemptsAllowed: a.AttemptsAllowed, TimeLimitMinutes: a.TimeLimitMinutes,
		QuestionCount: a.QuestionCount, Randomize: a.Randomize, PassScore: a.PassScore,
		TotalPoints: a.TotalPoints, Release: string(a.Release),
		AllowedResources: append([]string{}, a.AllowedResources...),
		AIRestriction:    a.AIRestriction, PoolSize: v.PoolSize, ApprovedCount: v.ApprovedCount,
		PublishedAt: timePtr(a.PublishedAt), CreatedAt: timeString(a.CreatedAt), UpdatedAt: timeString(a.UpdatedAt),
	}
}

type assignmentDTO struct {
	ID           string         `json:"id"`
	CourseID     string         `json:"courseId"`
	CourseTitle  string         `json:"courseTitle"`
	Title        string         `json:"title"`
	Instructions string         `json:"instructions"`
	Status       string         `json:"status"`
	DueAt        *string        `json:"dueAt,omitempty"`
	Timezone     string         `json:"timezone"`
	LatePolicy   string         `json:"latePolicy"`
	FeedbackMode string         `json:"feedbackMode"`
	Rubric       []rubricRowDTO `json:"rubric"`
	Submitted    int            `json:"submitted"`
	Graded       int            `json:"graded"`
	CreatedAt    string         `json:"createdAt"`
	UpdatedAt    string         `json:"updatedAt"`
}

func assignmentOf(v assessmentApp.AssignmentView) assignmentDTO {
	a := v.Assignment
	return assignmentDTO{
		ID: a.ID.String(), CourseID: a.CourseID.String(), CourseTitle: v.CourseTitle,
		Title: a.Title, Instructions: a.Instructions, Status: string(a.Status),
		DueAt: timePtr(a.DueAt), Timezone: a.Timezone, LatePolicy: a.LatePolicy,
		FeedbackMode: a.FeedbackMode, Rubric: rubricOf(a.Rubric), Submitted: v.Submitted,
		Graded: v.Graded, CreatedAt: timeString(a.CreatedAt), UpdatedAt: timeString(a.UpdatedAt),
	}
}

type answerDTO struct {
	ID            string      `json:"id"`
	QuestionID    string      `json:"questionId"`
	Prompt        string      `json:"prompt"`
	Kind          string      `json:"kind"`
	Options       []optionDTO `json:"options"`
	Answer        []string    `json:"answer"`
	Flagged       bool        `json:"flagged"`
	MaxPoints     int         `json:"maxPoints"`
	Awarded       *int        `json:"awarded,omitempty"`
	Feedback      string      `json:"feedback"`
	CorrectAnswer []string    `json:"correctAnswer,omitempty"`
	Acceptable    []string    `json:"acceptableAnswers,omitempty"`
}

func answerOf(a assessmentDomain.Answer, includeKey bool) answerDTO {
	out := answerDTO{
		ID: a.ID.String(), QuestionID: a.QuestionID.String(), Prompt: a.PromptSnapshot,
		Kind: string(a.KindSnapshot), Options: []optionDTO{}, Answer: append([]string{}, a.Answer...),
		Flagged: a.Flagged, MaxPoints: a.MaxPoints,
	}
	for _, option := range a.OptionsSnapshot {
		out.Options = append(out.Options, optionDTO{ID: option.ID, Label: option.Label})
	}
	if includeKey {
		out.Awarded = a.AwardedPoints
		out.Feedback = a.Feedback
		out.CorrectAnswer = a.CorrectSnapshot
		out.Acceptable = a.AcceptableSnapshot
	}
	return out
}

type attemptDTO struct {
	ID             string      `json:"id"`
	AssessmentID   string      `json:"assessmentId"`
	LearnerUserID  string      `json:"learnerUserId"`
	AttemptNumber  int         `json:"attemptNumber"`
	State          string      `json:"state"`
	StartedAt      string      `json:"startedAt"`
	DeadlineAt     *string     `json:"deadlineAt,omitempty"`
	SubmittedAt    *string     `json:"submittedAt,omitempty"`
	AutosavedAt    *string     `json:"autosavedAt,omitempty"`
	ObjectiveScore *int        `json:"objectiveScore"`
	ManualScore    *int        `json:"manualScore"`
	TotalScore     *int        `json:"totalScore"`
	IncidentFlag   bool        `json:"incidentFlag"`
	ReleasedAt     *string     `json:"releasedAt,omitempty"`
	Answers        []answerDTO `json:"answers"`
}

func attemptOf(a assessmentDomain.Attempt, includeKey bool) attemptDTO {
	out := attemptDTO{
		ID: a.ID.String(), AssessmentID: a.AssessmentID.String(), LearnerUserID: a.LearnerUserID.String(),
		AttemptNumber: a.AttemptNumber, State: string(a.State), StartedAt: timeString(a.StartedAt),
		DeadlineAt: timePtr(a.DeadlineAt), SubmittedAt: timePtr(a.SubmittedAt),
		AutosavedAt: timePtr(a.AutosavedAt), IncidentFlag: a.IncidentFlag,
		ReleasedAt: timePtr(a.ReleasedAt), Answers: []answerDTO{},
	}
	if includeKey {
		out.ObjectiveScore, out.ManualScore, out.TotalScore = &a.ObjectiveScore, &a.ManualScore, &a.TotalScore
	}
	for _, answer := range a.Answers {
		out.Answers = append(out.Answers, answerOf(answer, includeKey))
	}
	return out
}

// ---------------------------------------------------------------------------
// Question bank and pools
// ---------------------------------------------------------------------------

func (h *Handler) QuestionBank(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	courseID, ok := optionalQueryUUID(w, r)
	if !ok {
		return
	}
	view, err := h.svc.ListQuestionBank(r.Context(), actor, access, courseID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	questions := make([]questionDTO, 0, len(view.Questions))
	for _, q := range view.Questions {
		questions = append(questions, questionOf(q))
	}
	pools := make([]poolDTO, 0, len(view.Pools))
	for _, p := range view.Pools {
		pools = append(pools, poolOf(p))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access), "questions": questions, "pools": pools,
	})
}

type questionInputDTO struct {
	CourseID          *string     `json:"courseId"`
	Kind              string      `json:"kind"`
	Prompt            string      `json:"prompt"`
	Options           []optionDTO `json:"options"`
	CorrectOptions    []string    `json:"correctOptions"`
	AcceptableAnswers []string    `json:"acceptableAnswers"`
	Points            int         `json:"points"`
	Subject           string      `json:"subject"`
	Difficulty        string      `json:"difficulty"`
	Status            string      `json:"status"`
	Explanation       string      `json:"explanation"`
}

func (d questionInputDTO) toInput() (assessmentApp.QuestionInput, error) {
	in := assessmentApp.QuestionInput{
		Kind:              assessmentDomain.QuestionKind(d.Kind),
		Prompt:            d.Prompt,
		CorrectOptions:    d.CorrectOptions,
		AcceptableAnswers: d.AcceptableAnswers,
		Points:            d.Points,
		Subject:           d.Subject,
		Difficulty:        d.Difficulty,
		Status:            assessmentDomain.QuestionStatus(d.Status),
		Explanation:       d.Explanation,
	}
	for _, option := range d.Options {
		in.Options = append(in.Options, assessmentDomain.QuestionOption{ID: option.ID, Label: option.Label})
	}
	if d.CourseID != nil && strings.TrimSpace(*d.CourseID) != "" {
		id, err := uuid.Parse(strings.TrimSpace(*d.CourseID))
		if err != nil || id == uuid.Nil {
			return in, apperror.New(apperror.CodeValidation, "courseId must be a valid id")
		}
		in.CourseID = &id
	}
	return in, nil
}

func (h *Handler) CreateQuestion(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var dto questionInputDTO
	if err := httpapi.DecodeJSON(w, r, &dto); err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request body"))
		return
	}
	in, err := dto.toInput()
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	view, err := h.svc.CreateQuestion(r.Context(), actor, access, in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{"scope": scopeOf(access), "question": questionOf(view)})
}

func (h *Handler) UpdateQuestion(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "questionId"), "questionId")
	if !ok {
		return
	}
	var dto questionInputDTO
	if err := httpapi.DecodeJSON(w, r, &dto); err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request body"))
		return
	}
	in, err := dto.toInput()
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	view, err := h.svc.UpdateQuestion(r.Context(), actor, access, id, in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "question": questionOf(view)})
}

func (h *Handler) ListPools(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	courseID, ok := optionalQueryUUID(w, r)
	if !ok {
		return
	}
	pools, err := h.svc.ListPools(r.Context(), actor, access, courseID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]poolDTO, 0, len(pools))
	for _, p := range pools {
		out = append(out, poolOf(p))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "pools": out})
}

type poolInputDTO struct {
	CourseID    *string  `json:"courseId"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	QuestionIDs []string `json:"questionIds"`
}

func (d poolInputDTO) toInput() (assessmentApp.PoolInput, error) {
	in := assessmentApp.PoolInput{Title: d.Title, Description: d.Description}
	if d.CourseID != nil && strings.TrimSpace(*d.CourseID) != "" {
		id, err := uuid.Parse(strings.TrimSpace(*d.CourseID))
		if err != nil || id == uuid.Nil {
			return in, apperror.New(apperror.CodeValidation, "courseId must be a valid id")
		}
		in.CourseID = &id
	}
	for _, raw := range d.QuestionIDs {
		id, err := uuid.Parse(strings.TrimSpace(raw))
		if err != nil || id == uuid.Nil {
			return in, apperror.New(apperror.CodeValidation, "questionIds must contain valid ids")
		}
		in.QuestionIDs = append(in.QuestionIDs, id)
	}
	return in, nil
}

func (h *Handler) CreatePool(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var dto poolInputDTO
	if err := httpapi.DecodeJSON(w, r, &dto); err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request body"))
		return
	}
	in, err := dto.toInput()
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	view, err := h.svc.CreatePool(r.Context(), actor, access, in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{"scope": scopeOf(access), "pool": poolOf(view)})
}

type poolMembersDTO struct {
	QuestionIDs []string `json:"questionIds"`
}

func (h *Handler) ReplacePoolMembers(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "poolId"), "poolId")
	if !ok {
		return
	}
	var dto poolMembersDTO
	if err := httpapi.DecodeJSON(w, r, &dto); err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request body"))
		return
	}
	ids := make([]uuid.UUID, 0, len(dto.QuestionIDs))
	for _, raw := range dto.QuestionIDs {
		questionID, err := uuid.Parse(strings.TrimSpace(raw))
		if err != nil || questionID == uuid.Nil {
			httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "questionIds must contain valid ids"))
			return
		}
		ids = append(ids, questionID)
	}
	view, err := h.svc.ReplacePoolMembers(r.Context(), actor, access, id, ids)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "pool": poolOf(view)})
}

// ---------------------------------------------------------------------------
// Assessments
// ---------------------------------------------------------------------------

func (h *Handler) ListAssessments(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	courseID, ok := optionalQueryUUID(w, r)
	if !ok {
		return
	}
	assessments, err := h.svc.ListAssessments(r.Context(), actor, access, courseID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]assessmentDTO, 0, len(assessments))
	for _, a := range assessments {
		out = append(out, assessmentOf(a))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "assessments": out})
}

type assessmentInputDTO struct {
	CourseID         string   `json:"courseId"`
	PoolID           *string  `json:"poolId"`
	Title            string   `json:"title"`
	AttemptsAllowed  int      `json:"attemptsAllowed"`
	TimeLimitMinutes int      `json:"timeLimitMinutes"`
	QuestionCount    int      `json:"questionCount"`
	Randomize        bool     `json:"randomize"`
	PassScore        int      `json:"passScore"`
	Release          string   `json:"release"`
	AllowedResources []string `json:"allowedResources"`
	AIRestriction    string   `json:"aiRestriction"`
}

func (d assessmentInputDTO) toInput() (assessmentApp.AssessmentInput, error) {
	courseID, err := uuid.Parse(strings.TrimSpace(d.CourseID))
	if err != nil || courseID == uuid.Nil {
		return assessmentApp.AssessmentInput{}, apperror.New(apperror.CodeValidation, "courseId must be a valid id")
	}
	in := assessmentApp.AssessmentInput{
		CourseID: courseID, Title: d.Title, AttemptsAllowed: d.AttemptsAllowed,
		TimeLimitMinutes: d.TimeLimitMinutes, QuestionCount: d.QuestionCount,
		Randomize: d.Randomize, PassScore: d.PassScore,
		Release: assessmentDomain.ResultRelease(d.Release), AllowedResources: d.AllowedResources,
		AIRestriction: d.AIRestriction,
	}
	if d.PoolID != nil && strings.TrimSpace(*d.PoolID) != "" {
		poolID, err := uuid.Parse(strings.TrimSpace(*d.PoolID))
		if err != nil || poolID == uuid.Nil {
			return in, apperror.New(apperror.CodeValidation, "poolId must be a valid id")
		}
		in.PoolID = &poolID
	}
	return in, nil
}

func (h *Handler) CreateAssessment(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var dto assessmentInputDTO
	if err := httpapi.DecodeJSON(w, r, &dto); err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request body"))
		return
	}
	in, err := dto.toInput()
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	view, err := h.svc.CreateAssessment(r.Context(), actor, access, in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{"scope": scopeOf(access), "assessment": assessmentOf(view)})
}

func (h *Handler) GetAssessment(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "assessmentId"), "assessmentId")
	if !ok {
		return
	}
	view, err := h.svc.GetAssessment(r.Context(), actor, access, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	questions := make([]questionDTO, 0, len(view.Questions))
	for _, q := range view.Questions {
		questions = append(questions, questionOf(assessmentApp.QuestionView{Question: q}))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access), "assessment": assessmentOf(view), "questions": questions,
	})
}

func (h *Handler) SaveAssessmentRules(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "assessmentId"), "assessmentId")
	if !ok {
		return
	}
	var dto assessmentInputDTO
	if err := httpapi.DecodeJSON(w, r, &dto); err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request body"))
		return
	}
	in, err := dto.toInput()
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	view, err := h.svc.SaveAssessmentRules(r.Context(), actor, access, id, in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "assessment": assessmentOf(view)})
}

type publishDTO struct {
	Reason  string `json:"reason"`
	Confirm bool   `json:"confirm"`
}

func (h *Handler) PublishAssessment(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "assessmentId"), "assessmentId")
	if !ok {
		return
	}
	var dto publishDTO
	if err := httpapi.DecodeJSON(w, r, &dto); err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request body"))
		return
	}
	view, err := h.svc.PublishAssessment(r.Context(), actor, access, id, dto.Reason, dto.Confirm)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "assessment": assessmentOf(view)})
}

// ---------------------------------------------------------------------------
// Attempts
// ---------------------------------------------------------------------------

func (h *Handler) GetAttempt(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "assessmentId"), "assessmentId")
	if !ok {
		return
	}
	view, err := h.svc.GetAttempt(r.Context(), actor, access, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, learnerAttemptPayload(access, view))
}

func (h *Handler) StartAttempt(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "assessmentId"), "assessmentId")
	if !ok {
		return
	}
	view, err := h.svc.StartAttempt(r.Context(), actor, access, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, learnerAttemptPayload(access, view))
}

func (h *Handler) GetAttemptByID(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "attemptId"), "attemptId")
	if !ok {
		return
	}
	view, err := h.svc.GetAttemptByID(r.Context(), actor, access, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, learnerAttemptPayload(access, view))
}

type attemptSaveDTO struct {
	Answers []struct {
		QuestionID string    `json:"questionId"`
		Value      *string   `json:"value"`
		Values     *[]string `json:"values"`
	} `json:"answers"`
	Flagged []string `json:"flagged"`
}

func (d attemptSaveDTO) toInput() (assessmentApp.AttemptSaveInput, error) {
	in := assessmentApp.AttemptSaveInput{}
	for _, answer := range d.Answers {
		id, err := uuid.Parse(strings.TrimSpace(answer.QuestionID))
		if err != nil || id == uuid.Nil {
			return in, apperror.New(apperror.CodeValidation, "answers[].questionId must be a valid id")
		}
		if (answer.Value == nil) == (answer.Values == nil) {
			return in, apperror.New(apperror.CodeValidation, "supply exactly one of value or values")
		}
		values := []string{}
		if answer.Value != nil {
			values = append(values, *answer.Value)
		} else {
			values = *answer.Values
		}
		in.Answers = append(in.Answers, assessmentApp.AnswerInput{QuestionID: id, Values: values})
	}
	for _, raw := range d.Flagged {
		id, err := uuid.Parse(strings.TrimSpace(raw))
		if err != nil || id == uuid.Nil {
			return in, apperror.New(apperror.CodeValidation, "flagged must contain valid ids")
		}
		in.Flagged = append(in.Flagged, id)
	}
	return in, nil
}

func (h *Handler) SaveAttempt(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "attemptId"), "attemptId")
	if !ok {
		return
	}
	var dto attemptSaveDTO
	if err := httpapi.DecodeJSON(w, r, &dto); err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request body"))
		return
	}
	in, err := dto.toInput()
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	view, err := h.svc.SaveAttempt(r.Context(), actor, access, id, in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, learnerAttemptPayload(access, view))
}

func (h *Handler) SubmitAttempt(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "attemptId"), "attemptId")
	if !ok {
		return
	}
	var dto attemptSaveDTO
	if err := httpapi.DecodeJSON(w, r, &dto); err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request body"))
		return
	}
	in, err := dto.toInput()
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	view, err := h.svc.SubmitAttempt(r.Context(), actor, access, id, in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, learnerAttemptPayload(access, view))
}

func learnerAttemptPayload(access assessmentApp.WorkspaceAccess, view assessmentApp.LearnerAttemptView) map[string]any {
	payload := map[string]any{
		"scope":            scopeOf(access),
		"assessment":       assessmentOf(assessmentApp.AssessmentView{Assessment: view.Assessment, CourseTitle: view.CourseTitle}),
		"paper":            []answerDTO{},
		"secondsRemaining": view.SecondsRemaining,
	}
	answers := make([]answerDTO, 0, len(view.Paper))
	for _, a := range view.Paper {
		answers = append(answers, answerOf(a, false))
	}
	payload["paper"] = answers
	if view.Attempt == nil {
		payload["attempt"] = nil
	} else {
		payload["attempt"] = learnerResultAttemptOf(*view.Attempt)
	}
	return payload
}

func learnerResultAttemptOf(a assessmentApp.LearnerResultAttempt) attemptDTO {
	out := attemptDTO{
		ID: a.ID.String(), AssessmentID: a.AssessmentID.String(), LearnerUserID: a.LearnerUserID.String(),
		AttemptNumber: a.AttemptNumber, State: string(a.State), StartedAt: timeString(a.StartedAt),
		DeadlineAt: timePtr(a.DeadlineAt), SubmittedAt: timePtr(a.SubmittedAt),
		AutosavedAt: timePtr(a.AutosavedAt), IncidentFlag: a.IncidentFlag,
		ReleasedAt: timePtr(a.ReleasedAt), Answers: []answerDTO{},
		ObjectiveScore: a.ObjectiveScore, ManualScore: a.ManualScore, TotalScore: a.TotalScore,
	}
	for _, answer := range a.Answers {
		out.Answers = append(out.Answers, answerOf(answer, true))
	}
	return out
}

func (h *Handler) LearnerResult(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "assessmentId"), "assessmentId")
	if !ok {
		return
	}
	view, err := h.svc.GetLearnerResult(r.Context(), actor, access, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	answers := make([]answerDTO, 0, len(view.Answers))
	for _, a := range view.Answers {
		answers = append(answers, answerOf(a, view.State == "released"))
	}
	history := make([]attemptDTO, 0, len(view.History))
	for _, attempt := range view.History {
		history = append(history, learnerResultAttemptOf(attempt))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope":      scopeOf(access),
		"assessment": assessmentOf(assessmentApp.AssessmentView{Assessment: view.Assessment, CourseTitle: view.CourseTitle}),
		"state":      view.State,
		"attempt":    learnerResultAttemptOf(view.Attempt),
		"answers":    answers,
		"history":    history,
	})
}

// ---------------------------------------------------------------------------
// Evaluation
// ---------------------------------------------------------------------------

func (h *Handler) ListEvaluation(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "assessmentId"), "assessmentId")
	if !ok {
		return
	}
	items, err := h.svc.ListEvaluation(r.Context(), actor, access, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		out = append(out, evaluationItemPayload(item))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "items": out})
}

func evaluationItemPayload(item assessmentApp.EvaluationItem) map[string]any {
	return map[string]any{
		"attempt":         attemptOf(item.Attempt, true),
		"learnerName":     item.LearnerName,
		"assessmentTitle": item.AssessmentTitle,
		"courseTitle":     item.CourseTitle,
		"courseId":        item.CourseID.String(),
	}
}

func (h *Handler) GetEvaluation(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "attemptId"), "attemptId")
	if !ok {
		return
	}
	detail, err := h.svc.GetEvaluation(r.Context(), actor, access, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, evaluationPayload(access, detail))
}

func evaluationPayload(access assessmentApp.WorkspaceAccess, detail assessmentApp.EvaluationDetail) map[string]any {
	answers := make([]answerDTO, 0, len(detail.Answers))
	for _, a := range detail.Answers {
		answers = append(answers, answerOf(a, true))
	}
	return map[string]any{
		"scope":        scopeOf(access),
		"item":         evaluationItemPayload(detail.Item),
		"answers":      answers,
		"totalPoints":  detail.TotalPoints,
		"feedback":     detail.Feedback,
		"gradeChanged": detail.GradeChanged,
	}
}

type gradeAttemptDTO struct {
	Answers []struct {
		QuestionID string `json:"questionId"`
		Awarded    int    `json:"awarded"`
		Feedback   string `json:"feedback"`
	} `json:"answers"`
	Feedback string `json:"feedback"`
	Reason   string `json:"reason"`
}

func (h *Handler) GradeAttempt(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "attemptId"), "attemptId")
	if !ok {
		return
	}
	var dto gradeAttemptDTO
	if err := httpapi.DecodeJSON(w, r, &dto); err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request body"))
		return
	}
	in := assessmentApp.AttemptGradeInput{Feedback: dto.Feedback, Reason: dto.Reason}
	for _, answer := range dto.Answers {
		questionID, err := uuid.Parse(strings.TrimSpace(answer.QuestionID))
		if err != nil || questionID == uuid.Nil {
			httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "answers[].questionId must be a valid id"))
			return
		}
		in.Answers = append(in.Answers, assessmentApp.GradedAnswerInput{
			QuestionID: questionID, Awarded: answer.Awarded, Feedback: answer.Feedback,
		})
	}
	detail, err := h.svc.GradeAttempt(r.Context(), actor, access, id, in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, evaluationPayload(access, detail))
}

type publishGradesDTO struct {
	LearnerIDs []string `json:"learnerIds"`
	Reason     string   `json:"reason"`
}

func (h *Handler) PublishGrades(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	assessmentID, ok := parseUUID(w, r, chi.URLParam(r, "assessmentId"), "assessmentId")
	if !ok {
		return
	}
	var dto publishGradesDTO
	if err := httpapi.DecodeJSON(w, r, &dto); err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request body"))
		return
	}
	learnerIDs := make([]uuid.UUID, 0, len(dto.LearnerIDs))
	for _, raw := range dto.LearnerIDs {
		id, err := uuid.Parse(strings.TrimSpace(raw))
		if err != nil || id == uuid.Nil {
			httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "learnerIds must contain valid ids"))
			return
		}
		learnerIDs = append(learnerIDs, id)
	}
	publications, err := h.svc.PublishGrades(r.Context(), actor, access, assessmentID, learnerIDs, dto.Reason)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	published := make([]map[string]any, 0, len(publications))
	for _, p := range publications {
		published = append(published, map[string]any{
			"id": p.ID.String(), "learnerUserId": p.LearnerUserID.String(),
			"reason": p.Reason, "publishedAt": timeString(p.PublishedAt),
		})
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access), "published": published, "count": len(published),
	})
}

func (h *Handler) Gradebook(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	courseID, ok := optionalQueryUUID(w, r)
	if !ok {
		return
	}
	view, err := h.svc.Gradebook(r.Context(), actor, access, courseID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	assessments := make([]assessmentDTO, 0, len(view.Assessments))
	for _, a := range view.Assessments {
		assessments = append(assessments, assessmentOf(assessmentApp.AssessmentView{Assessment: a}))
	}
	rows := make([]map[string]any, 0, len(view.Rows))
	for _, row := range view.Rows {
		cells := map[string]any{}
		for assessmentID, cell := range row.Cells {
			entry := map[string]any{"state": cell.State}
			if cell.Score != nil {
				entry["score"] = *cell.Score
			}
			cells[assessmentID.String()] = entry
		}
		rows = append(rows, map[string]any{
			"learnerUserId": row.LearnerUserID.String(), "learnerName": row.LearnerName,
			"learnerEmail": row.LearnerEmail, "cells": cells,
		})
	}
	history := make([]map[string]any, 0, len(view.History))
	for _, rev := range view.History {
		history = append(history, map[string]any{
			"id": rev.ID.String(), "learnerUserId": rev.LearnerUserID.String(),
			"previousScore": rev.PreviousScore, "newScore": rev.NewScore,
			"reason": rev.Reason, "at": timeString(rev.CreatedAt),
		})
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access), "assessments": assessments, "rows": rows, "history": history,
	})
}

// ---------------------------------------------------------------------------
// Assignments
// ---------------------------------------------------------------------------

func (h *Handler) ListAssignments(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	courseID, ok := optionalQueryUUID(w, r)
	if !ok {
		return
	}
	assignments, err := h.svc.ListAssignments(r.Context(), actor, access, courseID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]assignmentDTO, 0, len(assignments))
	for _, a := range assignments {
		out = append(out, assignmentOf(a))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "assignments": out})
}

type assignmentInputDTO struct {
	CourseID     string         `json:"courseId"`
	Title        string         `json:"title"`
	Instructions string         `json:"instructions"`
	Status       string         `json:"status"`
	DueAt        *string        `json:"dueAt"`
	Timezone     string         `json:"timezone"`
	LatePolicy   string         `json:"latePolicy"`
	FeedbackMode string         `json:"feedbackMode"`
	Rubric       []rubricRowDTO `json:"rubric"`
}

func (d assignmentInputDTO) toInput() (assessmentApp.AssignmentInput, error) {
	courseID, err := uuid.Parse(strings.TrimSpace(d.CourseID))
	if err != nil || courseID == uuid.Nil {
		return assessmentApp.AssignmentInput{}, apperror.New(apperror.CodeValidation, "courseId must be a valid id")
	}
	in := assessmentApp.AssignmentInput{
		CourseID: courseID, Title: d.Title, Instructions: d.Instructions,
		Status: assessmentDomain.AssignmentStatus(d.Status), Timezone: d.Timezone,
		LatePolicy: d.LatePolicy, FeedbackMode: d.FeedbackMode, Rubric: rubricInput(d.Rubric),
	}
	if d.DueAt != nil && strings.TrimSpace(*d.DueAt) != "" {
		due, err := time.Parse(time.RFC3339, strings.TrimSpace(*d.DueAt))
		if err != nil {
			return in, apperror.New(apperror.CodeValidation, "dueAt must be an RFC3339 timestamp")
		}
		in.DueAt = &due
	}
	return in, nil
}

func (h *Handler) CreateAssignment(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var dto assignmentInputDTO
	if err := httpapi.DecodeJSON(w, r, &dto); err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request body"))
		return
	}
	in, err := dto.toInput()
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	view, err := h.svc.CreateAssignment(r.Context(), actor, access, in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{"scope": scopeOf(access), "assignment": assignmentOf(view)})
}

func (h *Handler) GetAssignment(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "assignmentId"), "assignmentId")
	if !ok {
		return
	}
	view, err := h.svc.GetAssignment(r.Context(), actor, access, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "assignment": assignmentOf(view)})
}

func (h *Handler) SaveAssignment(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "assignmentId"), "assignmentId")
	if !ok {
		return
	}
	var dto assignmentInputDTO
	if err := httpapi.DecodeJSON(w, r, &dto); err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request body"))
		return
	}
	in, err := dto.toInput()
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	view, err := h.svc.SaveAssignment(r.Context(), actor, access, id, in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "assignment": assignmentOf(view)})
}

func (h *Handler) LearnerAssignment(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "assignmentId"), "assignmentId")
	if !ok {
		return
	}
	view, err := h.svc.GetLearnerAssignment(r.Context(), actor, access, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, learnerAssignmentPayload(access, view))
}

type learnerSubmissionDTO struct {
	Text string `json:"text"`
}

func (h *Handler) SaveLearnerSubmission(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "assignmentId"), "assignmentId")
	if !ok {
		return
	}
	var dto learnerSubmissionDTO
	if err := httpapi.DecodeJSON(w, r, &dto); err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request body"))
		return
	}
	view, err := h.svc.SaveLearnerSubmission(r.Context(), actor, access, id, dto.Text)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, learnerAssignmentPayload(access, view))
}

func learnerAssignmentPayload(access assessmentApp.WorkspaceAccess, view assessmentApp.LearnerAssignmentView) map[string]any {
	payload := map[string]any{
		"scope": scopeOf(access), "assignment": assignmentOf(assessmentApp.AssignmentView{Assignment: view.Assignment, CourseTitle: view.CourseTitle}),
		"submission": nil,
	}
	if view.Submission != nil {
		s := view.Submission
		payload["submission"] = map[string]any{
			"id": s.ID.String(), "state": string(s.State), "text": s.TextContent,
			"submittedAt": timePtr(s.SubmittedAt), "gradeScore": s.GradeScore,
			"gradeFeedback": s.GradeFeedback, "gradedAt": timePtr(s.GradedAt),
			"gradeRevisionReason": s.GradeRevisionReason, "updatedAt": timeString(s.UpdatedAt),
		}
	}
	return payload
}

type gradeSubmissionDTO struct {
	Score    int    `json:"score"`
	Feedback string `json:"feedback"`
	Reason   string `json:"reason"`
}

func (h *Handler) ListSubmissions(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "assignmentId"), "assignmentId")
	if !ok {
		return
	}
	view, err := h.svc.ListSubmissions(r.Context(), actor, access, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]map[string]any, 0, len(view.Submissions))
	for _, submission := range view.Submissions {
		s := submission.Submission
		out = append(out, map[string]any{
			"id": s.ID.String(), "learnerUserId": s.LearnerUserID.String(),
			"learnerName": submission.LearnerName, "state": string(s.State),
			"text": s.TextContent, "submittedAt": timePtr(s.SubmittedAt),
			"gradeScore": s.GradeScore, "gradeFeedback": s.GradeFeedback,
			"gradedAt": timePtr(s.GradedAt), "gradeRevisionReason": s.GradeRevisionReason,
			"updatedAt": timeString(s.UpdatedAt),
		})
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access), "assignment": assignmentOf(assessmentApp.AssignmentView{Assignment: view.Assignment, CourseTitle: view.CourseTitle}),
		"submissions": out,
	})
}

func (h *Handler) GradeSubmission(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "submissionId"), "submissionId")
	if !ok {
		return
	}
	var dto gradeSubmissionDTO
	if err := httpapi.DecodeJSON(w, r, &dto); err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request body"))
		return
	}
	view, err := h.svc.GradeSubmission(r.Context(), actor, access, id, dto.Score, dto.Feedback, dto.Reason)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	s := view.Submission
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access),
		"submission": map[string]any{
			"id": s.ID.String(), "learnerUserId": s.LearnerUserID.String(),
			"learnerName": view.LearnerName, "state": string(s.State),
			"gradeScore": s.GradeScore, "gradeFeedback": s.GradeFeedback,
			"gradedAt": timePtr(s.GradedAt), "gradeRevisionReason": s.GradeRevisionReason,
			"updatedAt": timeString(s.UpdatedAt),
		},
	})
}

// ---------------------------------------------------------------------------
// CBT exams
// ---------------------------------------------------------------------------

func (h *Handler) ListExamSessions(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	sessions, err := h.svc.ListExamSessions(r.Context(), actor, access)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]sessionDTO, 0, len(sessions))
	for _, session := range sessions {
		out = append(out, sessionOf(session))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "sessions": out})
}

type sessionDTO struct {
	ID              string  `json:"id"`
	Title           string  `json:"title"`
	CourseID        string  `json:"courseId"`
	CourseTitle     string  `json:"courseTitle"`
	PoolID          *string `json:"poolId,omitempty"`
	QuestionCount   int     `json:"questionCount"`
	Capacity        int     `json:"capacity"`
	Registered      int     `json:"registered"`
	WindowStart     string  `json:"windowStart"`
	WindowEnd       string  `json:"windowEnd"`
	Timezone        string  `json:"timezone"`
	State           string  `json:"state"`
	EligibilityNote string  `json:"eligibilityNote"`
	CreatedAt       string  `json:"createdAt"`
	UpdatedAt       string  `json:"updatedAt"`
}

func sessionOf(v assessmentApp.SessionView) sessionDTO {
	s := v.Session
	return sessionDTO{
		ID: s.ID.String(), Title: s.Title, CourseID: s.CourseID.String(), CourseTitle: v.CourseTitle,
		PoolID: uuidStringPtr(s.PoolID), QuestionCount: s.QuestionCount, Capacity: s.Capacity,
		Registered: v.Registered, WindowStart: timeString(s.WindowStart), WindowEnd: timeString(s.WindowEnd),
		Timezone: s.Timezone, State: string(s.State), EligibilityNote: s.EligibilityNote,
		CreatedAt: timeString(s.CreatedAt), UpdatedAt: timeString(s.UpdatedAt),
	}
}

type sessionInputDTO struct {
	CourseTitle   string `json:"courseTitle"`
	PoolID        string `json:"poolId"`
	Title         string `json:"title"`
	QuestionCount int    `json:"questionCount"`
	Capacity      int    `json:"capacity"`
	WindowStart   string `json:"windowStart"`
	WindowEnd     string `json:"windowEnd"`
	Timezone      string `json:"timezone"`
}

func (h *Handler) ScheduleExamSession(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var dto sessionInputDTO
	if err := httpapi.DecodeJSON(w, r, &dto); err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request body"))
		return
	}
	poolID, err := uuid.Parse(strings.TrimSpace(dto.PoolID))
	if err != nil || poolID == uuid.Nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "poolId must be a valid id"))
		return
	}
	start, err := time.Parse(time.RFC3339, strings.TrimSpace(dto.WindowStart))
	if err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "windowStart must be an RFC3339 timestamp"))
		return
	}
	end, err := time.Parse(time.RFC3339, strings.TrimSpace(dto.WindowEnd))
	if err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "windowEnd must be an RFC3339 timestamp"))
		return
	}
	in := assessmentApp.SessionInput{
		CourseTitle: dto.CourseTitle, PoolID: poolID, Title: dto.Title,
		QuestionCount: dto.QuestionCount, Capacity: dto.Capacity,
		WindowStart: start, WindowEnd: end, Timezone: dto.Timezone,
	}
	view, err := h.svc.ScheduleExamSession(r.Context(), actor, access, in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{"scope": scopeOf(access), "session": sessionOf(view)})
}

type incidentReportDTO struct {
	Signal          string `json:"signal"`
	DurationSeconds int    `json:"durationSeconds"`
	OccurredAt      string `json:"occurredAt"`
}

func (h *Handler) RecordExamIncident(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	sessionID, ok := parseUUID(w, r, chi.URLParam(r, "sessionId"), "sessionId")
	if !ok {
		return
	}
	var dto incidentReportDTO
	if err := httpapi.DecodeJSON(w, r, &dto); err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request body"))
		return
	}
	occurredAt, err := time.Parse(time.RFC3339, strings.TrimSpace(dto.OccurredAt))
	if err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "occurredAt must be an RFC3339 timestamp"))
		return
	}
	view, err := h.svc.RecordExamIncident(r.Context(), actor, access, sessionID,
		assessmentDomain.IncidentSignal(dto.Signal), dto.DurationSeconds, occurredAt)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	payload := incidentOf(view, false)
	payload["scope"] = scopeOf(access)
	httpapi.WriteJSON(w, r, http.StatusCreated, payload)
}

type incidentDTO struct {
	ID                     string  `json:"id"`
	SessionID              string  `json:"sessionId"`
	SessionName            string  `json:"sessionName"`
	LearnerUserID          string  `json:"learnerUserId"`
	LearnerName            string  `json:"learnerName"`
	Signal                 string  `json:"signal"`
	OccurredAt             string  `json:"occurredAt"`
	DurationSeconds        int     `json:"durationSeconds"`
	State                  string  `json:"state"`
	AccommodationMinutes   int     `json:"accommodationMinutes"`
	AccommodationGrantedAt *string `json:"accommodationGrantedAt,omitempty"`
	AccommodationExpiresAt *string `json:"accommodationExpiresAt,omitempty"`
	Decision               *string `json:"decision,omitempty"`
	DecisionReason         string  `json:"decisionReason"`
	DecidedAt              *string `json:"decidedAt,omitempty"`
	CreatedAt              string  `json:"createdAt"`
}

func incidentOf(v assessmentApp.IncidentView, withHistory bool) map[string]any {
	i := v.Incident
	out := incidentDTO{
		ID: i.ID.String(), SessionID: i.SessionID.String(), SessionName: v.SessionName,
		LearnerUserID: i.LearnerUserID.String(), LearnerName: v.LearnerName, Signal: string(i.Signal),
		OccurredAt: timeString(i.OccurredAt), DurationSeconds: i.DurationSeconds, State: string(i.State),
		AccommodationMinutes: i.AccommodationMinutes, AccommodationGrantedAt: timePtr(i.AccommodationGrantedAt),
		AccommodationExpiresAt: timePtr(i.AccommodationExpiresAt), DecisionReason: i.DecisionReason,
		DecidedAt: timePtr(i.DecidedAt), CreatedAt: timeString(i.CreatedAt),
	}
	if i.Decision != "" {
		out.Decision = &i.Decision
	}
	payload := map[string]any{"incident": out}
	if withHistory {
		history := make([]map[string]any, 0, len(v.History))
		for _, event := range v.History {
			history = append(history, map[string]any{
				"id": event.ID.String(), "action": event.Action, "detail": event.Detail,
				"at": timeString(event.CreatedAt), "actorUserId": uuidStringPtr(event.ActorUserID),
			})
		}
		payload["history"] = history
	}
	return payload
}

func (h *Handler) ListExamIncidents(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	incidents, err := h.svc.ListExamIncidents(r.Context(), actor, access)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]map[string]any, 0, len(incidents))
	for _, incident := range incidents {
		out = append(out, incidentOf(incident, true))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "incidents": out})
}

type decisionDTO struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`
}

func (h *Handler) DecideExamIncident(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "incidentId"), "incidentId")
	if !ok {
		return
	}
	var dto decisionDTO
	if err := httpapi.DecodeJSON(w, r, &dto); err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request body"))
		return
	}
	view, err := h.svc.DecideExamIncident(r.Context(), actor, access, id, dto.Decision, dto.Reason)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	payload := incidentOf(view, true)
	payload["scope"] = scopeOf(access)
	httpapi.WriteJSON(w, r, http.StatusOK, payload)
}

type accommodationDTO struct {
	ExtraMinutes int    `json:"extraMinutes"`
	ExpiresAt    string `json:"expiresAt"`
	Reason       string `json:"reason"`
}

func (h *Handler) GrantExamAccommodation(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "incidentId"), "incidentId")
	if !ok {
		return
	}
	var dto accommodationDTO
	if err := httpapi.DecodeJSON(w, r, &dto); err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid request body"))
		return
	}
	expiresAt, err := time.Parse(time.RFC3339, strings.TrimSpace(dto.ExpiresAt))
	if err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "expiresAt must be an RFC3339 timestamp"))
		return
	}
	view, err := h.svc.GrantExamAccommodation(r.Context(), actor, access, id, dto.ExtraMinutes, expiresAt, dto.Reason)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	payload := incidentOf(view, true)
	payload["scope"] = scopeOf(access)
	httpapi.WriteJSON(w, r, http.StatusOK, payload)
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func optionalQueryUUID(w http.ResponseWriter, r *http.Request) (*uuid.UUID, bool) {
	raw := strings.TrimSpace(r.URL.Query().Get("courseId"))
	if raw == "" {
		return nil, true
	}
	id, err := uuid.Parse(raw)
	if err != nil || id == uuid.Nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "courseId must be a valid id"))
		return nil, false
	}
	return &id, true
}
