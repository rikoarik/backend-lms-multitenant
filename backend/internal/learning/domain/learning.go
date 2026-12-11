// Package domain holds the WP04 learning rules: course draft validation,
// immutable published versions, offering capacity/schedule rules, the
// enrollment state machine, and progress/completion math. No transport, SQL or
// vendor SDK is imported here.
package domain

import (
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
)

// CourseStatus is the authoring lifecycle of a course.
type CourseStatus string

const (
	CourseDraft     CourseStatus = "draft"
	CoursePublished CourseStatus = "published"
	CourseArchived  CourseStatus = "archived"
)

// Visibility controls who may discover a course.
type Visibility string

const (
	VisibilityPrivate Visibility = "private"
	VisibilityTenant  Visibility = "tenant"
	VisibilityPublic  Visibility = "public"
)

// LessonKind separates content lessons from assessment placeholders owned by
// later work packages.
type LessonKind string

const (
	LessonContent    LessonKind = "content"
	LessonQuiz       LessonKind = "quiz"
	LessonAssignment LessonKind = "assignment"
)

// BlockKind is the type of one lesson block.
type BlockKind string

const (
	BlockHeading   BlockKind = "heading"
	BlockParagraph BlockKind = "paragraph"
	BlockImage     BlockKind = "image"
	BlockVideo     BlockKind = "video"
	BlockPDF       BlockKind = "pdf"
	BlockAudio     BlockKind = "audio"
	BlockEmbed     BlockKind = "embed"
	BlockQuiz      BlockKind = "quiz"
)

var validBlockKinds = map[BlockKind]bool{
	BlockHeading: true, BlockParagraph: true, BlockImage: true, BlockVideo: true,
	BlockPDF: true, BlockAudio: true, BlockEmbed: true, BlockQuiz: true,
}

// MediaKinds are the blocks backed by an uploaded media asset.
var MediaBlockKinds = map[BlockKind]bool{
	BlockImage: true, BlockVideo: true, BlockPDF: true, BlockAudio: true,
}

// Course is the authoring aggregate. Sections hold the mutable draft; published
// versions are separate immutable snapshots.
type Course struct {
	ID               uuid.UUID
	TenantID         uuid.UUID
	BranchID         *uuid.UUID
	Title            string
	Objective        string
	Locale           string
	Visibility       Visibility
	Prerequisite     string
	CompletionRule   string
	Status           CourseStatus
	OwnerUserID      *uuid.UUID
	CurrentVersionID *uuid.UUID
	// CurrentVersion is the published version number for list read models. It is
	// an aggregate read only; the draft keeps its own revision.
	CurrentVersion int
	DraftRevision  int
	CreatedAt      time.Time
	UpdatedAt      time.Time
	PublishedAt    *time.Time
	ArchivedAt     *time.Time
	Sections       []Section
	// SectionCount and LessonCount are read-model aggregates for list screens.
	SectionCount int
	LessonCount  int
}

// Section is one ordered course section in the draft.
type Section struct {
	ID       uuid.UUID
	TenantID uuid.UUID
	CourseID uuid.UUID
	Position int
	Title    string
	Lessons  []Lesson
}

// Lesson is one ordered lesson in a section.
type Lesson struct {
	ID              uuid.UUID
	TenantID        uuid.UUID
	CourseID        uuid.UUID
	SectionID       uuid.UUID
	Position        int
	Title           string
	Kind            LessonKind
	Required        bool
	DurationSeconds int
	Note            string
	Blocks          []Block
}

// Block is one content block inside a lesson.
type Block struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	CourseID     uuid.UUID
	LessonID     uuid.UUID
	Position     int
	Kind         BlockKind
	Title        string
	Body         string
	Alt          string
	Captions     string
	MediaAssetID *uuid.UUID
	EmbedURL     string
	Required     bool
	Note         string
}

// VersionStatus is the state of a course version snapshot.
type VersionStatus string

const (
	VersionPublished  VersionStatus = "published"
	VersionSuperseded VersionStatus = "superseded"
)

// Version is an immutable published snapshot of the course draft.
type Version struct {
	ID            uuid.UUID
	TenantID      uuid.UUID
	CourseID      uuid.UUID
	Version       int
	Status        VersionStatus
	AuthorUserID  *uuid.UUID
	ChangeSummary []string
	Content       VersionContent
	PublishedAt   time.Time
	CreatedAt     time.Time
}

