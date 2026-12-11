// Package http exposes the WP10 school use cases. Business rules live in the
// application and domain layers; handlers resolve verified scope, decode input
// and map results. Every route is provisional and not a G0–G5 approval.
package http

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	schoolApp "github.com/dexotic/dexotic-lms/internal/school/application"
	schoolDomain "github.com/dexotic/dexotic-lms/internal/school/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/httpapi"
)

// Handler wires school use cases to HTTP.
type Handler struct {
	svc        *schoolApp.Service
	workspaces schoolApp.WorkspaceAccessor
}

// NewHandler builds the school transport.
func NewHandler(svc *schoolApp.Service, workspaces schoolApp.WorkspaceAccessor) *Handler {
	return &Handler{svc: svc, workspaces: workspaces}
}

// TenantRoutes mounts authenticated school routes.
func (h *Handler) TenantRoutes(r chi.Router) {
	r.Get("/tenants/{tenantSlug}/school/academic", h.Academic)

	r.Post("/tenants/{tenantSlug}/school/academic-years", h.CreateYear)
	r.Post("/tenants/{tenantSlug}/school/academic-years/{yearId}/transition", h.TransitionYear)
	r.Post("/tenants/{tenantSlug}/school/terms", h.CreateTerm)
	r.Post("/tenants/{tenantSlug}/school/terms/{termId}/transition", h.TransitionTerm)
	r.Post("/tenants/{tenantSlug}/school/classes", h.CreateClass)

	r.Get("/tenants/{tenantSlug}/school/classes/{classId}/roster", h.Roster)
	r.Post("/tenants/{tenantSlug}/school/classes/{classId}/roster", h.AddRosterMember)

	r.Get("/tenants/{tenantSlug}/school/classes/{classId}/attendance", h.Attendance)
	r.Post("/tenants/{tenantSlug}/school/attendance", h.RecordAttendance)
	r.Get("/tenants/{tenantSlug}/school/attendance/{attendanceId}/corrections", h.AttendanceCorrections)
	r.Post("/tenants/{tenantSlug}/school/attendance/{attendanceId}/corrections", h.CorrectAttendance)

	r.Get("/tenants/{tenantSlug}/school/terms/{termId}/report-cards", h.ReportCards)
	r.Post("/tenants/{tenantSlug}/school/terms/{termId}/report-cards/{learnerId}/publish", h.PublishReportCard)
	r.Post("/tenants/{tenantSlug}/school/promotions", h.PromoteClass)

	r.Get("/tenants/{tenantSlug}/school/guardians", h.Guardians)
	r.Post("/tenants/{tenantSlug}/school/guardians", h.AddGuardian)
	r.Post("/tenants/{tenantSlug}/school/guardians/{guardianId}/verify", h.VerifyGuardian)
	r.Post("/tenants/{tenantSlug}/school/guardians/{guardianId}/consent", h.SetGuardianConsent)
	r.Post("/tenants/{tenantSlug}/school/guardians/{guardianId}/revoke", h.RevokeGuardian)
	r.Get("/tenants/{tenantSlug}/school/guardian-portal", h.GuardianPortal)

	r.Get("/tenants/{tenantSlug}/school/tuition", h.Tuition)
	r.Post("/tenants/{tenantSlug}/school/tuition/invoices", h.CreateTuitionInvoice)
	r.Post("/tenants/{tenantSlug}/school/live-sessions", h.ScheduleLive)
}

func (h *Handler) requireAccess(w http.ResponseWriter, r *http.Request) (schoolApp.WorkspaceAccess, authn.Actor, bool) {
	actor, err := authn.RequireActor(r.Context())
	if err != nil {
		httpapi.WriteError(w, r, err)
		return schoolApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	slug := chi.URLParam(r, "tenantSlug")
	if slug == "" {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "tenant slug required"))
		return schoolApp.WorkspaceAccess{}, authn.Actor{}, false
	}
	access, err := h.workspaces.WorkspaceAccess(r.Context(), actor, slug)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return schoolApp.WorkspaceAccess{}, authn.Actor{}, false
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

// parseDate accepts YYYY-MM-DD or RFC3339 and normalizes to UTC midnight. The
// server never trusts a client-computed status or expiry date.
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

type gradeBandDTO struct {
	Min   int    `json:"min"`
	Label string `json:"label"`
}

func toBandDTOs(bands []schoolDomain.GradeBand) []gradeBandDTO {
	out := make([]gradeBandDTO, 0, len(bands))
	for _, b := range bands {
		out = append(out, gradeBandDTO{Min: b.Min, Label: b.Label})
	}
	return out
}

