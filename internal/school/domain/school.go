// Package domain holds the WP10 school rules: guardian access and consent,
// academic periods, classes/roster, attendance, server-computed report cards
// and promotion history. It is independent of HTTP, SQL and provider SDKs.
package domain

import (
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Role and preset vocabulary mirrors the tenancy contract. These are stable
// identifiers, not tenant business configuration.
const (
	PresetSchool = "school"

	RoleOwner       = "owner"
	RoleAdmin       = "admin"
	RoleBranchAdmin = "branch_admin"
	RoleInstructor  = "instructor"
	RoleLearner     = "learner"
	RoleGuardian    = "guardian"
	RoleFinance     = "finance"
)

// Year and term lifecycle. Values mirror the published screen contract.
const (
	YearDraft  = "draft"
	YearOpen   = "open"
	YearClosed = "closed"

	TermPlanned = "planned"
	TermActive  = "active"
	TermClosed  = "closed"
)

// Attendance state and source vocabulary. A live-session source is only
// accepted when a live adapter is configured; otherwise it fails closed.
const (
	AttendancePresent = "present"
	AttendanceAbsent  = "absent"
	AttendanceLate    = "late"
	AttendanceExcused = "excused"

	SourceManual = "manual"
	SourceLive   = "live"
)

// Guardian relationship and consent vocabulary.
const (
	GuardianPending  = "pending"
	GuardianVerified = "verified"
	GuardianRevoked  = "revoked"

	ConsentPending     = "pending"
	ConsentGranted     = "granted"
	ConsentRevoked     = "revoked"
	ConsentNotRequired = "not_required"

	// ConsentPolicySchoolAccess is the stable policy key recorded with a
	// school guardian consent. It is not pricing or entitlement data.
	ConsentPolicySchoolAccess = "school_guardian_access"
)

// GradeBand is one entry of the configured grading scale.
type GradeBand struct {
	Min   int    `json:"min"`
	Label string `json:"label"`
}

// AcademicYear is a school year with an optional grading scale.
type AcademicYear struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	Name         string
	StartsAt     time.Time
	EndsAt       time.Time
	State        string
	GradingScale []GradeBand
	CreatedAt    time.Time
}

// Term is a period inside an academic year.
type Term struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	AcademicYearID uuid.UUID
	Name           string
	Sequence       int
	StartsAt       time.Time
	EndsAt         time.Time
	State          string
	GradingScale   []GradeBand
	ReopenedReason string
	CreatedAt      time.Time
}

// Subject maps a class subject to an optional learning course.
type Subject struct {
	Name     string
	CourseID *uuid.UUID
}

// Class is a class in a term.
type Class struct {
	ID                uuid.UUID
	TenantID          uuid.UUID
	BranchID          *uuid.UUID
	TermID            uuid.UUID
	Name              string
	HomeroomTeacherID *uuid.UUID
	HomeroomTeacher   string
	Room              string
	Capacity          int
	LearnerCount      int
	Subjects          []Subject
	CreatedAt         time.Time
}

// RosterMember is one learner or teacher placed in a class.
type RosterMember struct {
	UserID      uuid.UUID
	DisplayName string
	Email       string
	Role        string
	State       string
}

// Guardian is the school-scoped verified relationship plus consent basis.
type Guardian struct {
	ID               uuid.UUID
	TenantID         uuid.UUID
	GuardianUserID   uuid.UUID
	GuardianName     string
	LearnerUserID    uuid.UUID
	LearnerName      string
	Relationship     string
	State            string
	ConsentState     string
	ConsentPolicy    string
	ConsentGrantedAt *time.Time
	VerifiedAt       *time.Time
	RevokedReason    string
	CreatedAt        time.Time
}

// AttendanceRecord is one learner/day entry. The state is explicit input, not
// inferred from connection events.
type AttendanceRecord struct {
	ID               uuid.UUID
	ClassID          uuid.UUID
	TermID           uuid.UUID
	LearnerUserID    uuid.UUID
	LearnerName      string
	SessionDate      time.Time
	State            string
	Source           string
	Minutes          int
	CorrectionReason string
}

// AttendanceSummary counts each state for a learner in a term.
type AttendanceSummary struct {
	Present int
	Absent  int
	Late    int
	Excused int
	Total   int
}