// VersionContent is the frozen course content stored in a published version.
type VersionContent struct {
	Title          string           `json:"title"`
	Objective      string           `json:"objective"`
	Locale         string           `json:"locale"`
	Visibility     Visibility       `json:"visibility"`
	Prerequisite   string           `json:"prerequisite"`
	CompletionRule string           `json:"completionRule"`
	Sections       []VersionSection `json:"sections"`
}

// VersionSection is one section in a frozen version.
type VersionSection struct {
	ID      uuid.UUID       `json:"id"`
	Title   string          `json:"title"`
	Lessons []VersionLesson `json:"lessons"`
}

// VersionLesson is one lesson in a frozen version.
type VersionLesson struct {
	ID              uuid.UUID      `json:"id"`
	Title           string         `json:"title"`
	Kind            LessonKind     `json:"kind"`
	Required        bool           `json:"required"`
	DurationSeconds int            `json:"durationSeconds"`
	Note            string         `json:"note"`
	Blocks          []VersionBlock `json:"blocks"`
}

// CanSelfCompleteLesson permits explicit completion only for text-only content.
// Assessment and media completion require authoritative evidence not yet wired here.
func CanSelfCompleteLesson(lesson VersionLesson) bool {
	if lesson.Kind != LessonContent || len(lesson.Blocks) == 0 {
		return false
	}
	for _, block := range lesson.Blocks {
		if block.Kind != BlockHeading && block.Kind != BlockParagraph {
			return false
		}
	}
	return true
}

// VersionBlock is one block in a frozen version.
type VersionBlock struct {
	ID           uuid.UUID  `json:"id"`
	Kind         BlockKind  `json:"kind"`
	Title        string     `json:"title"`
	Body         string     `json:"body"`
	Alt          string     `json:"alt"`
	Captions     string     `json:"captions"`
	MediaAssetID *uuid.UUID `json:"mediaAssetId,omitempty"`
	EmbedURL     string     `json:"embedUrl,omitempty"`
	Required     bool       `json:"required"`
	Note         string     `json:"note"`
}

// OfferingMode describes how a course is delivered.
type OfferingMode string

const (
	OfferingInstructorLed OfferingMode = "instructor_led"
	OfferingSelfPaced     OfferingMode = "self_paced"
	OfferingCohort        OfferingMode = "cohort"
)

// EnrollmentPolicy is the offering's admission policy.
type EnrollmentPolicy string

const (
	PolicyInvite   EnrollmentPolicy = "invite"
	PolicyOpen     EnrollmentPolicy = "open"
	PolicyApproval EnrollmentPolicy = "approval"
)

// OfferingAccess separates free/open enrollment from invite-only and paid
// enrollment. Paid eligibility is an interface only; checkout is WP07.
type OfferingAccess string

const (
	AccessOpen   OfferingAccess = "open"
	AccessInvite OfferingAccess = "invite"
	AccessPaid   OfferingAccess = "paid"
)

// OfferingStatus is the stored state; scheduled/active/full are derived.
type OfferingStatus string

const (
	OfferingDraft     OfferingStatus = "draft"
	OfferingScheduled OfferingStatus = "scheduled"
	OfferingActive    OfferingStatus = "active"
	OfferingFull      OfferingStatus = "full"
	OfferingCanceled  OfferingStatus = "canceled"
	OfferingClosed    OfferingStatus = "closed"
)

