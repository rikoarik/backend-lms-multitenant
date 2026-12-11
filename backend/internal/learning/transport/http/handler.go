// Package http exposes the WP04 learning use cases. Business rules live in the
// application/domain layers; handlers resolve verified scope, decode input and
// map results.
package http

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	learningApp "github.com/dexotic/dexotic-lms/backend/internal/learning/application"
	learningDomain "github.com/dexotic/dexotic-lms/backend/internal/learning/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/httpapi"
)

// Handler wires learning use cases to HTTP.
type Handler struct {
	svc        *learningApp.Service
	workspaces learningApp.WorkspaceAccessor
}

// NewHandler builds the learning transport.
func NewHandler(svc *learningApp.Service, workspaces learningApp.WorkspaceAccessor) *Handler {
	return &Handler{svc: svc, workspaces: workspaces}
}

// TenantRoutes mounts authenticated learning routes.
func (h *Handler) TenantRoutes(r chi.Router) {
	r.Get("/tenants/{tenantSlug}/learning/courses", h.ListCourses)
	r.Post("/tenants/{tenantSlug}/learning/courses", h.CreateCourse)
	r.Get("/tenants/{tenantSlug}/learning/courses/{courseId}", h.GetCourse)
	r.Put("/tenants/{tenantSlug}/learning/courses/{courseId}/draft", h.SaveDraft)
	r.Patch("/tenants/{tenantSlug}/learning/courses/{courseId}/draft", h.UpdateDraftMetadata)
	r.Post("/tenants/{tenantSlug}/learning/courses/{courseId}/publish", h.Publish)
	r.Post("/tenants/{tenantSlug}/learning/courses/{courseId}/archive", h.Archive)
	r.Get("/tenants/{tenantSlug}/learning/courses/{courseId}/versions", h.Versions)
	r.Get("/tenants/{tenantSlug}/learning/offerings", h.ListOfferings)
	r.Post("/tenants/{tenantSlug}/learning/offerings", h.CreateOffering)
	r.Put("/tenants/{tenantSlug}/learning/offerings/{offeringId}", h.UpdateOffering)
	r.Get("/tenants/{tenantSlug}/learning/offerings/{offeringId}/enrollments", h.ListEnrollments)
	r.Post("/tenants/{tenantSlug}/learning/offerings/{offeringId}/enrollments", h.ApplyEnrollment)
	r.Get("/tenants/{tenantSlug}/learning/my-learning", h.MyLearning)
	r.Get("/tenants/{tenantSlug}/learning/offerings/{offeringId}/player", h.Player)
	r.Post("/tenants/{tenantSlug}/learning/offerings/{offeringId}/progress", h.SaveProgress)
}

func (h *Handler) requireAccess(w http.ResponseWriter, r *http.Request) (learningApp.WorkspaceAccess, authn.Actor, bool) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return learningApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	slug := chi.URLParam(r, "tenantSlug")
	if slug == "" {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "tenant slug required"))
		return learningApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	access, err := h.workspaces.WorkspaceAccess(r.Context(), actor, slug)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return learningApp.WorkspaceAccess{}, authn.Actor{}, false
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

type scopeDTO struct {
	TenantName string `json:"tenantName"`
	Slug       string `json:"slug"`
	Preset     string `json:"preset"`
	Lifecycle  string `json:"lifecycle"`
	Role       string `json:"role"`
}

func scopeOf(a learningApp.WorkspaceAccess) scopeDTO {
	return scopeDTO{TenantName: a.TenantName, Slug: a.TenantSlug, Preset: a.Preset, Lifecycle: a.Lifecycle, Role: a.Role}
}

type blockDTO struct {
	ID           string  `json:"id"`
	Kind         string  `json:"kind"`
	Title        string  `json:"title"`
	Body         string  `json:"body,omitempty"`
	Alt          string  `json:"alt,omitempty"`
	Captions     string  `json:"captions,omitempty"`
	MediaAssetID *string `json:"mediaAssetId,omitempty"`
	EmbedURL     string  `json:"embedUrl,omitempty"`
	Required     bool    `json:"required"`
	Note         string  `json:"note,omitempty"`
}

