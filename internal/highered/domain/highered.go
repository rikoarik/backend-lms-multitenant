// Package domain holds the WP10 higher-education rules: programs, curriculum
// with SKS metadata, semesters with a configurable SKS ceiling, KRS submission
// and approval, KHS projection and transcript export. It is independent of
// HTTP, SQL and provider SDKs.
package domain

import (
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Preset and role vocabulary mirrors the tenancy contract.
const (
	PresetHigherEd = "higher_ed"

	RoleOwner       = "owner"
	RoleAdmin       = "admin"
	RoleBranchAdmin = "branch_admin"
	RoleInstructor  = "instructor"
	RoleLearner     = "learner"
)

// Lifecycle vocabularies.
const (
	ProgramDraft    = "draft"
	ProgramActive   = "active"
	ProgramArchived = "archived"

	SemesterDraft  = "draft"
	SemesterOpen   = "open"
	SemesterClosed = "closed"

	OfferingDraft  = "draft"
	OfferingOpen   = "open"
	OfferingClosed = "closed"

	KRSDraft     = "draft"
	KRSSubmitted = "submitted"
	KRSApproved  = "approved"
	KRSRejected  = "rejected"
)

// GradeBand is one entry of the institution-configured grading scale.
type GradeBand struct {
	Min   int    `json:"min"`
	Label string `json:"label"`
}

// Program is a study program.
type Program struct {
	ID            uuid.UUID
	TenantID      uuid.UUID
	BranchID      *uuid.UUID
	Code          string
	Name          string
	DegreeLevel   string
	TotalCredits  int
	SemesterCount int
	State         string
	CreatedAt     time.Time
}

// CurriculumCourse is one course in a program's curriculum. SKS is academic
// metadata set by the institution; it is never derived from duration.
type CurriculumCourse struct {
	ID            uuid.UUID
	TenantID      uuid.UUID
	ProgramID     uuid.UUID
	Code          string
	Title         string
	SKS           int
	SemesterIndex int
	Prerequisite  string
	Required      bool
	CreatedAt     time.Time
}

// Semester is a study period with a configured maximum SKS.
type Semester struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	ProgramID      uuid.UUID
	Code           string
	Name           string
	StartsAt       time.Time
	EndsAt         time.Time
	MaxSKS         int
	GradingScale   []GradeBand
	State          string
	ReopenedReason string
	CreatedAt      time.Time
}

// Offering is a course section offered in a semester.
type Offering struct {
	ID                 uuid.UUID
	TenantID           uuid.UUID
	SemesterID         uuid.UUID
	ProgramID          uuid.UUID
	CurriculumCourseID *uuid.UUID
	CourseID           *uuid.UUID
	Code               string
	Title              string
	SKS                int
	LecturerUserID     *uuid.UUID
	Capacity           int
	State              string
	CreatedAt          time.Time
}

// KRSItem is one selected offering with the resolved SKS.
type KRSItem struct {
	OfferingID uuid.UUID
	SKS        int
}

// KRS is a study plan for one learner and semester.
type KRS struct {
	ID             uuid.UUID
	TenantID       uuid.UUID
	SemesterID     uuid.UUID
	LearnerUserID  uuid.UUID
	LearnerName    string
	State          string
	TotalSKS       int
	Note           string
	DecisionReason string
	Items          []KRSItem
	DecidedAt      *time.Time
	CreatedAt      time.Time
}

// SemesterResult is one line of the KHS. A missing score stays nil; it is never
// fabricated as zero.
type SemesterResult struct {
	OfferingID   uuid.UUID `json:"offeringId"`
	Code         string    `json:"code"`
	Title        string    `json:"title"`
	SKS          int       `json:"sks"`
	ScorePercent *int      `json:"scorePercent,omitempty"`
	Grade        string    `json:"grade"`
}