// AttendanceRevision is one append-only correction record. The previous
// snapshot is kept so a report card can explain what changed and who changed it.
type AttendanceRevision struct {
	ID              uuid.UUID
	AttendanceID    uuid.UUID
	ClassID         uuid.UUID
	LearnerUserID   uuid.UUID
	SessionDate     time.Time
	PreviousState   string
	PreviousMinutes int
	PreviousSource  string
	PreviousReason  string
	State           string
	Minutes         int
	Source          string
	Reason          string
	ActorUserID     uuid.UUID
	ActorName       string
	OccurredAt      time.Time
}

// ReportSubject is one computed subject line.
type ReportSubject struct {
	Subject      string  `json:"subject"`
	CourseID     *string `json:"courseId,omitempty"`
	ScorePercent *int    `json:"scorePercent,omitempty"`
	Grade        string  `json:"grade"`
}

// ReportCard is the server-computed report. A nil score means "not measured".
type ReportCard struct {
	ID          uuid.UUID         `json:"-"`
	TermID      uuid.UUID         `json:"-"`
	LearnerID   uuid.UUID         `json:"-"`
	LearnerName string            `json:"learnerName"`
	ClassID     *uuid.UUID        `json:"-"`
	Class       string            `json:"class"`
	State       string            `json:"state"`
	Revision    int               `json:"revision"`
	Subjects    []ReportSubject   `json:"subjects"`
	Attendance  AttendanceSummary `json:"attendance"`
	Average     *int              `json:"average,omitempty"`
	PublishedAt *time.Time        `json:"publishedAt,omitempty"`
	ComputedAt  time.Time         `json:"computedAt"`
}

// ChildSummary is the guardian portal projection. It exposes only the linked
// child and only the sections the school permits.
type ChildSummary struct {
	LearnerID   uuid.UUID
	LearnerName string
	Class       string
	Term        string
	Attendance  AttendanceSummary
	Results     []ReportSubject
	Consent     string
}

// CanReadSchool gates the staff academic workspace.
func CanReadSchool(role string) bool {
	switch role {
	case RoleOwner, RoleAdmin, RoleBranchAdmin, RoleInstructor, RoleFinance:
		return true
	default:
		return false
	}
}

// CanManageSchool gates structural writes (years, terms, classes, guardians,
// promotion, report publication).
func CanManageSchool(role string) bool {
	switch role {
	case RoleOwner, RoleAdmin, RoleBranchAdmin:
		return true
	default:
		return false
	}
}

// CanTeach gates attendance capture. An instructor may record attendance but
// may not restructure the academic calendar.
func CanTeach(role string) bool {
	switch role {
	case RoleOwner, RoleAdmin, RoleBranchAdmin, RoleInstructor:
		return true
	default:
		return false
	}
}

// CanReadTuition gates the SPP screen. Finance may read/issue; an instructor may
// not see tuition.
func CanReadTuition(role string) bool {
	switch role {
	case RoleOwner, RoleAdmin, RoleBranchAdmin, RoleFinance:
		return true
	default:
		return false
	}
}

// CanPublishReport gates report-card publication and period closure.
func CanPublishReport(role string) bool { return CanManageSchool(role) }

// CanTransitionYear validates the academic-year lifecycle.
func CanTransitionYear(from, to string) bool {
	switch from {
	case YearDraft:
		return to == YearOpen
	case YearOpen:
		return to == YearClosed
	case YearClosed:
		return to == YearOpen
	default:
		return false
	}
}

// CanTransitionTerm validates the term lifecycle.
func CanTransitionTerm(from, to string) bool {
	switch from {
	case TermPlanned:
		return to == TermActive
	case TermActive:
		return to == TermClosed
	case TermClosed:
		return to == TermActive
	default:
		return false
	}
}