type lessonDTO struct {
	ID              string     `json:"id"`
	Title           string     `json:"title"`
	Kind            string     `json:"kind"`
	Required        bool       `json:"required"`
	DurationSeconds int        `json:"durationSeconds"`
	Note            string     `json:"note,omitempty"`
	Blocks          []blockDTO `json:"blocks"`
}

type sectionDTO struct {
	ID      string      `json:"id"`
	Title   string      `json:"title"`
	Lessons []lessonDTO `json:"lessons"`
}

type courseDTO struct {
	ID               string       `json:"id"`
	Title            string       `json:"title"`
	Objective        string       `json:"objective"`
	Locale           string       `json:"locale"`
	Visibility       string       `json:"visibility"`
	Prerequisite     string       `json:"prerequisite"`
	CompletionRule   string       `json:"completionRule"`
	Status           string       `json:"status"`
	OwnerName        string       `json:"ownerName"`
	DraftRevision    int          `json:"draftRevision"`
	SectionCount     int          `json:"sectionCount"`
	LessonCount      int          `json:"lessonCount"`
	CurrentVersionID string       `json:"currentVersionId,omitempty"`
	CurrentVersion   int          `json:"currentVersion"`
	CreatedAt        string       `json:"createdAt"`
	UpdatedAt        string       `json:"updatedAt"`
	PublishedAt      *string      `json:"publishedAt,omitempty"`
	ArchivedAt       *string      `json:"archivedAt,omitempty"`
	Sections         []sectionDTO `json:"sections"`
}

func blockOf(b learningDomain.Block) blockDTO {
	d := blockDTO{ID: b.ID.String(), Kind: string(b.Kind), Title: b.Title, Body: b.Body,
		Alt: b.Alt, Captions: b.Captions, EmbedURL: b.EmbedURL, Required: b.Required, Note: b.Note}
	if b.MediaAssetID != nil {
		id := b.MediaAssetID.String()
		d.MediaAssetID = &id
	}
	return d
}

func courseOf(v learningApp.CourseView) courseDTO {
	c := v.Course
	d := courseDTO{
		ID: c.ID.String(), Title: c.Title, Objective: c.Objective, Locale: c.Locale,
		Visibility: string(c.Visibility), Prerequisite: c.Prerequisite, CompletionRule: c.CompletionRule,
		Status: string(c.Status), OwnerName: v.OwnerName, DraftRevision: c.DraftRevision,
		SectionCount: c.SectionCount, LessonCount: c.LessonCount,
		CurrentVersion: c.CurrentVersion,
		CreatedAt:      c.CreatedAt.UTC().Format(time.RFC3339), UpdatedAt: c.UpdatedAt.UTC().Format(time.RFC3339),
		Sections: []sectionDTO{},
	}
	if c.CurrentVersionID != nil {
		d.CurrentVersionID = c.CurrentVersionID.String()
	}
	if c.PublishedAt != nil {
		s := c.PublishedAt.UTC().Format(time.RFC3339)
		d.PublishedAt = &s
	}
	if c.ArchivedAt != nil {
		s := c.ArchivedAt.UTC().Format(time.RFC3339)
		d.ArchivedAt = &s
	}
	for _, s := range c.Sections {
		sd := sectionDTO{ID: s.ID.String(), Title: s.Title, Lessons: []lessonDTO{}}
		for _, l := range s.Lessons {
			ld := lessonDTO{ID: l.ID.String(), Title: l.Title, Kind: string(l.Kind),
				Required: l.Required, DurationSeconds: l.DurationSeconds, Note: l.Note, Blocks: []blockDTO{}}
			for _, b := range l.Blocks {
				ld.Blocks = append(ld.Blocks, blockOf(b))
			}
			sd.Lessons = append(sd.Lessons, ld)
		}
		d.Sections = append(d.Sections, sd)
	}
	return d
}

type versionDTO struct {
	ID            string         `json:"id"`
	CourseID      string         `json:"courseId"`
	Version       int            `json:"version"`
	Status        string         `json:"status"`
	AuthorName    string         `json:"authorName"`
	ChangeSummary []string       `json:"changeSummary"`
	PublishedAt   string         `json:"publishedAt"`
	Content       versionContent `json:"content"`
}