func fromBandDTOs(bands []gradeBandDTO) []schoolDomain.GradeBand {
	out := make([]schoolDomain.GradeBand, 0, len(bands))
	for _, b := range bands {
		out = append(out, schoolDomain.GradeBand{Min: b.Min, Label: b.Label})
	}
	return out
}

type yearDTO struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	StartsAt     string         `json:"startsAt"`
	EndsAt       string         `json:"endsAt"`
	State        string         `json:"state"`
	GradingScale []gradeBandDTO `json:"gradingScale"`
}

type termDTO struct {
	ID             string         `json:"id"`
	AcademicYearID string         `json:"academicYearId"`
	Name           string         `json:"name"`
	Sequence       int            `json:"sequence"`
	StartsAt       string         `json:"startsAt"`
	EndsAt         string         `json:"endsAt"`
	State          string         `json:"state"`
	GradingScale   []gradeBandDTO `json:"gradingScale"`
}

func toYearDTO(y schoolDomain.AcademicYear) yearDTO {
	return yearDTO{
		ID:           y.ID.String(),
		Name:         y.Name,
		StartsAt:     dateString(y.StartsAt),
		EndsAt:       dateString(y.EndsAt),
		State:        y.State,
		GradingScale: toBandDTOs(y.GradingScale),
	}
}

func toTermDTO(t schoolDomain.Term) termDTO {
	return termDTO{
		ID:             t.ID.String(),
		AcademicYearID: t.AcademicYearID.String(),
		Name:           t.Name,
		Sequence:       t.Sequence,
		StartsAt:       dateString(t.StartsAt),
		EndsAt:         dateString(t.EndsAt),
		State:          t.State,
		GradingScale:   toBandDTOs(t.GradingScale),
	}
}

type subjectDTO struct {
	Name     string  `json:"name"`
	CourseID *string `json:"courseId,omitempty"`
}

type classDTO struct {
	ID                string       `json:"id"`
	TermID            string       `json:"termId"`
	BranchID          *string      `json:"branchId,omitempty"`
	Name              string       `json:"name"`
	HomeroomTeacherID *string      `json:"homeroomTeacherId,omitempty"`
	HomeroomTeacher   string       `json:"homeroomTeacher"`
	Room              string       `json:"room"`
	Capacity          int          `json:"capacity"`
	LearnerCount      int          `json:"learnerCount"`
	Subjects          []subjectDTO `json:"subjects"`
}

type rosterMemberDTO struct {
	UserID      string `json:"userId"`
	DisplayName string `json:"displayName"`
	Email       string `json:"email"`
	Role        string `json:"role"`
	State       string `json:"state"`
}

func toClassDTO(c schoolDomain.Class) classDTO {
	subjects := make([]subjectDTO, 0, len(c.Subjects))
	for _, s := range c.Subjects {
		item := subjectDTO{Name: s.Name}
		if s.CourseID != nil {
			id := s.CourseID.String()
			item.CourseID = &id
		}
		subjects = append(subjects, item)
	}
	out := classDTO{
		ID: c.ID.String(), TermID: c.TermID.String(), Name: c.Name,
		HomeroomTeacher: c.HomeroomTeacher, Room: c.Room,
		Capacity: c.Capacity, LearnerCount: c.LearnerCount, Subjects: subjects,
	}
	if c.BranchID != nil {
		id := c.BranchID.String()
		out.BranchID = &id
	}
	if c.HomeroomTeacherID != nil {
		id := c.HomeroomTeacherID.String()
		out.HomeroomTeacherID = &id
	}
	return out
}

// ---------------------------------------------------------------------------
// Academic structure
// ---------------------------------------------------------------------------

type academicResponse struct {
	Scope   scopeDTO   `json:"scope"`
	Years   []yearDTO  `json:"years"`
	Terms   []termDTO  `json:"terms"`
	Classes []classDTO `json:"classes"`
}

func (h *Handler) Academic(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	view, err := h.svc.Academic(r.Context(), actor, access)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	resp := academicResponse{
		Scope: scopeDTO{
			TenantName: access.TenantName,
			Slug:       access.TenantSlug,
			Preset:     access.Preset,
			Lifecycle:  access.Lifecycle,
			Role:       access.Role,
		},
		Years:   make([]yearDTO, 0, len(view.Years)),
		Terms:   make([]termDTO, 0, len(view.Terms)),
		Classes: make([]classDTO, 0, len(view.Classes)),
	}
	for _, y := range view.Years {
		resp.Years = append(resp.Years, toYearDTO(y))
	}
	for _, t := range view.Terms {
		resp.Terms = append(resp.Terms, toTermDTO(t))
	}
	for _, c := range view.Classes {
		resp.Classes = append(resp.Classes, toClassDTO(c))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, resp)
}