// NormalizeYear trims and validates a new academic year.
func NormalizeYear(y *AcademicYear) error {
	y.Name = strings.TrimSpace(y.Name)
	if y.Name == "" {
		return errValidation("academic year name is required")
	}
	if utf8.RuneCountInString(y.Name) > 120 {
		return errValidation("academic year name must be 120 characters or fewer")
	}
	if y.StartsAt.IsZero() || y.EndsAt.IsZero() {
		return errValidation("academic year start and end are required")
	}
	if y.EndsAt.Before(y.StartsAt) {
		return errValidation("academic year end must not be before start")
	}
	scale, err := NormalizeScale(y.GradingScale)
	if err != nil {
		return err
	}
	y.GradingScale = scale
	if y.State == "" {
		y.State = YearDraft
	}
	return nil
}

// NormalizeTerm trims and validates a term. Dates must sit inside the year.
func NormalizeTerm(t *Term, year AcademicYear) error {
	t.Name = strings.TrimSpace(t.Name)
	if t.Name == "" {
		return errValidation("term name is required")
	}
	if t.Sequence < 1 || t.Sequence > 20 {
		return errValidation("term sequence must be between 1 and 20")
	}
	if t.StartsAt.IsZero() || t.EndsAt.IsZero() {
		return errValidation("term start and end are required")
	}
	if t.EndsAt.Before(t.StartsAt) {
		return errValidation("term end must not be before start")
	}
	if t.StartsAt.Before(year.StartsAt) || t.EndsAt.After(year.EndsAt) {
		return errValidation("term dates must fall inside the academic year")
	}
	scale, err := NormalizeScale(t.GradingScale)
	if err != nil {
		return err
	}
	t.GradingScale = scale
	if t.State == "" {
		t.State = TermPlanned
	}
	return nil
}

// NormalizeClass trims and validates a class and its subject mapping.
func NormalizeClass(c *Class) error {
	c.Name = strings.TrimSpace(c.Name)
	c.Room = strings.TrimSpace(c.Room)
	if c.Name == "" {
		return errValidation("class name is required")
	}
	if utf8.RuneCountInString(c.Name) > 120 {
		return errValidation("class name must be 120 characters or fewer")
	}
	if c.Capacity < 0 || c.Capacity > 1000 {
		return errValidation("capacity must be between 0 and 1000")
	}
	if len(c.Subjects) > 40 {
		return errValidation("a class may map at most 40 subjects")
	}
	seen := map[string]bool{}
	subjects := make([]Subject, 0, len(c.Subjects))
	for _, s := range c.Subjects {
		name := strings.TrimSpace(s.Name)
		if name == "" {
			return errValidation("subject name is required")
		}
		if utf8.RuneCountInString(name) > 120 {
			return errValidation("subject name must be 120 characters or fewer")
		}
		if seen[name] {
			return errValidation("duplicate subject " + name)
		}
		seen[name] = true
		subjects = append(subjects, Subject{Name: name, CourseID: s.CourseID})
	}
	c.Subjects = subjects
	return nil
}

// NormalizeScale validates and canonicalizes a grading scale. Bands are sorted
// by descending minimum so the highest band is applied first. An empty scale is
// valid and means "numeric only, no letter grade".
func NormalizeScale(bands []GradeBand) ([]GradeBand, error) {
	if len(bands) == 0 {
		return []GradeBand{}, nil
	}
	if len(bands) > 20 {
		return nil, errValidation("grading scale may have at most 20 bands")
	}
	seen := map[int]bool{}
	out := make([]GradeBand, 0, len(bands))
	for _, b := range bands {
		if b.Min < 0 || b.Min > 100 {
			return nil, errValidation("grading band minimum must be between 0 and 100")
		}
		if seen[b.Min] {
			return nil, errValidation("duplicate grading band minimum")
		}
		seen[b.Min] = true
		label := strings.TrimSpace(b.Label)
		if label == "" {
			return nil, errValidation("grading band label is required")
		}
		if utf8.RuneCountInString(label) > 20 {
			return nil, errValidation("grading band label must be 20 characters or fewer")
		}
		out = append(out, GradeBand{Min: b.Min, Label: label})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Min > out[j].Min })
	return out, nil
}

// GradeFor maps a percentage onto the configured scale. No band means no
// letter grade; a score is never invented.
func GradeFor(scale []GradeBand, percent int) string {
	if percent < 0 {
		return ""
	}
	for _, b := range scale {
		if percent >= b.Min {
			return b.Label
		}
	}
	return ""
}

