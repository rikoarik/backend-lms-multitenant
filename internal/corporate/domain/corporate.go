// Package domain holds the WP11 corporate training rules: programs, competency
// frameworks, learning paths, employee assignments and derived completion. It is
// independent of HTTP, SQL and provider SDKs.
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
	PresetCorporate = "corporate"

	RoleOwner       = "owner"
	RoleAdmin       = "admin"
	RoleBranchAdmin = "branch_admin"
	RoleInstructor  = "instructor"
	RoleLearner     = "learner"
	RoleSupervisor  = "supervisor"
)

// Lifecycle vocabularies.
const (
	StateDraft    = "draft"
	StateActive   = "active"
	StateArchived = "archived"

	AssignmentAssigned  = "assigned"
	AssignmentCompleted = "completed"
	AssignmentWaived    = "waived"
	AssignmentRevoked   = "revoked"
)

// Compliance is derived at read time; it is never stored.
const (
	CompliancePending   = "pending"
	ComplianceOverdue   = "overdue"
	ComplianceCompleted = "completed"
	ComplianceWaived    = "waived"
	ComplianceRevoked   = "revoked"
)

// Program is a corporate training program.
type Program struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	Name        string
	Description string
	State       string
	CreatedAt   time.Time
}

// Competency is one entry of the tenant competency framework. The scale comes
// from the institution; a score outside it is rejected, never clamped silently.
type Competency struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	Code        string
	Name        string
	Description string
	ScaleMin    int
	ScaleMax    int
	CreatedAt   time.Time
}

// PathItem is one step in a learning path.
type PathItem struct {
	Sequence int
	Title    string
	CourseID *uuid.UUID
	Required bool
}

// Path is an ordered learning path in a program.
type Path struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	ProgramID    uuid.UUID
	Name         string
	Description  string
	ValidityDays int
	State        string
	Items        []PathItem
	CreatedAt    time.Time
}

// Group is an employee group with an optional branch and one supervisor.
// Membership is the source of headcount; no counter is stored.
type Group struct {
	ID          uuid.UUID
	TenantID    uuid.UUID
	BranchID    *uuid.UUID
	Name        string
	Description string
	State       string
	Manager     string
	Headcount   int
	CreatedAt   time.Time
}

// GroupMember is one employee in a group. DisplayName comes from the user row.
type GroupMember struct {
	GroupID     uuid.UUID
	UserID      uuid.UUID
	Role        string
	DisplayName string
	CreatedAt   time.Time
}

// Group membership roles.
const (
	GroupMemberRole     = "member"
	GroupSupervisorRole = "supervisor"
)

// ValidGroupRole reports whether role is a known group membership role.
func ValidGroupRole(role string) bool {
	return role == GroupMemberRole || role == GroupSupervisorRole
}

// NormalizeGroup validates a group name and description and defaults state.
func NormalizeGroup(g *Group) error {
	g.Name = strings.TrimSpace(g.Name)
	g.Description = strings.TrimSpace(g.Description)
	if g.Name == "" {
		return errValidation("group name is required")
	}
	if utf8.RuneCountInString(g.Name) > 160 {
		return errValidation("group name must be 160 characters or fewer")
	}
	if utf8.RuneCountInString(g.Description) > 2000 {
		return errValidation("group description must be 2000 characters or fewer")
	}
	if g.State == "" {
		g.State = StateActive
	}
	if g.State != StateActive && g.State != StateArchived {
		return errValidation("group state must be active or archived")
	}
	return nil
}

// CanManageGroups gates group and membership writes. Branch scoping is applied
// by the caller once the branch grant exists; this predicate is tenant-wide.
func CanManageGroups(role string) bool {
	switch role {
	case RoleOwner, RoleAdmin, RoleBranchAdmin:
		return true
	default:
		return false
	}
}

// Assignment links a path to an employee with a server-owned due date.
type Assignment struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	PathID          uuid.UUID
	LearnerUserID   uuid.UUID
	LearnerName     string
	GroupID         *uuid.UUID
	DueAt           time.Time
	State           string
	CompletedAt     *time.Time
	ExtendedAt      *time.Time
	ExtensionReason string
	CreatedAt       time.Time
}

// Evidence is a competency observation with an explicit source.
type Evidence struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	CompetencyID uuid.UUID
	LearnerID    uuid.UUID
	LearnerName  string
	Score        int
	Source       string
	Note         string
	AssessedBy   *uuid.UUID
	CreatedAt    time.Time
}

// Completion is the derived progress for one learner/course.
type Completion struct {
	CourseID         uuid.UUID
	RequiredLessons  int
	CompletedLessons int
	Percent          int
	CompletedAt      *time.Time
}

// CanManageCorporate gates program, competency, path and assignment writes.
func CanManageCorporate(role string) bool {
	switch role {
	case RoleOwner, RoleAdmin, RoleBranchAdmin:
		return true
	default:
		return false
	}
}

// CanAssignCorporate gates assignment and evidence writes. Supervisors may
// assign and assess within their branch; instructors may assess only.
func CanAssignCorporate(role string) bool {
	switch role {
	case RoleOwner, RoleAdmin, RoleBranchAdmin, RoleSupervisor:
		return true
	default:
		return false
	}
}

// CanAssessCorporate gates competency evidence.
func CanAssessCorporate(role string) bool {
	switch role {
	case RoleOwner, RoleAdmin, RoleBranchAdmin, RoleSupervisor, RoleInstructor:
		return true
	default:
		return false
	}
}