type versionContent struct {
	Title          string           `json:"title"`
	Objective      string           `json:"objective"`
	Locale         string           `json:"locale"`
	Visibility     string           `json:"visibility"`
	Prerequisite   string           `json:"prerequisite"`
	CompletionRule string           `json:"completionRule"`
	Sections       []versionSection `json:"sections"`
}

type versionSection struct {
	ID      string          `json:"id"`
	Title   string          `json:"title"`
	Lessons []versionLesson `json:"lessons"`
}

type versionLesson struct {
	ID              string         `json:"id"`
	Title           string         `json:"title"`
	Kind            string         `json:"kind"`
	Required        bool           `json:"required"`
	DurationSeconds int            `json:"durationSeconds"`
	Note            string         `json:"note,omitempty"`
	Blocks          []versionBlock `json:"blocks"`
}

type versionBlock struct {
	ID           string  `json:"id"`
	Kind         string  `json:"kind"`
	Title        string  `json:"title"`
	Body         string  `json:"body,omitempty"`
	Alt          string  `json:"alt,omitempty"`
	Captions     string  `json:"captions,omitempty"`
	MediaAssetID *string `json:"mediaAssetId,omitempty"`
	EmbedURL     string  `json:"embedUrl,omitempty"`
	Required     bool    `json:"required"`
	Note         string  `json:"note,omitempty"`
}

func versionOf(v learningApp.VersionView) versionDTO {
	ver := v.Version
	d := versionDTO{ID: ver.ID.String(), CourseID: ver.CourseID.String(), Version: ver.Version,
		Status: string(ver.Status), AuthorName: v.AuthorName, ChangeSummary: ver.ChangeSummary,
		PublishedAt: ver.PublishedAt.UTC().Format(time.RFC3339)}
	d.Content = versionContent{
		Title: ver.Content.Title, Objective: ver.Content.Objective, Locale: ver.Content.Locale,
		Visibility: string(ver.Content.Visibility), Prerequisite: ver.Content.Prerequisite,
		CompletionRule: ver.Content.CompletionRule, Sections: []versionSection{},
	}
	for _, s := range ver.Content.Sections {
		vs := versionSection{ID: s.ID.String(), Title: s.Title, Lessons: []versionLesson{}}
		for _, l := range s.Lessons {
			vl := versionLesson{ID: l.ID.String(), Title: l.Title, Kind: string(l.Kind),
				Required: l.Required, DurationSeconds: l.DurationSeconds, Note: l.Note, Blocks: []versionBlock{}}
			for _, b := range l.Blocks {
				vb := versionBlock{ID: b.ID.String(), Kind: string(b.Kind), Title: b.Title,
					Body: b.Body, Alt: b.Alt, Captions: b.Captions, EmbedURL: b.EmbedURL,
					Required: b.Required, Note: b.Note}
				if b.MediaAssetID != nil {
					id := b.MediaAssetID.String()
					vb.MediaAssetID = &id
				}
				vl.Blocks = append(vl.Blocks, vb)
			}
			vs.Lessons = append(vs.Lessons, vl)
		}
		d.Content.Sections = append(d.Content.Sections, vs)
	}
	return d
}

type offeringDTO struct {
	ID               string  `json:"id"`
	CourseID         string  `json:"courseId"`
	CourseTitle      string  `json:"courseTitle"`
	CourseObjective  string  `json:"courseObjective"`
	CourseVisibility string  `json:"courseVisibility"`
	CoursePrereq     string  `json:"coursePrerequisite"`
	Mode             string  `json:"mode"`
	Cohort           *string `json:"cohort"`
	StartAt          *string `json:"startAt"`
	EndAt            *string `json:"endAt"`
	Timezone         string  `json:"timezone"`
	Capacity         int     `json:"capacity"`
	Enrolled         int     `json:"enrolled"`
	SeatsLeft        int     `json:"seatsLeft"`
	Status           string  `json:"status"`
	EnrollmentPolicy string  `json:"enrollmentPolicy"`
	Access           string  `json:"access"`
	AccessDuration   string  `json:"accessDuration"`
	BranchID         string  `json:"branchId,omitempty"`
	CreatedAt        string  `json:"createdAt"`
	UpdatedAt        string  `json:"updatedAt"`
}

func timePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