// KHS is the server-computed semester report for an approved KRS.
type KHS struct {
	Semester    Semester
	LearnerID   uuid.UUID
	LearnerName string
	State       string
	TotalSKS    int
	Results     []SemesterResult
	Measured    int
}

// TranscriptRow is one semester summary in a transcript export.
type TranscriptRow struct {
	SemesterCode string           `json:"semesterCode"`
	SemesterName string           `json:"semesterName"`
	TotalSKS     int              `json:"totalSks"`
	Results      []SemesterResult `json:"results"`
	// Scale is the semester's configured grading scale. It is used to grade the
	// export and is not serialized.
	Scale []GradeBand `json:"-"`
}

// Transcript is the JSON/CSV transcript payload. GPA is not computed because
// the institution-configured grading scale carries labels, not grade points.
type Transcript struct {
	LearnerID   uuid.UUID       `json:"learnerId"`
	LearnerName string          `json:"learnerName"`
	ProgramCode string          `json:"programCode,omitempty"`
	ProgramName string          `json:"programName,omitempty"`
	Rows        []TranscriptRow `json:"rows"`
}

// CanManageHE gates program, curriculum and semester writes.
func CanManageHE(role string) bool {
	switch role {
	case RoleOwner, RoleAdmin, RoleBranchAdmin:
		return true
	default:
		return false
	}
}

// CanApproveKRS gates KRS decisions. Lecturers may approve; learners may not.
func CanApproveKRS(role string) bool {
	switch role {
	case RoleOwner, RoleAdmin, RoleBranchAdmin, RoleInstructor:
		return true
	default:
		return false
	}
}

// CanReadAcademicSetup requires a tenant-wide grant; HE-01 has no branch or program grants.
func CanReadAcademicSetup(role string) bool { return role == RoleOwner || role == RoleAdmin }

// CanViewAcademicRecords gates reading any learner's KHS/transcript.
func CanViewAcademicRecords(role string) bool { return CanApproveKRS(role) }

// CanTransitionSemester validates the semester lifecycle.
func CanTransitionSemester(from, to string) bool {
	switch from {
	case SemesterDraft:
		return to == SemesterOpen
	case SemesterOpen:
		return to == SemesterClosed
	case SemesterClosed:
		return to == SemesterOpen
	default:
		return false
	}
}

// CanTransitionKRS validates KRS decisions.
func CanTransitionKRS(from, to string) bool {
	switch from {
	case KRSDraft:
		return to == KRSSubmitted
	case KRSRejected:
		return to == KRSSubmitted
	case KRSSubmitted:
		return to == KRSApproved || to == KRSRejected
	default:
		return false
	}
}

// NormalizeProgram trims and validates a program.
func NormalizeProgram(p *Program) error {
	p.Code = strings.TrimSpace(p.Code)
	p.Name = strings.TrimSpace(p.Name)
	p.DegreeLevel = strings.TrimSpace(p.DegreeLevel)
	if p.Code == "" || p.Name == "" {
		return errValidation("program code and name are required")
	}
	if utf8.RuneCountInString(p.Code) > 32 || utf8.RuneCountInString(p.Name) > 160 {
		return errValidation("program code or name is too long")
	}
	if p.TotalCredits < 0 || p.TotalCredits > 1000 {
		return errValidation("total credits must be between 0 and 1000")
	}
	if p.SemesterCount < 0 || p.SemesterCount > 30 {
		return errValidation("semester count must be between 0 and 30")
	}
	if p.State == "" {
		p.State = ProgramDraft
	}
	return nil
}

// NormalizeCurriculumCourse validates a curriculum line.
func NormalizeCurriculumCourse(c *CurriculumCourse) error {
	c.Code = strings.TrimSpace(c.Code)
	c.Title = strings.TrimSpace(c.Title)
	c.Prerequisite = strings.TrimSpace(c.Prerequisite)
	if c.Code == "" || c.Title == "" {
		return errValidation("course code and title are required")
	}
	if c.SKS < 1 || c.SKS > 12 {
		return errValidation("SKS must be between 1 and 12")
	}
	if c.SemesterIndex < 1 || c.SemesterIndex > 20 {
		return errValidation("semester index must be between 1 and 20")
	}
	return nil
}