// ValidateAttendance validates one explicit attendance entry.
func ValidateAttendance(state, source string, minutes int, correctionReason string) error {
	switch state {
	case AttendancePresent, AttendanceAbsent, AttendanceLate, AttendanceExcused:
	default:
		return errValidation("attendance state must be present, absent, late or excused")
	}
	switch source {
	case SourceManual, SourceLive:
	default:
		return errValidation("attendance source must be manual or live")
	}
	if minutes < 0 || minutes > 24*60 {
		return errValidation("attendance minutes must be between 0 and 1440")
	}
	if utf8.RuneCountInString(strings.TrimSpace(correctionReason)) > 500 {
		return errValidation("correction reason must be 500 characters or fewer")
	}
	return nil
}

// ValidateCorrection validates one attendance correction. The reason is the
// audit evidence for the change, so it must be substantive, not a placeholder.
func ValidateCorrection(state, source string, minutes int, reason string) error {
	if err := ValidateAttendance(state, source, minutes, ""); err != nil {
		return err
	}
	if utf8.RuneCountInString(strings.TrimSpace(reason)) < 8 {
		return errValidation("correction reason must be at least 8 characters")
	}
	if utf8.RuneCountInString(strings.TrimSpace(reason)) > 500 {
		return errValidation("correction reason must be 500 characters or fewer")
	}
	return nil
}

// NormalizeGuardianLink validates a new school guardian relationship.
func NormalizeGuardianLink(g *Guardian) error {
	g.Relationship = strings.TrimSpace(g.Relationship)
	if g.GuardianUserID == uuid.Nil || g.LearnerUserID == uuid.Nil {
		return errValidation("guardian and learner are required")
	}
	if g.GuardianUserID == g.LearnerUserID {
		return errValidation("guardian and learner must differ")
	}
	if utf8.RuneCountInString(g.Relationship) > 80 {
		return errValidation("relationship must be 80 characters or fewer")
	}
	if g.State == "" {
		g.State = GuardianPending
	}
	if g.ConsentState == "" {
		g.ConsentState = ConsentPending
	}
	if g.ConsentPolicy == "" {
		g.ConsentPolicy = ConsentPolicySchoolAccess
	}
	switch g.State {
	case GuardianPending, GuardianVerified, GuardianRevoked:
	default:
		return errValidation("invalid guardian state")
	}
	switch g.ConsentState {
	case ConsentPending, ConsentGranted, ConsentRevoked, ConsentNotRequired:
	default:
		return errValidation("invalid guardian consent state")
	}
	return nil
}

// GuardianAccessAllowed reports whether a verified link and granted consent
// permit the guardian to see child data.
func GuardianAccessAllowed(state, consent string) bool {
	if state != GuardianVerified {
		return false
	}
	return consent == ConsentGranted || consent == ConsentNotRequired
}

// ComputeReportCard builds the server-authoritative report. scores maps a course
// id to the latest released percentage; a missing course stays nil.
func ComputeReportCard(learnerName, className string, subjects []Subject, scores map[uuid.UUID]int, scale []GradeBand, attendance AttendanceSummary) ReportCard {
	card := ReportCard{
		LearnerName: learnerName,
		Class:       className,
		State:       "draft",
		Revision:    1,
		Attendance:  attendance,
		Subjects:    make([]ReportSubject, 0, len(subjects)),
	}
	total := 0
	count := 0
	for _, s := range subjects {
		line := ReportSubject{Subject: s.Name}
		if s.CourseID != nil {
			course := s.CourseID.String()
			line.CourseID = &course
			if score, ok := scores[*s.CourseID]; ok {
				value := score
				line.ScorePercent = &value
				line.Grade = GradeFor(scale, value)
				total += value
				count++
			}
		}
		card.Subjects = append(card.Subjects, line)
	}
	if count > 0 {
		avg := total / count
		card.Average = &avg
	}
	return card
}

type validationError string

func (e validationError) Error() string { return string(e) }

func errValidation(msg string) error { return validationError(msg) }

// ValidationMessage returns the message when err is a validation error.
func ValidationMessage(err error) (string, bool) {
	if v, ok := err.(validationError); ok {
		return string(v), true
	}
	return "", false
}