func offeringOf(v learningApp.OfferingView) offeringDTO {
	o := v.Offering
	d := offeringDTO{
		ID: o.ID.String(), CourseID: o.CourseID.String(), CourseTitle: v.CourseTitle,
		CourseObjective: v.CourseObjective, CourseVisibility: v.CourseVisibility,
		CoursePrereq: v.CoursePrerequisite,
		Mode:         string(o.Mode), Cohort: o.Cohort, StartAt: timePtr(o.StartAt), EndAt: timePtr(o.EndAt),
		Timezone: o.Timezone, Capacity: o.Capacity, Enrolled: v.Enrolled, SeatsLeft: v.SeatsLeft,
		Status: string(v.Status), EnrollmentPolicy: string(o.EnrollmentPolicy), Access: string(o.Access),
		AccessDuration: o.AccessDuration, CreatedAt: o.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: o.UpdatedAt.UTC().Format(time.RFC3339),
	}
	if o.BranchID != nil {
		d.BranchID = o.BranchID.String()
	}
	return d
}

type enrollmentDTO struct {
	ID               string  `json:"id"`
	OfferingID       string  `json:"offeringId"`
	LearnerUserID    string  `json:"learnerUserId,omitempty"`
	LearnerEmail     string  `json:"learnerEmail"`
	LearnerName      string  `json:"learnerName"`
	State            string  `json:"state"`
	WaitlistPosition *int    `json:"waitlistPosition"`
	Note             string  `json:"note,omitempty"`
	InvitedAt        *string `json:"invitedAt,omitempty"`
	EnrolledAt       *string `json:"enrolledAt,omitempty"`
	EndedAt          *string `json:"endedAt,omitempty"`
	CreatedAt        string  `json:"createdAt"`
	UpdatedAt        string  `json:"updatedAt"`
	// Progress is present on the learner home and omitted from rosters.
	Progress *progressDTO `json:"progress,omitempty"`
}

func enrollmentOf(v learningApp.EnrollmentView) enrollmentDTO {
	e := v.Enrollment
	d := enrollmentDTO{
		ID: e.ID.String(), OfferingID: e.OfferingID.String(), LearnerEmail: e.LearnerEmail,
		LearnerName: v.LearnerName, State: string(e.State), WaitlistPosition: e.WaitlistPosition,
		Note: e.Note, InvitedAt: timePtr(e.InvitedAt), EnrolledAt: timePtr(e.EnrolledAt),
		EndedAt: timePtr(e.EndedAt), CreatedAt: e.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: e.UpdatedAt.UTC().Format(time.RFC3339),
	}
	if e.LearnerUserID != nil {
		d.LearnerUserID = e.LearnerUserID.String()
	}
	if v.Progress.Total > 0 {
		p := progressOf(v.Progress)
		d.Progress = &p
	}
	return d
}

type outlineDTO struct {
	ID              string `json:"id"`
	Title           string `json:"title"`
	Kind            string `json:"kind"`
	Required        bool   `json:"required"`
	DurationSeconds int    `json:"durationSeconds"`
	Blocks          int    `json:"blocks"`
	Completed       bool   `json:"completed"`
}

type playerBlockDTO struct {
	versionBlock
	SourceStatus string `json:"sourceStatus,omitempty"`
}

type progressDTO struct {
	Completed int    `json:"completed"`
	Total     int    `json:"total"`
	Percent   int    `json:"percent"`
	Label     string `json:"label"`
}

func progressOf(p learningDomain.ProgressSummary) progressDTO {
	label := "Not started"
	if p.Percent > 0 {
		label = "In progress"
	}
	if p.Total > 0 && p.Completed >= p.Total {
		label = "Completed"
	}
	return progressDTO{Completed: p.Completed, Total: p.Total, Percent: p.Percent, Label: label}
}

// ---------------------------------------------------------------------------
// Request bodies
// ---------------------------------------------------------------------------

type blockRequest struct {
	ID           string  `json:"id"`
	Kind         string  `json:"kind"`
	Title        string  `json:"title"`
	Body         string  `json:"body"`
	Alt          string  `json:"alt"`
	Captions     string  `json:"captions"`
	MediaAssetID *string `json:"mediaAssetId"`
	EmbedURL     string  `json:"embedUrl"`
	Required     bool    `json:"required"`
	Note         string  `json:"note"`
}