type yearInput struct {
	Name         string         `json:"name"`
	StartsAt     string         `json:"startsAt"`
	EndsAt       string         `json:"endsAt"`
	GradingScale []gradeBandDTO `json:"gradingScale"`
}

func (h *Handler) CreateYear(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in yearInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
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
	year, err := h.svc.CreateYear(r.Context(), actor, access, schoolApp.YearInput{
		Name: in.Name, StartsAt: starts, EndsAt: ends, GradingScale: fromBandDTOs(in.GradingScale),
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, toYearDTO(*year))
}

type transitionInput struct {
	To     string `json:"to"`
	Reason string `json:"reason"`
}

func (h *Handler) TransitionYear(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	yearID, ok := parseUUID(w, r, chi.URLParam(r, "yearId"), "yearId")
	if !ok {
		return
	}
	var in transitionInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	to := strings.TrimSpace(in.To)
	year, err := h.svc.TransitionYear(r.Context(), actor, access, yearID, to)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, toYearDTO(*year))
}

type termInput struct {
	AcademicYearID string         `json:"academicYearId"`
	Name           string         `json:"name"`
	Sequence       int            `json:"sequence"`
	StartsAt       string         `json:"startsAt"`
	EndsAt         string         `json:"endsAt"`
	GradingScale   []gradeBandDTO `json:"gradingScale"`
}

func (h *Handler) CreateTerm(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in termInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	yearID, ok := parseUUID(w, r, in.AcademicYearID, "academicYearId")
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
	term, err := h.svc.CreateTerm(r.Context(), actor, access, schoolApp.TermInput{
		AcademicYearID: yearID, Name: in.Name, Sequence: in.Sequence,
		StartsAt: starts, EndsAt: ends, GradingScale: fromBandDTOs(in.GradingScale),
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, toTermDTO(*term))
}

func (h *Handler) TransitionTerm(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	termID, ok := parseUUID(w, r, chi.URLParam(r, "termId"), "termId")
	if !ok {
		return
	}
	var in transitionInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	term, err := h.svc.TransitionTerm(r.Context(), actor, access, termID, strings.TrimSpace(in.To), in.Reason)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, toTermDTO(*term))
}

type classInput struct {
	BranchID          *string      `json:"branchId"`
	TermID            string       `json:"termId"`
	Name              string       `json:"name"`
	HomeroomTeacherID *string      `json:"homeroomTeacherId"`
	Room              string       `json:"room"`
	Capacity          int          `json:"capacity"`
	Subjects          []subjectDTO `json:"subjects"`
}

func (h *Handler) CreateClass(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in classInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	termID, ok := parseUUID(w, r, in.TermID, "termId")
	if !ok {
		return
	}
	var branchID *uuid.UUID
	if in.BranchID != nil && strings.TrimSpace(*in.BranchID) != "" {
		id, ok := parseUUID(w, r, *in.BranchID, "branchId")
		if !ok {
			return
		}
		branchID = &id
	}
	var teacherID *uuid.UUID
	if in.HomeroomTeacherID != nil && strings.TrimSpace(*in.HomeroomTeacherID) != "" {
		id, ok := parseUUID(w, r, *in.HomeroomTeacherID, "homeroomTeacherId")
		if !ok {
			return
		}
		teacherID = &id
	}
	subjects := make([]schoolDomain.Subject, 0, len(in.Subjects))
	for _, s := range in.Subjects {
		item := schoolDomain.Subject{Name: s.Name}
		if s.CourseID != nil && strings.TrimSpace(*s.CourseID) != "" {
			id, ok := parseUUID(w, r, *s.CourseID, "courseId")
			if !ok {
				return
			}
			item.CourseID = &id
		}
		subjects = append(subjects, item)
	}
	class, err := h.svc.CreateClass(r.Context(), actor, access, schoolApp.ClassInput{
		BranchID: branchID, TermID: termID, Name: in.Name, HomeroomTeacherID: teacherID,
		Room: in.Room, Capacity: in.Capacity, Subjects: subjects,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, toClassDTO(*class))
}

// ---------------------------------------------------------------------------
// Roster
// ---------------------------------------------------------------------------

func toRosterMemberDTO(m schoolDomain.RosterMember) rosterMemberDTO {
	return rosterMemberDTO{
		UserID:      m.UserID.String(),
		DisplayName: m.DisplayName,
		Email:       m.Email,
		Role:        m.Role,
		State:       m.State,
	}
}

type rosterResponse struct {
	Class   classDTO          `json:"class"`
	Members []rosterMemberDTO `json:"members"`
}

func (h *Handler) Roster(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	classID, ok := parseUUID(w, r, chi.URLParam(r, "classId"), "classId")
	if !ok {
		return
	}
	view, err := h.svc.Roster(r.Context(), actor, access, classID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	members := make([]rosterMemberDTO, 0, len(view.Members))
	for _, m := range view.Members {
		members = append(members, toRosterMemberDTO(m))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, rosterResponse{Class: toClassDTO(view.Class), Members: members})
}

type rosterInput struct {
	UserID string `json:"userId"`
	Role   string `json:"role"`
}

func (h *Handler) AddRosterMember(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	classID, ok := parseUUID(w, r, chi.URLParam(r, "classId"), "classId")
	if !ok {
		return
	}
	var in rosterInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	userID, ok := parseUUID(w, r, in.UserID, "userId")
	if !ok {
		return
	}
	if err := h.svc.AddRosterMember(r.Context(), actor, access, classID, schoolApp.AddRosterInput{
		UserID: userID,
		Role:   strings.TrimSpace(in.Role),
	}); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]string{"state": "active"})
}