// CanViewCorporate gates reading the corporate workspace.
func CanViewCorporate(role string) bool {
	switch role {
	case RoleOwner, RoleAdmin, RoleBranchAdmin, RoleSupervisor, RoleInstructor, RoleLearner:
		return true
	default:
		return false
	}
}

// CanTransitionPath validates the path lifecycle.
func CanTransitionPath(from, to string) bool {
	switch from {
	case StateDraft:
		return to == StateActive
	case StateActive:
		return to == StateArchived
	case StateArchived:
		return to == StateActive
	default:
		return false
	}
}

// NormalizeProgram trims and validates a program.
func NormalizeProgram(p *Program) error {
	p.Name = strings.TrimSpace(p.Name)
	p.Description = strings.TrimSpace(p.Description)
	if p.Name == "" {
		return errValidation("program name is required")
	}
	if utf8.RuneCountInString(p.Name) > 160 || utf8.RuneCountInString(p.Description) > 4000 {
		return errValidation("program name or description is too long")
	}
	if p.State == "" {
		p.State = StateDraft
	}
	return nil
}

// NormalizeCompetency trims and validates a competency scale.
func NormalizeCompetency(c *Competency) error {
	c.Code = strings.TrimSpace(c.Code)
	c.Name = strings.TrimSpace(c.Name)
	c.Description = strings.TrimSpace(c.Description)
	if c.Code == "" || c.Name == "" {
		return errValidation("competency code and name are required")
	}
	if c.ScaleMin < 0 || c.ScaleMax > 100 || c.ScaleMax <= c.ScaleMin {
		return errValidation("competency scale must satisfy 0 <= min < max <= 100")
	}
	return nil
}

// NormalizePath trims, validates and orders a path and its items.
func NormalizePath(p *Path) error {
	p.Name = strings.TrimSpace(p.Name)
	p.Description = strings.TrimSpace(p.Description)
	if p.Name == "" {
		return errValidation("path name is required")
	}
	if p.ValidityDays < 0 || p.ValidityDays > 3650 {
		return errValidation("validity days must be between 0 and 3650")
	}
	if len(p.Items) == 0 {
		return errValidation("a path needs at least one item")
	}
	if len(p.Items) > 100 {
		return errValidation("a path may have at most 100 items")
	}
	seen := map[int]bool{}
	items := make([]PathItem, 0, len(p.Items))
	for _, item := range p.Items {
		item.Title = strings.TrimSpace(item.Title)
		if item.Title == "" {
			return errValidation("path item title is required")
		}
		if item.Sequence < 1 || item.Sequence > 100 {
			return errValidation("path item sequence must be between 1 and 100")
		}
		if seen[item.Sequence] {
			return errValidation("duplicate path item sequence")
		}
		seen[item.Sequence] = true
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Sequence < items[j].Sequence })
	p.Items = items
	if p.State == "" {
		p.State = StateDraft
	}
	return nil
}

// NormalizeAssignment validates an assignment. The due date is required and is
// always the server's UTC instant supplied by the caller.
func NormalizeAssignment(a *Assignment) error {
	if a.PathID == uuid.Nil || a.LearnerUserID == uuid.Nil {
		return errValidation("pathId and learnerUserId are required")
	}
	if a.DueAt.IsZero() {
		return errValidation("dueAt is required")
	}
	if a.State == "" {
		a.State = AssignmentAssigned
	}
	return nil
}

// ValidateEvidence checks the score against the competency scale and requires
// an explicit source.
func ValidateEvidence(score, min, max int, source string) error {
	if strings.TrimSpace(source) == "" {
		return errValidation("evidence source is required")
	}
	if score < min || score > max {
		return errValidation("evidence score is outside the competency scale")
	}
	return nil
}

// ValidateExtension requires a future due date and a reason.
func CanExtendAssignment(state string) bool {
	return state == AssignmentAssigned
}

// PathCompletion derives completion for an assignment path from per-course
// progress. Every required item with a course must be complete; an item without
// a course is ignored because there is nothing to measure. When nothing is
// measurable the completion is 0, never a fabricated pass.
func PathCompletion(items []PathItem, progress map[uuid.UUID]Completion) (percent int, completed bool, at *time.Time) {
	measurable := 0
	lowest := 100
	var latest *time.Time
	for _, item := range items {
		if !item.Required || item.CourseID == nil {
			continue
		}
		measurable++
		c, ok := progress[*item.CourseID]
		if !ok {
			return 0, false, nil
		}
		if c.Percent < lowest {
			lowest = c.Percent
		}
		if c.Percent >= 100 && c.CompletedAt != nil {
			if latest == nil || c.CompletedAt.After(*latest) {
				t := *c.CompletedAt
				latest = &t
			}
		}
	}
	if measurable == 0 {
		return 0, false, nil
	}
	if lowest < 0 {
		lowest = 0
	}
	return lowest, lowest >= 100, latest
}

// Compliance derives the assignment status for display. A completed assignment
// remains completed after its due date; an assigned one becomes overdue.
func Compliance(a Assignment, now time.Time) string {
	switch a.State {
	case AssignmentCompleted:
		return ComplianceCompleted
	case AssignmentWaived:
		return ComplianceWaived
	case AssignmentRevoked:
		return ComplianceRevoked
	default:
		if now.After(a.DueAt) {
			return ComplianceOverdue
		}
		return CompliancePending
	}
}

// ValidityExpiry returns the retraining deadline for a completed assignment
// when the path configures validity_days. A zero value means no expiry.
func ValidityExpiry(completedAt *time.Time, validityDays int) *time.Time {
	if completedAt == nil || validityDays <= 0 {
		return nil
	}
	t := completedAt.AddDate(0, 0, validityDays)
	return &t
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