type lessonRequest struct {
	ID              string         `json:"id"`
	Title           string         `json:"title"`
	Kind            string         `json:"kind"`
	Required        bool           `json:"required"`
	DurationSeconds int            `json:"durationSeconds"`
	Note            string         `json:"note"`
	Blocks          []blockRequest `json:"blocks"`
}

type sectionRequest struct {
	ID      string          `json:"id"`
	Title   string          `json:"title"`
	Lessons []lessonRequest `json:"lessons"`
}

type courseRequest struct {
	Title          string           `json:"title"`
	Objective      string           `json:"objective"`
	Locale         string           `json:"locale"`
	Visibility     string           `json:"visibility"`
	Prerequisite   string           `json:"prerequisite"`
	CompletionRule string           `json:"completionRule"`
	BranchID       string           `json:"branchId"`
	Sections       []sectionRequest `json:"sections"`
	BaseVersionID  string           `json:"baseVersionId"`
}

type publishRequest struct {
	Reason  string `json:"reason"`
	Confirm bool   `json:"confirm"`
}

type offeringRequest struct {
	CourseID         string `json:"courseId"`
	Mode             string `json:"mode"`
	Cohort           string `json:"cohort"`
	StartAt          string `json:"startAt"`
	EndAt            string `json:"endAt"`
	Timezone         string `json:"timezone"`
	Capacity         int    `json:"capacity"`
	EnrollmentPolicy string `json:"enrollmentPolicy"`
	Access           string `json:"access"`
	AccessDuration   string `json:"accessDuration"`
	Status           string `json:"status"`
	BranchID         string `json:"branchId"`
}

type enrollmentRequest struct {
	LearnerEmail string `json:"learnerEmail"`
	Action       string `json:"action"`
	Note         string `json:"note"`
}

type progressRequest struct {
	LessonID   string `json:"lessonId"`
	Seconds    int    `json:"seconds"`
	Complete   bool   `json:"complete"`
	Bookmarked *bool  `json:"bookmarked"`
}

func optionalUUID(raw string) (*uuid.UUID, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	id, err := uuid.Parse(raw)
	if err != nil || id == uuid.Nil {
		return nil, apperror.New(apperror.CodeValidation, "invalid id")
	}
	return &id, nil
}

func parseTime(raw string) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, apperror.New(apperror.CodeValidation, "invalid timestamp; use RFC3339")
	}
	return &t, nil
}

func (in courseRequest) toInput() (learningApp.CourseInput, error) {
	out := learningApp.CourseInput{
		Title: in.Title, Objective: in.Objective, Locale: in.Locale,
		Visibility: learningDomain.Visibility(in.Visibility), Prerequisite: in.Prerequisite,
		CompletionRule: in.CompletionRule,
	}
	branch, err := optionalUUID(in.BranchID)
	if err != nil {
		return out, err
	}
	out.BranchID = branch
	base, err := optionalUUID(in.BaseVersionID)
	if err != nil {
		return out, err
	}
	out.BaseVersionID = base
	for _, sIn := range in.Sections {
		sid, err := optionalUUID(sIn.ID)
		if err != nil {
			return out, err
		}
		sec := learningApp.SectionInput{Title: sIn.Title}
		if sid != nil {
			sec.ID = *sid
		}
		for _, lIn := range sIn.Lessons {
			lid, err := optionalUUID(lIn.ID)
			if err != nil {
				return out, err
			}
			lesson := learningApp.LessonInput{
				Title: lIn.Title, Kind: learningDomain.LessonKind(lIn.Kind),
				Required: lIn.Required, DurationSeconds: lIn.DurationSeconds, Note: lIn.Note,
			}
			if lid != nil {
				lesson.ID = *lid
			}
			for _, bIn := range lIn.Blocks {
				bid, err := optionalUUID(bIn.ID)
				if err != nil {
					return out, err
				}
				mediaID, err := optionalUUID(valueOr(bIn.MediaAssetID))
				if err != nil {
					return out, err
				}
				block := learningApp.BlockInput{
					Kind: learningDomain.BlockKind(bIn.Kind), Title: bIn.Title, Body: bIn.Body,
					Alt: bIn.Alt, Captions: bIn.Captions, MediaAssetID: mediaID,
					EmbedURL: bIn.EmbedURL, Required: bIn.Required, Note: bIn.Note,
				}
				if bid != nil {
					block.ID = *bid
				}
				lesson.Blocks = append(lesson.Blocks, block)
			}
			sec.Lessons = append(sec.Lessons, lesson)
		}
		out.Sections = append(out.Sections, sec)
	}
	return out, nil
}