// ---------------------------------------------------------------------------
// Attendance
// ---------------------------------------------------------------------------

type attendanceSummaryDTO struct {
	Present int `json:"present"`
	Absent  int `json:"absent"`
	Late    int `json:"late"`
	Excused int `json:"excused"`
	Total   int `json:"total"`
}

func toAttendanceSummaryDTO(summary schoolDomain.AttendanceSummary) attendanceSummaryDTO {
	return attendanceSummaryDTO{
		Present: summary.Present,
		Absent:  summary.Absent,
		Late:    summary.Late,
		Excused: summary.Excused,
		Total:   summary.Total,
	}
}

type attendanceRecordDTO struct {
	ID               string `json:"id"`
	ClassID          string `json:"classId"`
	LearnerUserID    string `json:"learnerUserId"`
	LearnerName      string `json:"learnerName"`
	SessionDate      string `json:"sessionDate"`
	State            string `json:"state"`
	Source           string `json:"source"`
	Minutes          int    `json:"minutes"`
	CorrectionReason string `json:"correctionReason"`
}

type attendanceResponse struct {
	Class     classDTO              `json:"class"`
	Date      string                `json:"date"`
	Records   []attendanceRecordDTO `json:"records"`
	Roster    []rosterMemberDTO     `json:"roster"`
	Summary   attendanceSummaryDTO  `json:"summary"`
	CanRecord bool                  `json:"canRecord"`
}

func parseAttendanceDate(raw, field string) (time.Time, error) {
	day, err := time.Parse(time.DateOnly, raw)
	if err != nil || day.Format(time.DateOnly) != raw {
		return time.Time{}, apperror.New(apperror.CodeValidation, field+" must be YYYY-MM-DD")
	}
	// The service reads the zero time as "no day supplied", so that sentinel
	// cannot stand for a real civil day here.
	if day.IsZero() {
		return time.Time{}, apperror.New(apperror.CodeValidation, field+" is not a supported calendar day")
	}
	return day, nil
}

func (h *Handler) Attendance(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	classID, ok := parseUUID(w, r, chi.URLParam(r, "classId"), "classId")
	if !ok {
		return
	}
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "invalid query parameters"))
		return
	}
	var day time.Time
	if dates, supplied := query["date"]; supplied {
		if len(dates) != 1 {
			httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "date must be supplied only once"))
			return
		}
		day, err = parseAttendanceDate(dates[0], "date")
		if err != nil {
			httpapi.WriteError(w, r, err)
			return
		}
	}
	view, err := h.svc.Attendance(r.Context(), actor, access, classID, day)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	resp := attendanceResponse{
		Class:     toClassDTO(view.Class),
		Date:      dateString(view.Date),
		CanRecord: view.CanRecord,
		Summary:   toAttendanceSummaryDTO(view.Summary),
		Records:   make([]attendanceRecordDTO, 0, len(view.Records)),
		Roster:    make([]rosterMemberDTO, 0, len(view.Roster)),
	}
	for _, rec := range view.Records {
		resp.Records = append(resp.Records, attendanceRecordDTO{
			ID: rec.ID.String(), ClassID: rec.ClassID.String(), LearnerUserID: rec.LearnerUserID.String(),
			LearnerName: rec.LearnerName, SessionDate: dateString(rec.SessionDate), State: rec.State,
			Source: rec.Source, Minutes: rec.Minutes, CorrectionReason: rec.CorrectionReason,
		})
	}
	for _, m := range view.Roster {
		resp.Roster = append(resp.Roster, toRosterMemberDTO(m))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, resp)
}