// NormalizeSemester validates a semester and its configured SKS ceiling.
func NormalizeSemester(s *Semester) error {
	s.Code = strings.TrimSpace(s.Code)
	s.Name = strings.TrimSpace(s.Name)
	if s.Code == "" || s.Name == "" {
		return errValidation("semester code and name are required")
	}
	if s.StartsAt.IsZero() || s.EndsAt.IsZero() {
		return errValidation("semester start and end are required")
	}
	if s.EndsAt.Before(s.StartsAt) {
		return errValidation("semester end must not be before start")
	}
	if s.MaxSKS < 1 || s.MaxSKS > 40 {
		return errValidation("max SKS must be between 1 and 40")
	}
	scale, err := NormalizeScale(s.GradingScale)
	if err != nil {
		return err
	}
	s.GradingScale = scale
	if s.State == "" {
		s.State = SemesterDraft
	}
	return nil
}

// NormalizeOffering validates an offered course.
func NormalizeOffering(o *Offering) error {
	o.Code = strings.TrimSpace(o.Code)
	o.Title = strings.TrimSpace(o.Title)
	if o.Code == "" || o.Title == "" {
		return errValidation("offering code and title are required")
	}
	if o.SKS < 1 || o.SKS > 12 {
		return errValidation("SKS must be between 1 and 12")
	}
	if o.Capacity < 0 || o.Capacity > 1000 {
		return errValidation("capacity must be between 0 and 1000")
	}
	if o.State == "" {
		o.State = OfferingDraft
	}
	return nil
}

// NormalizeScale validates and canonicalizes a grading scale. Bands are sorted
// by descending minimum so the highest band is applied first.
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
		out = append(out, GradeBand{Min: b.Min, Label: label})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Min > out[j].Min })
	return out, nil
}

// GradeFor maps a percentage onto the configured scale.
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

// ValidateKRSSelection checks that the resolved selection is non-empty, has no
// duplicate offerings, and fits inside the semester's configured SKS ceiling.
func ValidateKRSSelection(items []KRSItem, maxSKS int) error {
	if len(items) == 0 {
		return errValidation("select at least one offering")
	}
	if len(items) > 30 {
		return errValidation("a KRS may contain at most 30 offerings")
	}
	seen := map[uuid.UUID]bool{}
	total := 0
	for _, item := range items {
		if item.OfferingID == uuid.Nil {
			return errValidation("offeringId is required")
		}
		if seen[item.OfferingID] {
			return errValidation("duplicate offering in KRS")
		}
		seen[item.OfferingID] = true
		if item.SKS < 1 || item.SKS > 12 {
			return errValidation("offering SKS must be between 1 and 12")
		}
		total += item.SKS
	}
	if maxSKS > 0 && total > maxSKS {
		return errValidation("selected SKS exceeds the semester maximum")
	}
	return nil
}

// SumSKS totals a validated selection.
func SumSKS(items []KRSItem) int {
	total := 0
	for _, item := range items {
		total += item.SKS
	}
	return total
}

// BuildKHS computes the semester report from approved KRS lines and released
// results. Scores the projection does not have stay nil.
func BuildKHS(semester Semester, learnerID uuid.UUID, learnerName string, results []SemesterResult) KHS {
	out := KHS{
		Semester: semester, LearnerID: learnerID, LearnerName: learnerName,
		State: "computed", Results: make([]SemesterResult, 0, len(results)),
	}
	for _, r := range results {
		line := r
		if line.ScorePercent != nil {
			line.Grade = GradeFor(semester.GradingScale, *line.ScorePercent)
			out.Measured++
		}
		out.TotalSKS += line.SKS
		out.Results = append(out.Results, line)
	}
	return out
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