func valueOr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (in offeringRequest) toInput() (learningApp.OfferingInput, error) {
	out := learningApp.OfferingInput{
		Mode: learningDomain.OfferingMode(in.Mode), Timezone: in.Timezone, Capacity: in.Capacity,
		EnrollmentPolicy: learningDomain.EnrollmentPolicy(in.EnrollmentPolicy),
		Access:           learningDomain.OfferingAccess(in.Access),
		AccessDuration:   in.AccessDuration, Status: learningDomain.OfferingStatus(in.Status),
	}
	if in.CourseID != "" {
		id, err := uuid.Parse(strings.TrimSpace(in.CourseID))
		if err != nil || id == uuid.Nil {
			return out, apperror.New(apperror.CodeValidation, "courseId must be a valid id")
		}
		out.CourseID = id
	}
	start, err := parseTime(in.StartAt)
	if err != nil {
		return out, err
	}
	end, err := parseTime(in.EndAt)
	if err != nil {
		return out, err
	}
	out.StartAt, out.EndAt = start, end
	if strings.TrimSpace(in.Cohort) != "" {
		cohort := strings.TrimSpace(in.Cohort)
		out.Cohort = &cohort
	}
	branch, err := optionalUUID(in.BranchID)
	if err != nil {
		return out, err
	}
	out.BranchID = branch
	return out, nil
}

// ---------------------------------------------------------------------------
// Handlers
// ---------------------------------------------------------------------------

// ListCourses returns the tenant course list.
func (h *Handler) ListCourses(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var branchID *uuid.UUID
	if raw := r.URL.Query().Get("branchId"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid branch filter"))
			return
		}
		branchID = &id
	}
	views, err := h.svc.ListCourses(r.Context(), actor, access, branchID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	courses := make([]courseDTO, 0, len(views))
	for _, v := range views {
		courses = append(courses, courseOf(v))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access), "courses": courses,
	})
}

// GetCourse returns one course and its draft.
func (h *Handler) GetCourse(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "courseId"), "courseId")
	if !ok {
		return
	}
	view, err := h.svc.GetCourse(r.Context(), actor, access, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access), "course": courseOf(view),
	})
}

// CreateCourse creates a new draft.
func (h *Handler) CreateCourse(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var body courseRequest
	if err := httpapi.DecodeJSON(w, r, &body); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	in, err := body.toInput()
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	view, err := h.svc.CreateCourse(r.Context(), actor, access, in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{
		"scope": scopeOf(access), "course": courseOf(view),
	})
}

// UpdateDraftMetadata changes only the title and objective.
func (h *Handler) UpdateDraftMetadata(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "courseId"), "courseId")
	if !ok {
		return
	}
	var body struct {
		Title     *string `json:"title"`
		Objective *string `json:"objective"`
	}
	if err := httpapi.DecodeJSON(w, r, &body); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if body.Title == nil || body.Objective == nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "title and objective required"))
		return
	}
	view, err := h.svc.UpdateDraftMetadata(r.Context(), actor, access, id, *body.Title, *body.Objective)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"scope": scopeOf(access), "course": courseOf(view)})
}

// SaveDraft replaces the working draft.
func (h *Handler) SaveDraft(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "courseId"), "courseId")
	if !ok {
		return
	}
	var body struct {
		courseRequest
		ExpectedDraftRevision *int `json:"expectedDraftRevision"`
	}
	if err := httpapi.DecodeJSON(w, r, &body); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	in, err := body.toInput()
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if body.ExpectedDraftRevision != nil && *body.ExpectedDraftRevision < 1 {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "expected draft revision must be positive"))
		return
	}
	in.ExpectedDraftRevision = body.ExpectedDraftRevision
	view, err := h.svc.SaveDraft(r.Context(), actor, access, id, in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access), "course": courseOf(view),
	})
}