type attendanceInput struct {
	ClassID       string `json:"classId"`
	LearnerUserID string `json:"learnerUserId"`
	SessionDate   string `json:"sessionDate"`
	State         string `json:"state"`
	Source        string `json:"source"`
	Minutes       int    `json:"minutes"`
}

func (h *Handler) RecordAttendance(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in attendanceInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	classID, ok := parseUUID(w, r, in.ClassID, "classId")
	if !ok {
		return
	}
	learnerID, ok := parseUUID(w, r, in.LearnerUserID, "learnerUserId")
	if !ok {
		return
	}
	day, err := parseAttendanceDate(in.SessionDate, "sessionDate")
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	rec, err := h.svc.RecordAttendance(r.Context(), actor, access, schoolApp.AttendanceInput{
		ClassID: classID, LearnerUserID: learnerID, SessionDate: day, State: strings.TrimSpace(in.State),
		Source: strings.TrimSpace(in.Source), Minutes: in.Minutes,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, attendanceRecordDTO{
		ID: rec.ID.String(), ClassID: rec.ClassID.String(), LearnerUserID: rec.LearnerUserID.String(),
		SessionDate: dateString(rec.SessionDate), State: rec.State, Source: rec.Source,
		Minutes: rec.Minutes, CorrectionReason: rec.CorrectionReason,
	})
}

type attendanceRevisionDTO struct {
	ID              string `json:"id"`
	AttendanceID    string `json:"attendanceId"`
	ClassID         string `json:"classId"`
	LearnerUserID   string `json:"learnerUserId"`
	SessionDate     string `json:"sessionDate"`
	PreviousState   string `json:"previousState"`
	PreviousMinutes int    `json:"previousMinutes"`
	PreviousSource  string `json:"previousSource"`
	PreviousReason  string `json:"previousReason"`
	State           string `json:"state"`
	Minutes         int    `json:"minutes"`
	Source          string `json:"source"`
	Reason          string `json:"reason"`
	ActorUserID     string `json:"actorUserId"`
	ActorName       string `json:"actorName"`
	OccurredAt      string `json:"occurredAt"`
}

func toAttendanceRevisionDTO(rev schoolDomain.AttendanceRevision) attendanceRevisionDTO {
	return attendanceRevisionDTO{
		ID: rev.ID.String(), AttendanceID: rev.AttendanceID.String(), ClassID: rev.ClassID.String(),
		LearnerUserID: rev.LearnerUserID.String(), SessionDate: dateString(rev.SessionDate),
		PreviousState: rev.PreviousState, PreviousMinutes: rev.PreviousMinutes,
		PreviousSource: rev.PreviousSource, PreviousReason: rev.PreviousReason,
		State: rev.State, Minutes: rev.Minutes, Source: rev.Source, Reason: rev.Reason,
		ActorUserID: rev.ActorUserID.String(), ActorName: rev.ActorName,
		OccurredAt: rev.OccurredAt.UTC().Format(time.RFC3339),
	}
}

// AttendanceCorrections lists the append-only history of one entry.
func (h *Handler) AttendanceCorrections(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	attendanceID, ok := parseUUID(w, r, chi.URLParam(r, "attendanceId"), "attendanceId")
	if !ok {
		return
	}
	revisions, err := h.svc.AttendanceRevisions(r.Context(), actor, access, attendanceID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	out := make([]attendanceRevisionDTO, 0, len(revisions))
	for _, rev := range revisions {
		out = append(out, toAttendanceRevisionDTO(rev))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, out)
}

type correctionInput struct {
	State   string `json:"state"`
	Source  string `json:"source"`
	Minutes int    `json:"minutes"`
	Reason  string `json:"reason"`
}

// CorrectAttendance appends one audited correction to an existing entry.
func (h *Handler) CorrectAttendance(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	attendanceID, ok := parseUUID(w, r, chi.URLParam(r, "attendanceId"), "attendanceId")
	if !ok {
		return
	}
	var in correctionInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	rec, err := h.svc.CorrectAttendance(r.Context(), actor, access, attendanceID, schoolApp.CorrectionInput{
		State: strings.TrimSpace(in.State), Source: strings.TrimSpace(in.Source),
		Minutes: in.Minutes, Reason: in.Reason,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, attendanceRecordDTO{
		ID: rec.ID.String(), ClassID: rec.ClassID.String(), LearnerUserID: rec.LearnerUserID.String(),
		SessionDate: dateString(rec.SessionDate), State: rec.State, Source: rec.Source,
		Minutes: rec.Minutes, CorrectionReason: rec.CorrectionReason,
	})
}

// ---------------------------------------------------------------------------
// Report cards
// ---------------------------------------------------------------------------
type reportSubjectDTO struct {
	Subject      string  `json:"subject"`
	CourseID     *string `json:"courseId,omitempty"`
	ScorePercent *int    `json:"scorePercent,omitempty"`
	Grade        string  `json:"grade"`
}

func toReportSubjectDTO(s schoolDomain.ReportSubject) reportSubjectDTO {
	return reportSubjectDTO{
		Subject:      s.Subject,
		CourseID:     s.CourseID,
		ScorePercent: s.ScorePercent,
		Grade:        s.Grade,
	}
}

type reportCardDTO struct {
	LearnerID   string               `json:"learnerId"`
	LearnerName string               `json:"learnerName"`
	Class       string               `json:"class"`
	State       string               `json:"state"`
	Revision    int                  `json:"revision"`
	Subjects    []reportSubjectDTO   `json:"subjects"`
	Attendance  attendanceSummaryDTO `json:"attendance"`
	Average     *int                 `json:"average,omitempty"`
	PublishedAt *string              `json:"publishedAt,omitempty"`
	ComputedAt  string               `json:"computedAt"`
}

func toReportCardDTO(card schoolDomain.ReportCard) reportCardDTO {
	subjects := make([]reportSubjectDTO, 0, len(card.Subjects))
	for _, s := range card.Subjects {
		subjects = append(subjects, toReportSubjectDTO(s))
	}
	return reportCardDTO{
		LearnerID: card.LearnerID.String(), LearnerName: card.LearnerName, Class: card.Class,
		State: card.State, Revision: card.Revision, Subjects: subjects,
		Attendance: toAttendanceSummaryDTO(card.Attendance),
		Average:    card.Average, PublishedAt: timePtr(card.PublishedAt), ComputedAt: timeRFC3339(card.ComputedAt),
	}
}

type reportCardsResponse struct {
	Term  termDTO         `json:"term"`
	Cards []reportCardDTO `json:"cards"`
}

func (h *Handler) ReportCards(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	termID, ok := parseUUID(w, r, chi.URLParam(r, "termId"), "termId")
	if !ok {
		return
	}
	view, err := h.svc.ReportCards(r.Context(), actor, access, termID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	resp := reportCardsResponse{
		Term:  toTermDTO(view.Term),
		Cards: make([]reportCardDTO, 0, len(view.Cards)),
	}
	for _, card := range view.Cards {
		resp.Cards = append(resp.Cards, toReportCardDTO(card))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, resp)
}

func (h *Handler) PublishReportCard(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	termID, ok := parseUUID(w, r, chi.URLParam(r, "termId"), "termId")
	if !ok {
		return
	}
	learnerID, ok := parseUUID(w, r, chi.URLParam(r, "learnerId"), "learnerId")
	if !ok {
		return
	}
	card, err := h.svc.PublishReportCard(r.Context(), actor, access, schoolApp.PublishReportInput{
		TermID:    termID,
		LearnerID: learnerID,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, toReportCardDTO(*card))
}

// ---------------------------------------------------------------------------
// Promotion
// ---------------------------------------------------------------------------

type promotionInput struct {
	FromClassID string  `json:"fromClassId"`
	ToTermID    string  `json:"toTermId"`
	ToClassID   *string `json:"toClassId"`
	State       string  `json:"state"`
	Reason      string  `json:"reason"`
}

func (h *Handler) PromoteClass(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in promotionInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	fromClassID, ok := parseUUID(w, r, in.FromClassID, "fromClassId")
	if !ok {
		return
	}
	toTermID, ok := parseUUID(w, r, in.ToTermID, "toTermId")
	if !ok {
		return
	}
	var toClassID *uuid.UUID
	if in.ToClassID != nil && strings.TrimSpace(*in.ToClassID) != "" {
		id, ok := parseUUID(w, r, *in.ToClassID, "toClassId")
		if !ok {
			return
		}
		toClassID = &id
	}
	result, err := h.svc.PromoteClass(r.Context(), actor, access, schoolApp.PromotionInput{
		FromClassID: fromClassID, ToTermID: toTermID, ToClassID: toClassID,
		State: strings.TrimSpace(in.State), Reason: in.Reason,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]any{"promoted": result.Promoted, "state": result.State})
}

// ---------------------------------------------------------------------------
// Guardians
// ---------------------------------------------------------------------------

type guardianDTO struct {
	ID             string  `json:"id"`
	GuardianUserID string  `json:"guardianUserId"`
	GuardianName   string  `json:"guardianName"`
	LearnerUserID  string  `json:"learnerUserId"`
	LearnerName    string  `json:"learnerName"`
	Relationship   string  `json:"relationship"`
	State          string  `json:"state"`
	ConsentState   string  `json:"consentState"`
	ConsentPolicy  string  `json:"consentPolicy"`
	VerifiedAt     *string `json:"verifiedAt,omitempty"`
	CreatedAt      string  `json:"createdAt"`
}

func toGuardianDTO(g schoolDomain.Guardian) guardianDTO {
	return guardianDTO{
		ID: g.ID.String(), GuardianUserID: g.GuardianUserID.String(), GuardianName: g.GuardianName,
		LearnerUserID: g.LearnerUserID.String(), LearnerName: g.LearnerName, Relationship: g.Relationship,
		State: g.State, ConsentState: g.ConsentState, ConsentPolicy: g.ConsentPolicy,
		VerifiedAt: timePtr(g.VerifiedAt), CreatedAt: timeRFC3339(g.CreatedAt),
	}
}

type guardiansResponse struct {
	Policy    string        `json:"policy"`
	Guardians []guardianDTO `json:"guardians"`
}

func (h *Handler) Guardians(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	view, err := h.svc.Guardians(r.Context(), actor, access)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	resp := guardiansResponse{Policy: view.Policy, Guardians: make([]guardianDTO, 0, len(view.Guardians))}
	for _, g := range view.Guardians {
		resp.Guardians = append(resp.Guardians, toGuardianDTO(g))
	}
	httpapi.WriteJSON(w, r, http.StatusOK, resp)
}

type guardianInput struct {
	GuardianUserID string `json:"guardianUserId"`
	LearnerUserID  string `json:"learnerUserId"`
	Relationship   string `json:"relationship"`
}

func (h *Handler) AddGuardian(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in guardianInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	guardianID, ok := parseUUID(w, r, in.GuardianUserID, "guardianUserId")
	if !ok {
		return
	}
	learnerID, ok := parseUUID(w, r, in.LearnerUserID, "learnerUserId")
	if !ok {
		return
	}
	g, err := h.svc.AddGuardian(r.Context(), actor, access, schoolApp.GuardianInput{
		GuardianUserID: guardianID, LearnerUserID: learnerID, Relationship: in.Relationship,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, toGuardianDTO(*g))
}

func (h *Handler) VerifyGuardian(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "guardianId"), "guardianId")
	if !ok {
		return
	}
	if err := h.svc.VerifyGuardian(r.Context(), actor, access, id); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]string{"state": schoolDomain.GuardianVerified})
}

type consentInput struct {
	Granted bool `json:"granted"`
}

func (h *Handler) SetGuardianConsent(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "guardianId"), "guardianId")
	if !ok {
		return
	}
	var in consentInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if err := h.svc.SetGuardianConsent(r.Context(), actor, access, id, schoolApp.ConsentInput{
		Granted: in.Granted,
	}); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	state := schoolDomain.ConsentRevoked
	if in.Granted {
		state = schoolDomain.ConsentGranted
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]string{"consentState": state})
}