// Offering is one scheduled delivery of a course.
type Offering struct {
	ID               uuid.UUID
	TenantID         uuid.UUID
	CourseID         uuid.UUID
	CourseVersionID  *uuid.UUID
	BranchID         *uuid.UUID
	Mode             OfferingMode
	Cohort           *string
	StartAt          *time.Time
	EndAt            *time.Time
	Timezone         string
	Capacity         int
	EnrollmentPolicy EnrollmentPolicy
	Access           OfferingAccess
	AccessDuration   string
	Status           OfferingStatus
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// EnrollmentState is the learner's position in the offering lifecycle.
type EnrollmentState string

const (
	EnrollmentInvited    EnrollmentState = "invited"
	EnrollmentWaitlisted EnrollmentState = "waitlisted"
	EnrollmentEnrolled   EnrollmentState = "enrolled"
	EnrollmentWithdrawn  EnrollmentState = "withdrawn"
	EnrollmentRevoked    EnrollmentState = "revoked"
	EnrollmentExpired    EnrollmentState = "expired"
)

// Enrollment is one learner's seat, invitation or waitlist entry.
type Enrollment struct {
	ID               uuid.UUID
	TenantID         uuid.UUID
	OfferingID       uuid.UUID
	LearnerUserID    *uuid.UUID
	LearnerEmail     string
	State            EnrollmentState
	WaitlistPosition *int
	Note             string
	InvitedAt        *time.Time
	EnrolledAt       *time.Time
	EndedAt          *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// ProgressRecord is a learner's state for one lesson.
type ProgressRecord struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	EnrollmentID uuid.UUID
	LessonID     uuid.UUID
	State        string
	Seconds      int
	Bookmarked   bool
	LastViewedAt time.Time
	CompletedAt  *time.Time
	UpdatedAt    time.Time
}

// ProgressSummary is the computed completion picture for an enrollment.
type ProgressSummary struct {
	Completed int
	Total     int
	Percent   int
}

// Roles allowed to author, publish and manage enrollments. Provisional WP04
// policy; the final grant matrix is a G1 decision (ADR-006).
func CanAuthor(role string) bool {
	switch role {
	case "owner", "admin", "instructor":
		return true
	default:
		return false
	}
}

// CanPublish is the provisional publish policy.
func CanPublish(role string) bool { return CanAuthor(role) }

// CanManageOfferings is the provisional offering/enrollment policy.
func CanManageOfferings(role string) bool { return CanAuthor(role) }

// ---------------------------------------------------------------------------
// Validation
// ---------------------------------------------------------------------------

func textLen(s string) int { return utf8.RuneCountInString(s) }

func requireText(field, value string, min, max int) error {
	v := strings.TrimSpace(value)
	if textLen(v) < min {
		return apperror.New(apperror.CodeValidation, field+" is required")
	}
	if textLen(v) > max {
		return apperror.New(apperror.CodeValidation, field+" is too long")
	}
	return nil
}

func optionalText(field, value string, max int) error {
	if textLen(strings.TrimSpace(value)) > max {
		return apperror.New(apperror.CodeValidation, field+" is too long")
	}
	return nil
}

// NormalizeCourse validates and trims the draft metadata in place.
func NormalizeCourse(c *Course) error {
	c.Title = strings.TrimSpace(c.Title)
	c.Objective = strings.TrimSpace(c.Objective)
	c.Prerequisite = strings.TrimSpace(c.Prerequisite)
	c.CompletionRule = strings.TrimSpace(c.CompletionRule)
	c.Locale = strings.TrimSpace(c.Locale)
	if c.Locale == "" {
		c.Locale = "id"
	}
	if err := requireText("title", c.Title, 3, 200); err != nil {
		return err
	}
	if err := optionalText("objective", c.Objective, 2000); err != nil {
		return err
	}
	if err := optionalText("prerequisite", c.Prerequisite, 2000); err != nil {
		return err
	}
	if err := optionalText("completion rule", c.CompletionRule, 2000); err != nil {
		return err
	}
	switch c.Visibility {
	case VisibilityPrivate, VisibilityTenant, VisibilityPublic:
	default:
		return apperror.New(apperror.CodeValidation, "invalid visibility")
	}
	if textLen(c.Locale) < 2 || textLen(c.Locale) > 16 {
		return apperror.New(apperror.CodeValidation, "invalid locale")
	}
	return nil
}

// NormalizeSections validates the draft structure for publishing.
func NormalizeSections(sections []Section) error { return normalizeSections(sections, true) }

// NormalizeDraftSections validates an autosaved draft. Incomplete content is
// allowed while authoring; publish enforces the complete structure.
func NormalizeDraftSections(sections []Section) error { return normalizeSections(sections, false) }

func normalizeSections(sections []Section, strict bool) error {
	if len(sections) == 0 {
		if strict {
			return apperror.New(apperror.CodeValidation, "at least one section is required")
		}
		return nil
	}
	if len(sections) > 100 {
		return apperror.New(apperror.CodeValidation, "too many sections")
	}
	for si := range sections {
		s := &sections[si]
		s.Title = strings.TrimSpace(s.Title)
		if err := requireText("section title", s.Title, 1, 200); err != nil {
			return err
		}
		if strict && len(s.Lessons) == 0 {
			return apperror.New(apperror.CodeValidation, "each section needs at least one lesson")
		}
		if len(s.Lessons) > 200 {
			return apperror.New(apperror.CodeValidation, "too many lessons in a section")
		}
		for li := range s.Lessons {
			l := &s.Lessons[li]
			l.Title = strings.TrimSpace(l.Title)
			l.Note = strings.TrimSpace(l.Note)
			if err := requireText("lesson title", l.Title, 1, 200); err != nil {
				return err
			}
			switch l.Kind {
			case LessonContent, LessonQuiz, LessonAssignment:
			default:
				return apperror.New(apperror.CodeValidation, "invalid lesson kind")
			}
			if l.DurationSeconds < 0 || l.DurationSeconds > 24*3600 {
				return apperror.New(apperror.CodeValidation, "invalid lesson duration")
			}
			if len(l.Blocks) > 100 {
				return apperror.New(apperror.CodeValidation, "too many lesson blocks")
			}
			for bi := range l.Blocks {
				if err := normalizeBlock(&l.Blocks[bi], strict); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func normalizeBlock(b *Block, strict bool) error {
	b.Title = strings.TrimSpace(b.Title)
	b.Body = strings.TrimSpace(b.Body)
	b.Alt = strings.TrimSpace(b.Alt)
	b.Captions = strings.TrimSpace(b.Captions)
	b.EmbedURL = strings.TrimSpace(b.EmbedURL)
	b.Note = strings.TrimSpace(b.Note)
	if !validBlockKinds[b.Kind] {
		return apperror.New(apperror.CodeValidation, "invalid lesson block kind")
	}
	if err := optionalText("block title", b.Title, 200); err != nil {
		return err
	}
	if err := optionalText("block body", b.Body, 20000); err != nil {
		return err
	}
	if strict && (b.Kind == BlockHeading || b.Kind == BlockParagraph) {
		if err := requireText("block body", b.Body, 1, 20000); err != nil {
			return err
		}
	}
	if strict && MediaBlockKinds[b.Kind] {
		if b.MediaAssetID == nil || *b.MediaAssetID == uuid.Nil {
			return apperror.New(apperror.CodeValidation, "media block requires an uploaded asset")
		}
		if b.Kind == BlockImage && b.Alt == "" {
			return apperror.New(apperror.CodeValidation, "image block requires alternative text")
		}
	}
	if b.Kind == BlockEmbed && (strict || b.EmbedURL != "") {
		if b.EmbedURL == "" {
			return apperror.New(apperror.CodeValidation, "embed block requires a URL")
		}
		u, err := url.Parse(b.EmbedURL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" {
			return apperror.New(apperror.CodeValidation, "embed URL must be an https URL")
		}
	}
	return nil
}

// ValidatePublishable enforces everything required before a version is frozen.
func ValidatePublishable(c *Course, sections []Section) error {
	if c.Status == CourseArchived {
		return apperror.New(apperror.CodeConflict, "archived courses cannot be published")
	}
	if err := NormalizeCourse(c); err != nil {
		return err
	}
	if c.Objective == "" {
		return apperror.New(apperror.CodeValidation, "objective is required before publishing")
	}
	if err := NormalizeSections(sections); err != nil {
		return err
	}
	for _, s := range sections {
		for _, l := range s.Lessons {
			if l.Kind == LessonContent && len(l.Blocks) == 0 {
				return apperror.New(apperror.CodeValidation, "content lessons need at least one block")
			}
		}
	}
	return nil
}

// FreezeContent builds the immutable snapshot for a published version.
func FreezeContent(c Course, sections []Section) VersionContent {
	content := VersionContent{
		Title: c.Title, Objective: c.Objective, Locale: c.Locale, Visibility: c.Visibility,
		Prerequisite: c.Prerequisite, CompletionRule: c.CompletionRule,
	}
	for _, s := range sections {
		vs := VersionSection{ID: s.ID, Title: s.Title}
		for _, l := range s.Lessons {
			vl := VersionLesson{
				ID: l.ID, Title: l.Title, Kind: l.Kind, Required: l.Required,
				DurationSeconds: l.DurationSeconds, Note: l.Note,
			}
			for _, b := range l.Blocks {
				vl.Blocks = append(vl.Blocks, VersionBlock{
					ID: b.ID, Kind: b.Kind, Title: b.Title, Body: b.Body, Alt: b.Alt, Captions: b.Captions,
					MediaAssetID: b.MediaAssetID, EmbedURL: b.EmbedURL, Required: b.Required, Note: b.Note,
				})
			}
			vs.Lessons = append(vs.Lessons, vl)
		}
		content.Sections = append(content.Sections, vs)
	}
	return content
}

// CountContent counts sections and lessons for list summaries.
func CountContent(sections []Section) (sectionCount, lessonCount int) {
	return len(sections), countLessons(sections)
}

func countLessons(sections []Section) int {
	n := 0
	for _, s := range sections {
		n += len(s.Lessons)
	}
	return n
}

// CountVersionContent counts sections and lessons in a frozen version.
func CountVersionContent(c VersionContent) (sectionCount, lessonCount int) {
	for _, s := range c.Sections {
		sectionCount++
		lessonCount += len(s.Lessons)
	}
	return sectionCount, lessonCount
}

// ---------------------------------------------------------------------------
// Offerings
// ---------------------------------------------------------------------------

// NormalizeOffering validates the offering in place.
func NormalizeOffering(o *Offering) error {
	o.Timezone = strings.TrimSpace(o.Timezone)
	o.AccessDuration = strings.TrimSpace(o.AccessDuration)
	if o.Cohort != nil {
		trimmed := strings.TrimSpace(*o.Cohort)
		if trimmed == "" {
			o.Cohort = nil
		} else {
			o.Cohort = &trimmed
		}
	}
	switch o.Mode {
	case OfferingInstructorLed, OfferingSelfPaced, OfferingCohort:
	default:
		return apperror.New(apperror.CodeValidation, "invalid offering mode")
	}
	if o.Mode == OfferingCohort && o.Cohort == nil {
		return apperror.New(apperror.CodeValidation, "cohort offerings need a cohort name")
	}
	switch o.EnrollmentPolicy {
	case PolicyInvite, PolicyOpen, PolicyApproval:
	default:
		return apperror.New(apperror.CodeValidation, "invalid enrollment policy")
	}
	switch o.Access {
	case AccessOpen, AccessInvite, AccessPaid:
	default:
		return apperror.New(apperror.CodeValidation, "invalid offering access")
	}
	if o.Timezone == "" {
		o.Timezone = "UTC"
	}
	if _, err := time.LoadLocation(o.Timezone); err != nil {
		return apperror.New(apperror.CodeValidation, "invalid time zone")
	}
	if o.Capacity < 0 || o.Capacity > 1_000_000 {
		return apperror.New(apperror.CodeValidation, "invalid capacity")
	}
	if o.StartAt != nil && o.EndAt != nil && !o.EndAt.After(*o.StartAt) {
		return apperror.New(apperror.CodeValidation, "the end must be after the start")
	}
	if err := optionalText("access duration", o.AccessDuration, 200); err != nil {
		return err
	}
	return nil
}

// DerivedStatus computes the visible offering status from stored state,
// schedule and seat usage.
func DerivedStatus(o Offering, enrolled int, now time.Time) OfferingStatus {
	switch o.Status {
	case OfferingCanceled, OfferingClosed, OfferingDraft:
		return o.Status
	}
	if o.StartAt != nil && now.Before(*o.StartAt) {
		return OfferingScheduled
	}
	if o.EndAt != nil && now.After(*o.EndAt) {
		return OfferingClosed
	}
	if o.Capacity > 0 && enrolled >= o.Capacity {
		return OfferingFull
	}
	return OfferingActive
}

// Eligibility is the result of the enrollment policy check.
type Eligibility struct {
	CanEnroll       bool
	CanWaitlist     bool
	RequiresPayment bool
	Reason          string
}

// EvaluateEnrollment is the free/private/paid eligibility interface. Paid
// enrollment is honestly blocked until the WP07 checkout and verified payment
// exist; it never fabricates a successful paid enrollment.
func EvaluateEnrollment(o Offering, status OfferingStatus, enrolled int, now time.Time) Eligibility {
	if o.Status == OfferingCanceled {
		return Eligibility{Reason: "This offering was canceled."}
	}
	if status == OfferingClosed {
		return Eligibility{Reason: "This offering is closed."}
	}
	if status == OfferingDraft {
		return Eligibility{Reason: "This offering is not published yet."}
	}
	if o.Access == AccessPaid {
		return Eligibility{RequiresPayment: true, Reason: "Paid enrollment needs checkout, which is not available yet."}
	}
	full := o.Capacity > 0 && enrolled >= o.Capacity
	if full {
		if o.EnrollmentPolicy == PolicyApproval {
			return Eligibility{CanWaitlist: true, Reason: "This offering is full. Ask to join the waitlist."}
		}
		return Eligibility{CanWaitlist: true, Reason: "This offering is full. Join the waitlist to be considered."}
	}
	if o.EnrollmentPolicy == PolicyInvite && o.Access != AccessOpen {
		return Eligibility{Reason: "This offering is invitation only."}
	}
	return Eligibility{CanEnroll: true}
}

// SeatsRemaining is capacity minus enrolled, or -1 when capacity is unlimited.
func SeatsRemaining(o Offering, enrolled int) int {
	if o.Capacity <= 0 {
		return -1
	}
	left := o.Capacity - enrolled
	if left < 0 {
		return 0
	}
	return left
}

// ---------------------------------------------------------------------------
// Enrollments
// ---------------------------------------------------------------------------

// NormalizeEmail lowercases and trims an address for storage and lookup.
func NormalizeEmail(email string) (string, error) {
	e := strings.ToLower(strings.TrimSpace(email))
	if len(e) < 3 || len(e) > 254 || !strings.Contains(e, "@") || strings.HasPrefix(e, "@") || strings.HasSuffix(e, "@") {
		return "", apperror.New(apperror.CodeValidation, "a valid learner email is required")
	}
	if strings.ContainsAny(e, " \t\r\n") {
		return "", apperror.New(apperror.CodeValidation, "a valid learner email is required")
	}
	return e, nil
}

// EnrollmentAction is the requested enrollment transition.
type EnrollmentAction string

const (
	ActionInvite   EnrollmentAction = "invite"
	ActionEnroll   EnrollmentAction = "enroll"
	ActionWaitlist EnrollmentAction = "waitlist"
	ActionWithdraw EnrollmentAction = "withdraw"
	ActionRevoke   EnrollmentAction = "revoke"
)

// ApplyEnrollmentTransition returns the target state for an action.
func ApplyEnrollmentTransition(current EnrollmentState, action EnrollmentAction) (EnrollmentState, error) {
	switch action {
	case ActionInvite:
		if current == EnrollmentEnrolled {
			return "", apperror.New(apperror.CodeConflict, "the learner is already enrolled")
		}
		return EnrollmentInvited, nil
	case ActionEnroll:
		switch current {
		// No prior row: an eligible learner may enroll or be enrolled directly.
		case "":
			return EnrollmentEnrolled, nil
		case EnrollmentInvited, EnrollmentWaitlisted, EnrollmentWithdrawn, EnrollmentExpired:
			return EnrollmentEnrolled, nil
		}
		return "", apperror.New(apperror.CodeConflict, "the learner cannot be enrolled from this state")
	case ActionWaitlist:
		switch current {
		case EnrollmentWaitlisted, EnrollmentEnrolled:
			return "", apperror.New(apperror.CodeConflict, "the learner is already on the roster")
		}
		return EnrollmentWaitlisted, nil
	case ActionWithdraw:
		if current != EnrollmentEnrolled && current != EnrollmentWaitlisted && current != EnrollmentInvited {
			return "", apperror.New(apperror.CodeConflict, "the learner cannot withdraw from this state")
		}
		return EnrollmentWithdrawn, nil
	case ActionRevoke:
		if current == EnrollmentRevoked {
			return "", apperror.New(apperror.CodeConflict, "the enrollment is already revoked")
		}
		return EnrollmentRevoked, nil
	}
	return "", apperror.New(apperror.CodeValidation, "invalid enrollment action")
}

// ProgressMath computes completion over required lessons.
func ProgressMath(requiredLessons int, completed int) ProgressSummary {
	if requiredLessons == 0 {
		return ProgressSummary{Completed: 0, Total: 0, Percent: 0}
	}
	if completed > requiredLessons {
		completed = requiredLessons
	}
	return ProgressSummary{
		Completed: completed,
		Total:     requiredLessons,
		Percent:   completed * 100 / requiredLessons,
	}
}

// NextWaitlistPosition returns the next position after the current maximum.
func NextWaitlistPosition(currentMax int) int { return currentMax + 1 }