// Publish freezes the draft into a new version.
func (h *Handler) Publish(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "courseId"), "courseId")
	if !ok {
		return
	}
	var body publishRequest
	if err := httpapi.DecodeJSON(w, r, &body); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	view, err := h.svc.Publish(r.Context(), actor, access, id, body.Reason, body.Confirm)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access), "version": versionOf(view),
	})
}

// Archive retires a course.
func (h *Handler) Archive(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "courseId"), "courseId")
	if !ok {
		return
	}
	if err := h.svc.Archive(r.Context(), actor, access, id); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteNoContent(w, r)
}

// Versions returns the course version timeline.
func (h *Handler) Versions(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "courseId"), "courseId")
	if !ok {
		return
	}
	course, versions, err := h.svc.Versions(r.Context(), actor, access, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]versionDTO, 0, len(versions))
	for _, v := range versions {
		out = append(out, versionOf(v))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access), "course": courseOf(course), "versions": out,
	})
}

// ListOfferings returns offerings with seat usage.
func (h *Handler) ListOfferings(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var courseID *uuid.UUID
	if raw := r.URL.Query().Get("courseId"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid course filter"))
			return
		}
		courseID = &id
	}
	views, err := h.svc.ListOfferings(r.Context(), actor, access, courseID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]offeringDTO, 0, len(views))
	for _, v := range views {
		out = append(out, offeringOf(v))
	}
	courses, err := h.svc.ListCourses(r.Context(), actor, access, nil)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	courseList := make([]map[string]string, 0, len(courses))
	for _, c := range courses {
		if c.Course.Status != learningDomain.CoursePublished {
			continue
		}
		courseList = append(courseList, map[string]string{"id": c.Course.ID.String(), "title": c.Course.Title})
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access), "offerings": out, "courses": courseList,
	})
}

// CreateOffering schedules a published course.
func (h *Handler) CreateOffering(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var body offeringRequest
	if err := httpapi.DecodeJSON(w, r, &body); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	in, err := body.toInput()
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	view, err := h.svc.CreateOffering(r.Context(), actor, access, in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{
		"scope": scopeOf(access), "offering": offeringOf(view),
	})
}

// UpdateOffering edits an offering.
func (h *Handler) UpdateOffering(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "offeringId"), "offeringId")
	if !ok {
		return
	}
	var body offeringRequest
	if err := httpapi.DecodeJSON(w, r, &body); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	in, err := body.toInput()
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	view, err := h.svc.UpdateOffering(r.Context(), actor, access, id, in)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access), "offering": offeringOf(view),
	})
}

// ListEnrollments returns the roster for one offering.
func (h *Handler) ListEnrollments(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "offeringId"), "offeringId")
	if !ok {
		return
	}
	offering, list, err := h.svc.Enrollments(r.Context(), actor, access, id)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]enrollmentDTO, 0, len(list))
	counts := map[string]int{"enrolled": 0, "waitlisted": 0, "invited": 0, "revoked": 0}
	for _, e := range list {
		out = append(out, enrollmentOf(e))
		counts[string(e.Enrollment.State)]++
	}
	counts["capacity"] = offering.Offering.Capacity
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access), "offering": offeringOf(offering), "enrollments": out, "counts": counts,
	})
}

// ApplyEnrollment invites, enrolls, waitlists, withdraws or revokes.
func (h *Handler) ApplyEnrollment(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "offeringId"), "offeringId")
	if !ok {
		return
	}
	var body enrollmentRequest
	if err := httpapi.DecodeJSON(w, r, &body); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	action := learningDomain.EnrollmentAction(strings.TrimSpace(body.Action))
	switch action {
	case learningDomain.ActionInvite, learningDomain.ActionEnroll, learningDomain.ActionWaitlist,
		learningDomain.ActionWithdraw, learningDomain.ActionRevoke:
	default:
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid enrollment action"))
		return
	}
	view, err := h.svc.ApplyEnrollment(r.Context(), actor, access, id, body.LearnerEmail, action, body.Note)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]any{
		"scope": scopeOf(access), "enrollment": enrollmentOf(view),
	})
}