type revokeInput struct {
	Reason string `json:"reason"`
}

func (h *Handler) RevokeGuardian(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	id, ok := parseUUID(w, r, chi.URLParam(r, "guardianId"), "guardianId")
	if !ok {
		return
	}
	var in revokeInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	if err := h.svc.RevokeGuardian(r.Context(), actor, access, id, in.Reason); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusOK, map[string]string{"state": schoolDomain.GuardianRevoked})
}

// ---------------------------------------------------------------------------
// Guardian portal
// ---------------------------------------------------------------------------

type childDTO struct {
	LearnerID   string               `json:"learnerId"`
	LearnerName string               `json:"learnerName"`
	Class       string               `json:"class"`
	Term        string               `json:"term"`
	Attendance  attendanceSummaryDTO `json:"attendance"`
	Results     []reportSubjectDTO   `json:"results"`
	Consent     string               `json:"consent"`
}

type guardianPortalResponse struct {
	Policy           string     `json:"policy"`
	Children         []childDTO `json:"children"`
	TuitionReady     bool       `json:"tuitionReady"`
	TuitionState     string     `json:"tuitionState"`
	OutstandingMinor int64      `json:"outstandingMinor"`
	Currency         string     `json:"currency"`
}

func (h *Handler) GuardianPortal(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	view, err := h.svc.GuardianPortal(r.Context(), actor, access)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	resp := guardianPortalResponse{
		Policy: view.Policy, TuitionReady: view.TuitionReady, TuitionState: view.TuitionState,
		OutstandingMinor: view.OutstandingMinor, Currency: view.Currency,
		Children: make([]childDTO, 0, len(view.Children)),
	}
	for _, c := range view.Children {
		results := make([]reportSubjectDTO, 0, len(c.Results))
		for _, r := range c.Results {
			results = append(results, toReportSubjectDTO(r))
		}
		resp.Children = append(resp.Children, childDTO{
			LearnerID: c.LearnerID.String(), LearnerName: c.LearnerName, Class: c.Class, Term: c.Term,
			Attendance: toAttendanceSummaryDTO(c.Attendance),
			Results:    results, Consent: c.Consent,
		})
	}
	httpapi.WriteJSON(w, r, http.StatusOK, resp)
}

// ---------------------------------------------------------------------------
// Tuition (WP07 boundary, fails closed)
// ---------------------------------------------------------------------------

type invoiceDTO struct {
	ID          string  `json:"id"`
	Period      string  `json:"period"`
	Kind        string  `json:"kind"`
	State       string  `json:"state"`
	AmountMinor int64   `json:"amountMinor"`
	Currency    string  `json:"currency"`
	DueAt       *string `json:"dueAt,omitempty"`
}

type tuitionResponse struct {
	ProviderReady bool         `json:"providerReady"`
	Invoices      []invoiceDTO `json:"invoices"`
}

func (h *Handler) Tuition(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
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
	view, err := h.svc.Tuition(r.Context(), actor, access, learnerID)
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	resp := tuitionResponse{ProviderReady: view.ProviderReady, Invoices: make([]invoiceDTO, 0, len(view.Invoices))}
	for _, inv := range view.Invoices {
		resp.Invoices = append(resp.Invoices, invoiceDTO{
			ID: inv.ID, Period: inv.Period, Kind: inv.Kind, State: inv.State,
			AmountMinor: inv.AmountMinor, Currency: inv.Currency, DueAt: timePtr(inv.DueAt),
		})
	}
	httpapi.WriteJSON(w, r, http.StatusOK, resp)
}