// MyLearning returns the learner's enrollments and discovery.
func (h *Handler) MyLearning(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	view, err := h.svc.MyLearning(r.Context(), actor, access)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	enrollments := make([]enrollmentDTO, 0, len(view.Enrollments))
	for _, e := range view.Enrollments {
		enrollments = append(enrollments, enrollmentOf(e))
	}
	offerings := make([]offeringDTO, 0, len(view.Offerings))
	for _, o := range view.Offerings {
		offerings = append(offerings, offeringOf(o))
	}
	discovery := make([]offeringDTO, 0, len(view.Discovery))
	for _, o := range view.Discovery {
		discovery = append(discovery, offeringOf(o))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access), "enrollments": enrollments, "offerings": offerings, "discovery": discovery,
	})
}

// Player returns one lesson with outline, media status and progress.
func (h *Handler) Player(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "offeringId"), "offeringId")
	if !ok {
		return
	}
	var lessonID *uuid.UUID
	if raw := r.URL.Query().Get("lessonId"); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid lessonId"))
			return
		}
		lessonID = &parsed
	}
	view, err := h.svc.Player(r.Context(), actor, access, id, lessonID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	outline := make([]outlineDTO, 0, len(view.Outline))
	for _, o := range view.Outline {
		outline = append(outline, outlineDTO{ID: o.ID.String(), Title: o.Title, Kind: string(o.Kind),
			Required: o.Required, DurationSeconds: o.DurationSeconds, Blocks: o.Blocks, Completed: o.Completed})
	}
	blocks := make([]playerBlockDTO, 0, len(view.Blocks))
	for _, b := range view.Blocks {
		vb := versionBlock{ID: b.Block.ID.String(), Kind: string(b.Block.Kind), Title: b.Block.Title,
			Body: b.Block.Body, Alt: b.Block.Alt, Captions: b.Block.Captions, EmbedURL: b.Block.EmbedURL,
			Required: b.Block.Required, Note: b.Block.Note}
		if b.Block.MediaAssetID != nil {
			mid := b.Block.MediaAssetID.String()
			vb.MediaAssetID = &mid
		}
		blocks = append(blocks, playerBlockDTO{versionBlock: vb, SourceStatus: b.SourceStatus})
	}
	lesson := map[string]any{"id": "", "title": "", "kind": "", "blocks": blocks, "note": ""}
	if view.Lesson != nil {
		lesson = map[string]any{
			"id": view.Lesson.ID.String(), "title": view.Lesson.Title, "kind": string(view.Lesson.Kind),
			"blocks": blocks, "note": view.Lesson.Note,
		}
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{
		"scope": scopeOf(access),
		"offering": map[string]any{
			"id": view.Offering.ID.String(), "courseTitle": view.Course.Title,
			"startAt": timePtr(view.Offering.StartAt), "endAt": timePtr(view.Offering.EndAt),
			"timezone": view.Offering.Timezone, "mode": string(view.Offering.Mode),
			"instructor": view.OwnerName,
		},
		"course":   map[string]any{"id": view.Course.ID.String(), "title": view.Course.Title, "objective": view.Course.Objective},
		"version":  map[string]any{"id": view.Version.ID.String(), "version": view.Version.Version},
		"section":  view.Section,
		"lesson":   lesson,
		"outline":  outline,
		"progress": progressOf(view.Progress),
		"ai": map[string]any{
			"state": "restricted", "restrictionReason": "The grounded tutor ships with the AI work package.",
			"policy": "AI never changes grades, billing or permissions.",
		},
	})
}

// SaveProgress records lesson progress.
func (h *Handler) SaveProgress(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	offeringID, ok := parseUUID(w, r, chi.URLParam(r, "offeringId"), "offeringId")
	if !ok {
		return
	}
	var body progressRequest
	if err := httpapi.DecodeJSON(w, r, &body); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	lessonID, err := uuid.Parse(strings.TrimSpace(body.LessonID))
	if err != nil || lessonID == uuid.Nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "lessonId is required"))
		return
	}
	summary, err := h.svc.SaveProgress(r.Context(), actor, access, offeringID, lessonID,
		body.Seconds, body.Complete, body.Bookmarked)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"progress": progressOf(summary)})
}