type tuitionInvoiceInput struct {
	LearnerUserID string `json:"learnerUserId"`
	Period        string `json:"period"`
	Kind          string `json:"kind"`
	Description   string `json:"description"`
	DueAt         string `json:"dueAt"`
}

func (h *Handler) CreateTuitionInvoice(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in tuitionInvoiceInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	learnerID, ok := parseUUID(w, r, in.LearnerUserID, "learnerUserId")
	if !ok {
		return
	}
	var dueAt time.Time
	if strings.TrimSpace(in.DueAt) != "" {
		parsed, err := parseDate(in.DueAt, "dueAt")
		if err != nil {
			httpapi.WriteError(w, r, err)
			return
		}
		dueAt = parsed
	}
	ref, err := h.svc.CreateTuitionInvoice(r.Context(), actor, access, schoolApp.TuitionInvoiceInput{
		LearnerUserID: learnerID, Period: in.Period, Kind: in.Kind, Description: in.Description, DueAt: dueAt,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]string{"id": ref.ID, "state": ref.State})
}

// ---------------------------------------------------------------------------
// Live sessions (WP08 boundary, fails closed)
// ---------------------------------------------------------------------------

type liveSessionInput struct {
	ClassID  string `json:"classId"`
	Title    string `json:"title"`
	StartsAt string `json:"startsAt"`
	EndsAt   string `json:"endsAt"`
}

func (h *Handler) ScheduleLive(w http.ResponseWriter, r *http.Request) {
	access, actor, ok := h.requireAccess(w, r)
	if !ok {
		return
	}
	var in liveSessionInput
	if err := httpapi.DecodeJSON(w, r, &in); err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	classID, ok := parseUUID(w, r, in.ClassID, "classId")
	if !ok {
		return
	}
	starts, err := time.Parse(time.RFC3339, strings.TrimSpace(in.StartsAt))
	if err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "startsAt must be RFC3339"))
		return
	}
	ends, err := time.Parse(time.RFC3339, strings.TrimSpace(in.EndsAt))
	if err != nil {
		httpapi.WriteError(w, r, apperror.New(apperror.CodeValidation, "endsAt must be RFC3339"))
		return
	}
	ref, err := h.svc.ScheduleLive(r.Context(), actor, access, schoolApp.ScheduleLiveInput{
		ClassID: classID, Title: in.Title, StartsAt: starts, EndsAt: ends,
	})
	if err != nil {
		httpapi.WriteError(w, r, err)
		return
	}
	httpapi.WriteJSON(w, r, http.StatusCreated, map[string]string{"id": ref.ID, "status": ref.Status})
}
