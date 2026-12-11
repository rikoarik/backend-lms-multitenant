package application

import (
	"context"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/learning/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
)

// Service implements the WP04 learning use cases. Business rules live here and
// in the domain package; handlers only decode input and map results.
type Service struct {
	repos RepoFactory
	tx    Transactor
	clock Clock
	users UserDirectory
	media MediaReadiness
	gate  ModuleGate
}

// NewService wires the learning service.
func NewService(repos RepoFactory, tx Transactor, clock Clock, users UserDirectory, media MediaReadiness, gate ModuleGate) *Service {
	return &Service{repos: repos, tx: tx, clock: clock, users: users, media: media, gate: gate}
}

// ensureLearning enforces the entitlement step before any learning action.
// A missing resolver fails closed rather than granting access.
func (s *Service) ensureLearning(ctx context.Context, actor authn.Actor, access WorkspaceAccess) error {
	if s.gate == nil {
		return apperror.New(apperror.CodeUnavailable, "the entitlement resolver is not configured")
	}
	on, err := s.gate.LearningEnabled(ctx, actor.UserID, access.TenantID)
	if err != nil {
		return err
	}
	if !on {
		return apperror.New(apperror.CodeDenied, "the learning module is not enabled for this workspace")
	}
	return nil
}

func (s *Service) now() time.Time {
	if s.clock != nil {
		return s.clock.Now()
	}
	return time.Now()
}

func tenantScope(actorID, tenantID uuid.UUID) db.Scope {
	return db.Scope{ActorID: actorID, TenantID: tenantID}
}

// ---------------------------------------------------------------------------
// Inputs and views
// ---------------------------------------------------------------------------

// BlockInput is one authoring block.
type BlockInput struct {
	ID           uuid.UUID
	Kind         domain.BlockKind
	Title        string
	Body         string
	Alt          string
	Captions     string
	MediaAssetID *uuid.UUID
	EmbedURL     string
	Required     bool
	Note         string
}

// LessonInput is one authoring lesson.
type LessonInput struct {
	ID              uuid.UUID
	Title           string
	Kind            domain.LessonKind
	Required        bool
	DurationSeconds int
	Note            string
	Blocks          []BlockInput
}

// SectionInput is one authoring section.
type SectionInput struct {
	ID      uuid.UUID
	Title   string
	Lessons []LessonInput
}

// CourseInput is the course draft payload.
type CourseInput struct {
	Title                 string
	Objective             string
	Locale                string
	Visibility            domain.Visibility
	Prerequisite          string
	CompletionRule        string
	BranchID              *uuid.UUID
	Sections              []SectionInput
	BaseVersionID         *uuid.UUID
	ExpectedDraftRevision *int
}

// OfferingInput is the offering create/update payload.
type OfferingInput struct {
	CourseID         uuid.UUID
	Mode             domain.OfferingMode
	Cohort           *string
	StartAt          *time.Time
	EndAt            *time.Time
	Timezone         string
	Capacity         int
	EnrollmentPolicy domain.EnrollmentPolicy
	Access           domain.OfferingAccess
	AccessDuration   string
	Status           domain.OfferingStatus
	BranchID         *uuid.UUID
}

// CourseView adds read-model fields for the course screens.
type CourseView struct {
	Course    domain.Course
	OwnerName string
}

// VersionView adds the author name for the version timeline.
type VersionView struct {
	Version    domain.Version
	AuthorName string
}

// OfferingView adds course and seat information.
type OfferingView struct {
	Offering    domain.Offering
	CourseTitle string
	// CourseObjective, CourseVisibility and CoursePrerequisite describe the
	// course for discovery surfaces. They stay empty when a caller did not load
	// the course.
	CourseObjective    string
	CourseVisibility   string
	CoursePrerequisite string
	Enrolled           int
	Status             domain.OfferingStatus
	SeatsLeft          int
}

// EnrollmentView adds the learner display name.
type EnrollmentView struct {
	Enrollment  domain.Enrollment
	LearnerName string
	// Progress is computed for the learner home. It stays zero for roster views,
	// where computing every learner's progress would be an unbounded read.
	Progress domain.ProgressSummary
}

// OutlineItem is one lesson in the player outline.
type OutlineItem struct {
	ID              uuid.UUID
	Title           string
	Kind            domain.LessonKind
	Required        bool
	DurationSeconds int
	// Blocks is the number of content blocks in the lesson. It is a read-model
	// aggregate for the outline list.
	Blocks    int
	Completed bool
}

// PlayerBlock is one block with resolved media readiness.
type PlayerBlock struct {
	Block        domain.VersionBlock
	SourceStatus string
}

// PlayerView is the learner lesson payload.
type PlayerView struct {
	Offering domain.Offering
	Course   domain.Course
	Version  domain.Version
	Section  string
	Lesson   *domain.VersionLesson
	Outline  []OutlineItem
	Blocks   []PlayerBlock
	Progress domain.ProgressSummary
	// OwnerName is the course owner's display name, shown as the instructor.
	OwnerName string
}

// MyLearningView is the learner home.
type MyLearningView struct {
	Enrollments []EnrollmentView
	Offerings   []OfferingView
	Discovery   []OfferingView
}

// ---------------------------------------------------------------------------
// Authoring
// ---------------------------------------------------------------------------

// ListCourses returns tenant courses with section/lesson counts.
func (s *Service) ListCourses(ctx context.Context, actor authn.Actor, access WorkspaceAccess, branchID *uuid.UUID) ([]CourseView, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return nil, err
	}
	var courses []domain.Course
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		var err error
		courses, err = s.repos.For(exec).Courses().List(ctx, access.TenantID, branchID)
		return err
	})
	if err != nil {
		return nil, err
	}
	// Resolve every owner in one round trip after the read transaction closed.
	ownerIDs := make([]*uuid.UUID, 0, len(courses))
	for i := range courses {
		ownerIDs = append(ownerIDs, courses[i].OwnerUserID)
	}
	ownerNames := s.displayNames(ctx, access.TenantID, distinctIDs(ownerIDs...))
	views := make([]CourseView, 0, len(courses))
	for _, course := range courses {
		view := CourseView{Course: course}
		if course.OwnerUserID != nil {
			view.OwnerName = ownerNames[*course.OwnerUserID]
		}
		views = append(views, view)
	}
	return views, nil
}

// GetCourse returns one course with its working draft.
func (s *Service) GetCourse(ctx context.Context, actor authn.Actor, access WorkspaceAccess, courseID uuid.UUID) (CourseView, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return CourseView{}, err
	}
	var out CourseView
	var ownerID *uuid.UUID
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		c, err := s.repos.For(exec).Courses().Get(ctx, access.TenantID, courseID)
		if err != nil {
			return err
		}
		c.SectionCount, c.LessonCount = domain.CountContent(c.Sections)
		out = CourseView{Course: *c}
		ownerID = c.OwnerUserID
		return nil
	})
	if err != nil {
		return CourseView{}, err
	}
	if ownerID != nil {
		out.OwnerName = s.displayNames(ctx, access.TenantID, distinctIDs(ownerID))[*ownerID]
	}
	return out, nil
}

// CreateCourse creates an empty draft owned by the author.
func (s *Service) CreateCourse(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in CourseInput) (CourseView, error) {
	if !domain.CanAuthor(access.Role) {
		return CourseView{}, apperror.New(apperror.CodeDenied, "authoring courses requires an instructor or organization administrator")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return CourseView{}, err
	}
	now := s.now()
	course := domain.Course{
		ID: uuid.New(), TenantID: access.TenantID, BranchID: in.BranchID,
		Title: in.Title, Objective: in.Objective, Locale: in.Locale,
		Visibility: in.Visibility, Prerequisite: in.Prerequisite,
		CompletionRule: in.CompletionRule, Status: domain.CourseDraft,
		OwnerUserID: &actor.UserID, DraftRevision: 1, CreatedAt: now, UpdatedAt: now,
	}
	if course.Visibility == "" {
		course.Visibility = domain.VisibilityPrivate
	}
	if err := domain.NormalizeCourse(&course); err != nil {
		return CourseView{}, err
	}
	sections := s.buildSections(in.Sections)
	if err := domain.NormalizeDraftSections(sections); err != nil {
		return CourseView{}, err
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		if err := repos.Courses().Create(ctx, &course); err != nil {
			return err
		}
		return repos.Courses().ReplaceDraft(ctx, access.TenantID, course.ID, sections)
	})
	if err != nil {
		return CourseView{}, err
	}
	course.Sections = sections
	course.SectionCount, course.LessonCount = domain.CountContent(sections)
	return CourseView{Course: course, OwnerName: actor.DisplayName}, nil
}

// UpdateDraftMetadata changes only metadata edited by the web builder; lesson
// structure and other course settings remain owned by the existing draft.
func (s *Service) UpdateDraftMetadata(ctx context.Context, actor authn.Actor, access WorkspaceAccess, courseID uuid.UUID, title, objective string) (CourseView, error) {
	if !domain.CanAuthor(access.Role) {
		return CourseView{}, apperror.New(apperror.CodeDenied, "editing courses requires an instructor or organization administrator")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return CourseView{}, err
	}
	var out CourseView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repo := s.repos.For(exec).Courses()
		course, err := repo.GetForUpdate(ctx, access.TenantID, courseID)
		if err != nil {
			return err
		}
		if course.Status == domain.CourseArchived {
			return apperror.New(apperror.CodeConflict, "archived courses cannot be edited")
		}
		course.Title, course.Objective = title, objective
		if err := domain.NormalizeCourse(course); err != nil {
			return err
		}
		if err := repo.UpdateMetadata(ctx, access.TenantID, courseID, course.Title, course.Objective, s.now()); err != nil {
			return err
		}
		course, err = repo.Get(ctx, access.TenantID, courseID)
		if err != nil {
			return err
		}
		course.SectionCount, course.LessonCount = domain.CountContent(course.Sections)
		out.Course = *course
		return nil
	})
	if err == nil && out.Course.OwnerUserID != nil {
		out.OwnerName = s.displayNames(ctx, access.TenantID, distinctIDs(out.Course.OwnerUserID))[*out.Course.OwnerUserID]
	}
	return out, err
}

// SaveDraft replaces the working draft. Published versions are never touched;
// editing always continues from the mutable draft.
func (s *Service) SaveDraft(ctx context.Context, actor authn.Actor, access WorkspaceAccess, courseID uuid.UUID, in CourseInput) (CourseView, error) {
	if !domain.CanAuthor(access.Role) {
		return CourseView{}, apperror.New(apperror.CodeDenied, "editing courses requires an instructor or organization administrator")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return CourseView{}, err
	}
	sections := s.buildSections(in.Sections)
	if err := domain.NormalizeDraftSections(sections); err != nil {
		return CourseView{}, err
	}
	var out CourseView
	var ownerID *uuid.UUID
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		c, err := repos.Courses().GetForUpdate(ctx, access.TenantID, courseID)
		if err != nil {
			return err
		}
		if c.Status == domain.CourseArchived {
			return apperror.New(apperror.CodeConflict, "archived courses cannot be edited")
		}
		if in.ExpectedDraftRevision != nil && c.DraftRevision != *in.ExpectedDraftRevision {
			return apperror.New(apperror.CodeConflict, "the draft changed; reload it before saving again")
		}
		if in.BaseVersionID != nil {
			// A published version is immutable; authoring always continues on the
			// mutable draft. This matches the reviewed FE contract.
			return apperror.New(apperror.CodeConflict, "published versions are immutable; edit the draft")
		}
		c.Title, c.Objective, c.Locale = in.Title, in.Objective, in.Locale
		if in.Visibility != "" {
			c.Visibility = in.Visibility
		}
		c.Prerequisite, c.CompletionRule = in.Prerequisite, in.CompletionRule
		if in.BranchID != nil {
			c.BranchID = in.BranchID
		}
		c.UpdatedAt = s.now()
		c.DraftRevision++
		if err := domain.NormalizeCourse(c); err != nil {
			return err
		}
		if err := repos.Courses().Update(ctx, c); err != nil {
			return err
		}
		if err := repos.Courses().ReplaceDraft(ctx, access.TenantID, courseID, sections); err != nil {
			return err
		}
		c.Sections = sections
		c.SectionCount, c.LessonCount = domain.CountContent(sections)
		out = CourseView{Course: *c}
		ownerID = c.OwnerUserID
		return nil
	})
	if err != nil {
		return CourseView{}, err
	}
	if ownerID != nil {
		out.OwnerName = s.displayNames(ctx, access.TenantID, distinctIDs(ownerID))[*ownerID]
	}
	return out, nil
}

// Publish freezes the draft into a new immutable version.
func (s *Service) Publish(ctx context.Context, actor authn.Actor, access WorkspaceAccess, courseID uuid.UUID, reason string, confirm bool) (VersionView, error) {
	if !domain.CanPublish(access.Role) {
		return VersionView{}, apperror.New(apperror.CodeDenied, "publishing requires an instructor or organization administrator")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return VersionView{}, err
	}
	if !confirm {
		return VersionView{}, apperror.New(apperror.CodeValidation, "publishing must be confirmed")
	}
	reason = strings.TrimSpace(reason)
	if len([]rune(reason)) < 3 {
		return VersionView{}, apperror.New(apperror.CodeValidation, "a change summary is required")
	}

	var course domain.Course
	if err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		c, err := s.repos.For(exec).Courses().GetForUpdate(ctx, access.TenantID, courseID)
		if err != nil {
			return err
		}
		course = *c
		return nil
	}); err != nil {
		return VersionView{}, err
	}
	if err := domain.ValidatePublishable(&course, course.Sections); err != nil {
		return VersionView{}, err
	}
	if err := s.preflight(ctx, actor, access, course.Sections); err != nil {
		return VersionView{}, err
	}

	now := s.now()
	version := domain.Version{
		ID: uuid.New(), TenantID: access.TenantID, CourseID: course.ID,
		Status: domain.VersionPublished, AuthorUserID: &actor.UserID,
		ChangeSummary: []string{reason}, Content: domain.FreezeContent(course, course.Sections),
		PublishedAt: now, CreatedAt: now,
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		current, err := repos.Courses().GetForUpdate(ctx, access.TenantID, courseID)
		if err != nil {
			return err
		}
		if current.Status == domain.CourseArchived {
			return apperror.New(apperror.CodeConflict, "archived courses cannot be published")
		}
		if current.DraftRevision != course.DraftRevision {
			return apperror.New(apperror.CodeConflict, "the draft changed while publishing; retry")
		}
		max, err := repos.Versions().MaxVersion(ctx, access.TenantID, courseID)
		if err != nil {
			return err
		}
		version.Version = max + 1
		if err := repos.Versions().Create(ctx, &version); err != nil {
			return err
		}
		if err := repos.Versions().SupersedeOthers(ctx, access.TenantID, courseID, version.ID); err != nil {
			return err
		}
		return repos.Courses().SetCurrentVersion(ctx, access.TenantID, courseID, version.ID, now)
	})
	if err != nil {
		return VersionView{}, err
	}
	return VersionView{Version: version, AuthorName: actor.DisplayName}, nil
}

// Archive retires a course while preserving its published versions.
func (s *Service) Archive(ctx context.Context, actor authn.Actor, access WorkspaceAccess, courseID uuid.UUID) error {
	if !domain.CanPublish(access.Role) {
		return apperror.New(apperror.CodeDenied, "archiving requires an instructor or organization administrator")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return err
	}
	return s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		return s.repos.For(exec).Courses().Archive(ctx, access.TenantID, courseID, s.now())
	})
}

// Versions returns the course and its version timeline.
func (s *Service) Versions(ctx context.Context, actor authn.Actor, access WorkspaceAccess, courseID uuid.UUID) (CourseView, []VersionView, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return CourseView{}, nil, err
	}
	var course CourseView
	var versions []VersionView
	var ownerID *uuid.UUID
	var authorIDs []*uuid.UUID
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		c, err := repos.Courses().Get(ctx, access.TenantID, courseID)
		if err != nil {
			return err
		}
		c.SectionCount, c.LessonCount = domain.CountContent(c.Sections)
		course = CourseView{Course: *c}
		ownerID = c.OwnerUserID
		list, err := repos.Versions().ListForCourse(ctx, access.TenantID, courseID)
		if err != nil {
			return err
		}
		for _, v := range list {
			versions = append(versions, VersionView{Version: v})
			authorIDs = append(authorIDs, v.AuthorUserID)
		}
		return nil
	})
	if err != nil {
		return CourseView{}, nil, err
	}
	// One batch lookup covers the owner and every version author.
	allIDs := append([]*uuid.UUID{ownerID}, authorIDs...)
	names := s.displayNames(ctx, access.TenantID, distinctIDs(allIDs...))
	if ownerID != nil {
		course.OwnerName = names[*ownerID]
	}
	for i := range versions {
		if versions[i].Version.AuthorUserID != nil {
			versions[i].AuthorName = names[*versions[i].Version.AuthorUserID]
		}
	}
	return course, versions, nil
}

// ---------------------------------------------------------------------------
// Offerings
// ---------------------------------------------------------------------------

// ListOfferings returns offerings with course titles and seat usage.
func (s *Service) ListOfferings(ctx context.Context, actor authn.Actor, access WorkspaceAccess, courseID *uuid.UUID) ([]OfferingView, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return nil, err
	}
	var out []OfferingView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		offerings, err := repos.Offerings().List(ctx, access.TenantID, courseID)
		if err != nil {
			return err
		}
		now := s.now()
		for _, o := range offerings {
			c, err := repos.Courses().Get(ctx, access.TenantID, o.CourseID)
			if err != nil {
				return err
			}
			enrolled, err := repos.Enrollments().CountByState(ctx, access.TenantID, o.ID, domain.EnrollmentEnrolled)
			if err != nil {
				return err
			}
			out = append(out, OfferingView{
				Offering: o, CourseTitle: c.Title, CourseObjective: c.Objective,
				CourseVisibility: string(c.Visibility), CoursePrerequisite: c.Prerequisite,
				Enrolled: enrolled, Status: domain.DerivedStatus(o, enrolled, now),
				SeatsLeft: domain.SeatsRemaining(o, enrolled),
			})
		}
		return nil
	})
	return out, err
}

// CreateOffering schedules a published course.
func (s *Service) CreateOffering(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in OfferingInput) (OfferingView, error) {
	if !domain.CanManageOfferings(access.Role) {
		return OfferingView{}, apperror.New(apperror.CodeDenied, "managing offerings requires an instructor or organization administrator")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return OfferingView{}, err
	}
	now := s.now()
	o := domain.Offering{
		ID: uuid.New(), TenantID: access.TenantID, CourseID: in.CourseID, BranchID: in.BranchID,
		Mode: in.Mode, Cohort: in.Cohort, StartAt: in.StartAt, EndAt: in.EndAt,
		Timezone: in.Timezone, Capacity: in.Capacity, EnrollmentPolicy: in.EnrollmentPolicy,
		Access: in.Access, AccessDuration: in.AccessDuration, CreatedAt: now, UpdatedAt: now,
	}
	if o.EnrollmentPolicy == "" {
		o.EnrollmentPolicy = domain.PolicyInvite
	}
	if o.Access == "" {
		o.Access = domain.AccessInvite
	}
	if err := domain.NormalizeOffering(&o); err != nil {
		return OfferingView{}, err
	}
	var courseTitle string
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		c, err := repos.Courses().Get(ctx, access.TenantID, in.CourseID)
		if err != nil {
			return err
		}
		if c.Status != domain.CoursePublished || c.CurrentVersionID == nil {
			return apperror.New(apperror.CodeConflict, "only a published course can be scheduled")
		}
		o.CourseVersionID = c.CurrentVersionID
		courseTitle = c.Title
		o.Status = initialOfferingStatus(o, now)
		return repos.Offerings().Create(ctx, &o)
	})
	if err != nil {
		return OfferingView{}, err
	}
	return OfferingView{Offering: o, CourseTitle: courseTitle, Status: domain.DerivedStatus(o, 0, now), SeatsLeft: domain.SeatsRemaining(o, 0)}, nil
}

// UpdateOffering edits an existing offering without changing its course.
func (s *Service) UpdateOffering(ctx context.Context, actor authn.Actor, access WorkspaceAccess, offeringID uuid.UUID, in OfferingInput) (OfferingView, error) {
	if !domain.CanManageOfferings(access.Role) {
		return OfferingView{}, apperror.New(apperror.CodeDenied, "managing offerings requires an instructor or organization administrator")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return OfferingView{}, err
	}
	now := s.now()
	var out OfferingView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		o, err := repos.Offerings().GetForUpdate(ctx, access.TenantID, offeringID)
		if err != nil {
			return err
		}
		if o.Status == domain.OfferingCanceled && in.Status != domain.OfferingCanceled && in.Status != "" {
			return apperror.New(apperror.CodeConflict, "a canceled offering cannot be reopened")
		}
		if in.CourseID != uuid.Nil && in.CourseID != o.CourseID {
			return apperror.New(apperror.CodeValidation, "the offering course cannot change")
		}
		o.Mode, o.Cohort, o.StartAt, o.EndAt = in.Mode, in.Cohort, in.StartAt, in.EndAt
		o.Timezone, o.Capacity = in.Timezone, in.Capacity
		o.EnrollmentPolicy, o.Access, o.AccessDuration = in.EnrollmentPolicy, in.Access, in.AccessDuration
		if in.Status != "" {
			switch in.Status {
			case domain.OfferingCanceled, domain.OfferingClosed, domain.OfferingDraft:
				o.Status = in.Status
			default:
				return apperror.New(apperror.CodeValidation, "invalid offering status change")
			}
		}
		o.UpdatedAt = now
		if err := domain.NormalizeOffering(o); err != nil {
			return err
		}
		if err := repos.Offerings().Update(ctx, o); err != nil {
			return err
		}
		c, err := repos.Courses().Get(ctx, access.TenantID, o.CourseID)
		if err != nil {
			return err
		}
		enrolled, err := repos.Enrollments().CountByState(ctx, access.TenantID, o.ID, domain.EnrollmentEnrolled)
		if err != nil {
			return err
		}
		out = OfferingView{Offering: *o, CourseTitle: c.Title, CourseObjective: c.Objective,
			CourseVisibility: string(c.Visibility), CoursePrerequisite: c.Prerequisite,
			Enrolled: enrolled, Status: domain.DerivedStatus(*o, enrolled, now),
			SeatsLeft: domain.SeatsRemaining(*o, enrolled)}
		return nil
	})
	return out, err
}

// Enrollments returns the roster for one offering.
func (s *Service) Enrollments(ctx context.Context, actor authn.Actor, access WorkspaceAccess, offeringID uuid.UUID) (OfferingView, []EnrollmentView, error) {
	if !domain.CanManageOfferings(access.Role) {
		return OfferingView{}, nil, apperror.New(apperror.CodeDenied, "viewing the roster requires an instructor or organization administrator")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return OfferingView{}, nil, err
	}
	var offering OfferingView
	var out []EnrollmentView
	var learnerIDs []*uuid.UUID
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		o, err := repos.Offerings().Get(ctx, access.TenantID, offeringID)
		if err != nil {
			return err
		}
		c, err := repos.Courses().Get(ctx, access.TenantID, o.CourseID)
		if err != nil {
			return err
		}
		enrolled, err := repos.Enrollments().CountByState(ctx, access.TenantID, o.ID, domain.EnrollmentEnrolled)
		if err != nil {
			return err
		}
		offering = OfferingView{Offering: *o, CourseTitle: c.Title, CourseObjective: c.Objective,
			CourseVisibility: string(c.Visibility), CoursePrerequisite: c.Prerequisite,
			Enrolled: enrolled, Status: domain.DerivedStatus(*o, enrolled, s.now()),
			SeatsLeft: domain.SeatsRemaining(*o, enrolled)}
		list, err := repos.Enrollments().ListForOffering(ctx, access.TenantID, offeringID)
		if err != nil {
			return err
		}
		out = make([]EnrollmentView, 0, len(list))
		for _, e := range list {
			out = append(out, EnrollmentView{Enrollment: e})
			learnerIDs = append(learnerIDs, e.LearnerUserID)
		}
		return nil
	})
	if err != nil {
		return OfferingView{}, nil, err
	}
	// One lookup for the whole roster replaces one transaction per learner.
	names := s.displayNames(ctx, access.TenantID, distinctIDs(learnerIDs...))
	for i := range out {
		if out[i].Enrollment.LearnerUserID != nil {
			out[i].LearnerName = names[*out[i].Enrollment.LearnerUserID]
		}
	}
	return offering, out, nil
}

// ApplyEnrollment performs invite, enroll, waitlist, withdraw or revoke.
func (s *Service) ApplyEnrollment(ctx context.Context, actor authn.Actor, access WorkspaceAccess, offeringID uuid.UUID, email string, action domain.EnrollmentAction, note string) (EnrollmentView, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return EnrollmentView{}, err
	}
	email, err := domain.NormalizeEmail(email)
	if err != nil {
		return EnrollmentView{}, err
	}
	manager := domain.CanManageOfferings(access.Role)
	self := strings.EqualFold(actor.Email, email)
	if !manager && !self {
		return EnrollmentView{}, apperror.New(apperror.CodeDenied, "you can only change your own enrollment")
	}
	if (action == domain.ActionInvite || action == domain.ActionRevoke) && !manager {
		return EnrollmentView{}, apperror.New(apperror.CodeDenied, "inviting or revoking learners requires course administration")
	}
	// The identity directory uses its own tenant transaction. Resolve it before
	// locking the offering so a one-connection pool cannot deadlock here.
	var userID *uuid.UUID
	if self {
		id := actor.UserID
		userID = &id
	} else {
		if s.users == nil {
			return EnrollmentView{}, apperror.New(apperror.CodeUnavailable, "the identity directory is not configured")
		}
		ref, lookupErr := s.users.LookupByEmail(ctx, access.TenantID, email)
		if lookupErr != nil {
			if e, ok := apperror.As(lookupErr); !ok || e.Code != apperror.CodeNotFound {
				return EnrollmentView{}, lookupErr
			}
		} else if ref != nil {
			id := ref.ID
			userID = &id
		}
	}
	now := s.now()
	var out EnrollmentView
	err = s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		// Serialize seat counts, transitions and waitlist positions for this offering.
		o, err := repos.Offerings().GetForUpdate(ctx, access.TenantID, offeringID)
		if err != nil {
			return err
		}
		enrolled, err := repos.Enrollments().CountByState(ctx, access.TenantID, offeringID, domain.EnrollmentEnrolled)
		if err != nil {
			return err
		}
		status := domain.DerivedStatus(*o, enrolled, now)
		existing, gerr := repos.Enrollments().GetByOfferingEmail(ctx, access.TenantID, offeringID, email)
		if gerr != nil {
			if e, ok := apperror.As(gerr); !ok || e.Code != apperror.CodeNotFound {
				return gerr
			}
		}
		if existing != nil && existing.LearnerUserID != nil && userID != nil && *existing.LearnerUserID != *userID {
			return apperror.New(apperror.CodeConflict, "enrollment belongs to a different account")
		}
		if action == domain.ActionEnroll {
			version, err := offeringVersion(ctx, repos, access.TenantID, o)
			if err != nil {
				return err
			}
			// The stored prerequisite is free text, not a verifiable graph. Do not
			// grant new access until the backend can evaluate it authoritatively.
			if strings.TrimSpace(version.Content.Prerequisite) != "" {
				return apperror.New(apperror.CodeUnavailable, "prerequisite verification is unavailable for this offering")
			}
		}
		if action == domain.ActionEnroll && o.Access == domain.AccessPaid {
			// Paid eligibility is an interface only until WP07 checkout exists.
			return apperror.New(apperror.CodeUnavailable, "paid enrollment needs checkout, which is not available yet")
		}
		if !manager && (action == domain.ActionEnroll || action == domain.ActionWaitlist) {
			elig := domain.EvaluateEnrollment(*o, status, enrolled, now)
			if elig.RequiresPayment {
				return apperror.New(apperror.CodeUnavailable, elig.Reason)
			}
			if action == domain.ActionEnroll && !elig.CanEnroll {
				return apperror.New(apperror.CodeConflict, elig.Reason)
			}
			if o.Access != domain.AccessOpen || o.EnrollmentPolicy != domain.PolicyOpen {
				return apperror.New(apperror.CodeDenied, "this offering is invitation only")
			}
		}
		state, terr := domain.ApplyEnrollmentTransition(enrollmentState(existing), action)
		if terr != nil {
			return terr
		}
		if action == domain.ActionEnroll {
			if o.Capacity > 0 && enrolled >= o.Capacity {
				return apperror.New(apperror.CodeConflict, "the offering is full; use the waitlist")
			}
		}
		if existing == nil {
			e := domain.Enrollment{
				ID: uuid.New(), TenantID: access.TenantID, OfferingID: offeringID,
				LearnerUserID: userID, LearnerEmail: email, State: state, Note: strings.TrimSpace(note),
				CreatedAt: now, UpdatedAt: now,
			}
			if action == domain.ActionInvite {
				e.InvitedAt = &now
			}
			if state == domain.EnrollmentEnrolled {
				e.EnrolledAt = &now
			}
			if state == domain.EnrollmentWaitlisted {
				maxPos, err := repos.Enrollments().MaxWaitlistPosition(ctx, access.TenantID, offeringID)
				if err != nil {
					return err
				}
				pos := domain.NextWaitlistPosition(maxPos)
				e.WaitlistPosition = &pos
			}
			if err := repos.Enrollments().Create(ctx, &e); err != nil {
				return err
			}
			existing = &e
		} else {
			existing.State = state
			if userID != nil {
				existing.LearnerUserID = userID
			}
			existing.UpdatedAt = now
			if note != "" {
				existing.Note = strings.TrimSpace(note)
			}
			if action == domain.ActionInvite {
				existing.InvitedAt = &now
			}
			if state == domain.EnrollmentEnrolled {
				existing.EnrolledAt = &now
				existing.WaitlistPosition = nil
				existing.EndedAt = nil
			}
			if state == domain.EnrollmentWaitlisted && existing.WaitlistPosition == nil {
				maxPos, err := repos.Enrollments().MaxWaitlistPosition(ctx, access.TenantID, offeringID)
				if err != nil {
					return err
				}
				pos := domain.NextWaitlistPosition(maxPos)
				existing.WaitlistPosition = &pos
			}
			if state == domain.EnrollmentWithdrawn || state == domain.EnrollmentRevoked || state == domain.EnrollmentExpired {
				existing.EndedAt = &now
			}
			if err := repos.Enrollments().Update(ctx, existing); err != nil {
				return err
			}
		}
		out = EnrollmentView{Enrollment: *existing}
		return nil
	})
	if err != nil {
		return EnrollmentView{}, err
	}
	if out.Enrollment.LearnerUserID != nil {
		out.LearnerName = s.displayNames(ctx, access.TenantID, distinctIDs(out.Enrollment.LearnerUserID))[*out.Enrollment.LearnerUserID]
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Learner
// ---------------------------------------------------------------------------

// CourseTitles resolves course titles for read models in dependent modules.
// It is a narrow cross-module read: only titles, only in the verified tenant.
func (s *Service) CourseTitles(ctx context.Context, actor authn.Actor, access WorkspaceAccess, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		for _, id := range ids {
			if id == uuid.Nil {
				continue
			}
			c, err := repos.Courses().Get(ctx, access.TenantID, id)
			if err != nil {
				if typed, ok := apperror.As(err); ok && typed.Code == apperror.CodeNotFound {
					continue
				}
				return err
			}
			out[id] = c.Title
		}
		return nil
	})
	return out, err
}

// ActiveEnrollmentForCourse answers whether the calling learner has an active
// enrolled seat in any offering of the course. Assessment uses it as a
// read-only cross-module gate before starting an attempt; it never exposes
// another learner's enrollment.
func (s *Service) ActiveEnrollmentForCourse(ctx context.Context, actor authn.Actor, access WorkspaceAccess, learnerUserID, courseID uuid.UUID) (uuid.UUID, bool, error) {
	if learnerUserID != actor.UserID {
		return uuid.Nil, false, apperror.New(apperror.CodeDenied, "enrollment can only be checked for your own account")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return uuid.Nil, false, err
	}
	var offeringID uuid.UUID
	var ok bool
	now := s.now()
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		enrollments, err := repos.Enrollments().ListForLearner(ctx, access.TenantID, learnerUserID)
		if err != nil {
			return err
		}
		for _, e := range enrollments {
			if e.State != domain.EnrollmentEnrolled {
				continue
			}
			offering, err := repos.Offerings().Get(ctx, access.TenantID, e.OfferingID)
			if err != nil {
				return err
			}
			if offering.CourseID != courseID {
				continue
			}
			enrolled, err := repos.Enrollments().CountByState(ctx, access.TenantID, offering.ID, domain.EnrollmentEnrolled)
			if err != nil {
				return err
			}
			status := domain.DerivedStatus(*offering, enrolled, now)
			if status == domain.OfferingClosed || status == domain.OfferingCanceled {
				continue
			}
			offeringID = offering.ID
			ok = true
			return nil
		}
		return nil
	})
	if err != nil {
		return uuid.Nil, false, err
	}
	return offeringID, ok, nil
}

// CheckActiveOfferingInTx verifies a learner's seat while holding the offering
// lock used by enrollment transitions. The caller supplies its tenant-scoped
// transaction after resolving membership and entitlement; no nested pool is opened.
func (s *Service) CheckActiveOfferingInTx(ctx context.Context, exec db.Executor, actor authn.Actor, tenantID, offeringID, courseID uuid.UUID) error {
	return s.checkActiveOfferingInTx(ctx, exec, actor, tenantID, offeringID, courseID, nil)
}

// CheckOfferingEnrollmentInTx also verifies access to the offering and its course's branch scopes.
func (s *Service) CheckOfferingEnrollmentInTx(
	ctx context.Context, exec db.Executor, actor authn.Actor, tenantID, offeringID uuid.UUID,
	canAccessBranch func(*uuid.UUID) bool,
) error {
	if canAccessBranch == nil {
		return apperror.New(apperror.CodeDenied, "offering branch access is required")
	}
	return s.checkActiveOfferingInTx(ctx, exec, actor, tenantID, offeringID, uuid.Nil, canAccessBranch)
}

func (s *Service) checkActiveOfferingInTx(
	ctx context.Context, exec db.Executor, actor authn.Actor, tenantID, offeringID, courseID uuid.UUID,
	canAccessBranch func(*uuid.UUID) bool,
) error {
	if actor.UserID == uuid.Nil || tenantID == uuid.Nil || offeringID == uuid.Nil {
		return apperror.New(apperror.CodeDenied, "an active enrollment is required")
	}
	repos := s.repos.For(exec)
	offering, err := repos.Offerings().GetForUpdate(ctx, tenantID, offeringID)
	if err != nil {
		return err
	}
	if canAccessBranch != nil {
		course, err := repos.Courses().Get(ctx, tenantID, offering.CourseID)
		if err != nil {
			return err
		}
		if !canAccessBranch(offering.BranchID) || !canAccessBranch(course.BranchID) {
			return apperror.New(apperror.CodeDenied, "branch access denied for this offering")
		}
	}
	if courseID != uuid.Nil && offering.CourseID != courseID {
		return apperror.New(apperror.CodeDenied, "offering does not match the course")
	}
	if _, err := offeringVersion(ctx, repos, tenantID, offering); err != nil {
		return err
	}
	enrollment, err := repos.Enrollments().GetByOfferingLearner(ctx, tenantID, offeringID, actor.UserID)
	if err != nil {
		if e, ok := apperror.As(err); ok && e.Code == apperror.CodeNotFound {
			return apperror.New(apperror.CodeDenied, "an active enrollment is required")
		}
		return err
	}
	if enrollment.State != domain.EnrollmentEnrolled {
		return apperror.New(apperror.CodeDenied, "an active enrollment is required")
	}
	count, err := repos.Enrollments().CountByState(ctx, tenantID, offeringID, domain.EnrollmentEnrolled)
	if err != nil {
		return err
	}
	status := domain.DerivedStatus(*offering, count, s.now())
	if status == domain.OfferingClosed || status == domain.OfferingCanceled {
		return apperror.New(apperror.CodeDenied, "the offering is not active")
	}
	return nil
}

// CourseByTitle resolves an exact course title inside the verified tenant. It
// exists for cross-module scheduling surfaces that let staff name a course;
// ambiguity is rejected rather than guessed.
func (s *Service) CourseByTitle(ctx context.Context, actor authn.Actor, access WorkspaceAccess, title string) (uuid.UUID, string, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return uuid.Nil, "", apperror.New(apperror.CodeValidation, "a course title is required")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return uuid.Nil, "", err
	}
	var id uuid.UUID
	var canonical string
	matches := 0
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		courses, err := s.repos.For(exec).Courses().List(ctx, access.TenantID, nil)
		if err != nil {
			return err
		}
		for _, c := range courses {
			if strings.EqualFold(strings.TrimSpace(c.Title), title) {
				matches++
				id = c.ID
				canonical = c.Title
			}
		}
		return nil
	})
	if err != nil {
		return uuid.Nil, "", err
	}
	switch matches {
	case 0:
		return uuid.Nil, "", apperror.New(apperror.CodeValidation, "no course matches that title")
	case 1:
		return id, canonical, nil
	default:
		return uuid.Nil, "", apperror.New(apperror.CodeValidation, "more than one course uses that title; rename or select a unique title")
	}
}

// MyLearning returns the learner's enrollments plus open discovery offerings.
func offeringVersion(ctx context.Context, repos Repos, tenantID uuid.UUID, offering *domain.Offering) (*domain.Version, error) {
	if offering.CourseVersionID == nil {
		return nil, apperror.New(apperror.CodeConflict, "offering version requires reconciliation")
	}
	version, err := repos.Versions().Get(ctx, tenantID, *offering.CourseVersionID)
	if err != nil {
		return nil, err
	}
	if version.CourseID != offering.CourseID || version.TenantID != tenantID {
		return nil, apperror.New(apperror.CodeConflict, "offering version does not match its course")
	}
	return version, nil
}

func (s *Service) MyLearning(ctx context.Context, actor authn.Actor, access WorkspaceAccess) (MyLearningView, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return MyLearningView{}, err
	}
	var out MyLearningView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		enrollments, err := repos.Enrollments().ListForLearner(ctx, access.TenantID, actor.UserID)
		if err != nil {
			return err
		}
		now := s.now()
		enrolledOfferingIDs := map[uuid.UUID]bool{}
		for _, e := range enrollments {
			offering, err := repos.Offerings().Get(ctx, access.TenantID, e.OfferingID)
			if err != nil {
				return err
			}
			version, err := offeringVersion(ctx, repos, access.TenantID, offering)
			if err != nil {
				return err
			}
			enrolled, err := repos.Enrollments().CountByState(ctx, access.TenantID, offering.ID, domain.EnrollmentEnrolled)
			if err != nil {
				return err
			}
			enrolledOfferingIDs[offering.ID] = true
			summary := domain.ProgressSummary{}
			if e.State == domain.EnrollmentEnrolled {
				progress, err := repos.Progress().ListForEnrollment(ctx, access.TenantID, e.ID)
				if err != nil {
					return err
				}
				completed := map[uuid.UUID]bool{}
				for _, p := range progress {
					if p.State == "completed" {
						completed[p.LessonID] = true
					}
				}
				summary = progressFor(version.Content, completed)
			}
			out.Enrollments = append(out.Enrollments, EnrollmentView{
				Enrollment: e, LearnerName: actor.DisplayName, Progress: summary,
			})
			out.Offerings = append(out.Offerings, OfferingView{
				Offering: *offering, CourseTitle: version.Content.Title, CourseObjective: version.Content.Objective,
				CourseVisibility: string(version.Content.Visibility), CoursePrerequisite: version.Content.Prerequisite,
				Enrolled: enrolled, Status: domain.DerivedStatus(*offering, enrolled, now),
				SeatsLeft: domain.SeatsRemaining(*offering, enrolled),
			})
		}
		all, err := repos.Offerings().List(ctx, access.TenantID, nil)
		if err != nil {
			return err
		}
		for _, o := range all {
			if enrolledOfferingIDs[o.ID] && o.Access == domain.AccessOpen {
				continue
			}
			if o.Access != domain.AccessOpen {
				continue
			}
			enrolled, err := repos.Enrollments().CountByState(ctx, access.TenantID, o.ID, domain.EnrollmentEnrolled)
			if err != nil {
				return err
			}
			status := domain.DerivedStatus(o, enrolled, now)
			if status != domain.OfferingActive && status != domain.OfferingScheduled && status != domain.OfferingFull {
				continue
			}
			course, err := repos.Courses().Get(ctx, access.TenantID, o.CourseID)
			if err != nil {
				return err
			}
			if course.Status != domain.CoursePublished {
				continue
			}
			version, err := offeringVersion(ctx, repos, access.TenantID, &o)
			if err != nil {
				return err
			}
			if version.Content.Visibility == domain.VisibilityPrivate {
				continue
			}
			out.Discovery = append(out.Discovery, OfferingView{
				Offering: o, CourseTitle: version.Content.Title, CourseObjective: version.Content.Objective,
				CourseVisibility: string(version.Content.Visibility), CoursePrerequisite: version.Content.Prerequisite,
				Enrolled: enrolled, Status: status,
				SeatsLeft: domain.SeatsRemaining(o, enrolled),
			})
		}
		return nil
	})
	return out, err
}

// Player returns one lesson with its outline, resolved media and progress.
func (s *Service) Player(ctx context.Context, actor authn.Actor, access WorkspaceAccess, offeringID uuid.UUID, lessonID *uuid.UUID) (PlayerView, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return PlayerView{}, err
	}
	var out PlayerView
	var ownerID *uuid.UUID
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		offering, err := repos.Offerings().Get(ctx, access.TenantID, offeringID)
		if err != nil {
			return err
		}
		if offering.Status == domain.OfferingCanceled {
			return apperror.New(apperror.CodeConflict, "this offering was canceled")
		}
		enrollment, err := repos.Enrollments().GetByOfferingLearner(ctx, access.TenantID, offeringID, actor.UserID)
		if err != nil {
			if e, ok := apperror.As(err); ok && e.Code == apperror.CodeNotFound {
				return apperror.New(apperror.CodeNotFound, "you are not enrolled in this offering")
			}
			return err
		}
		if enrollment.State != domain.EnrollmentEnrolled {
			return apperror.New(apperror.CodeDenied, "the enrollment is not active")
		}
		course, err := repos.Courses().Get(ctx, access.TenantID, offering.CourseID)
		if err != nil {
			return err
		}
		ownerID = course.OwnerUserID
		version, err := offeringVersion(ctx, repos, access.TenantID, offering)
		if err != nil {
			return err
		}
		course.Title, course.Objective = version.Content.Title, version.Content.Objective
		progress, err := repos.Progress().ListForEnrollment(ctx, access.TenantID, enrollment.ID)
		if err != nil {
			return err
		}
		completed := map[uuid.UUID]bool{}
		for _, p := range progress {
			if p.State == "completed" {
				completed[p.LessonID] = true
			}
		}
		out = PlayerView{Offering: *offering, Course: *course, Version: *version}
		out.Outline = outlineFor(version.Content, completed)
		out.Progress = progressFor(version.Content, completed)
		target := lessonID
		if target == nil {
			first := firstIncomplete(version.Content, completed)
			target = &first
		}
		section, lesson := findLesson(version.Content, *target)
		if lesson == nil {
			return apperror.New(apperror.CodeNotFound, "the lesson is not part of the published version")
		}
		out.Section, out.Lesson = section, lesson
		statuses := map[uuid.UUID]MediaStatus{}
		if s.media != nil {
			var ids []uuid.UUID
			for _, b := range lesson.Blocks {
				if b.MediaAssetID != nil {
					ids = append(ids, *b.MediaAssetID)
				}
			}
			if len(ids) > 0 {
				statuses, err = s.media.Statuses(ctx, actor.UserID, access.TenantID, ids)
				if err != nil {
					return err
				}
			}
		}
		for _, b := range lesson.Blocks {
			pb := PlayerBlock{Block: b}
			if b.MediaAssetID != nil {
				if st, ok := statuses[*b.MediaAssetID]; ok {
					pb.SourceStatus = st.State
				} else {
					pb.SourceStatus = "missing"
				}
			}
			out.Blocks = append(out.Blocks, pb)
		}
		return nil
	})
	if err != nil {
		return PlayerView{}, err
	}
	if ownerID != nil {
		out.OwnerName = s.displayNames(ctx, access.TenantID, distinctIDs(ownerID))[*ownerID]
	}
	return out, nil
}

// SaveProgress records lesson progress and returns the recomputed summary.
func (s *Service) SaveProgress(ctx context.Context, actor authn.Actor, access WorkspaceAccess, offeringID, lessonID uuid.UUID, seconds int, complete bool, bookmarked *bool) (domain.ProgressSummary, error) {
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return domain.ProgressSummary{}, err
	}
	if seconds < 0 {
		seconds = 0
	}
	if seconds > 24*3600 {
		seconds = 24 * 3600
	}
	var summary domain.ProgressSummary
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		offering, err := repos.Offerings().GetForUpdate(ctx, access.TenantID, offeringID)
		if err != nil {
			return err
		}
		if offering.Status == domain.OfferingCanceled {
			return apperror.New(apperror.CodeConflict, "this offering was canceled")
		}
		enrollment, err := repos.Enrollments().GetByOfferingLearner(ctx, access.TenantID, offeringID, actor.UserID)
		if err != nil {
			if e, ok := apperror.As(err); ok && e.Code == apperror.CodeNotFound {
				return apperror.New(apperror.CodeNotFound, "you are not enrolled in this offering")
			}
			return err
		}
		if enrollment.State != domain.EnrollmentEnrolled {
			return apperror.New(apperror.CodeDenied, "the enrollment is not active")
		}
		version, err := offeringVersion(ctx, repos, access.TenantID, offering)
		if err != nil {
			return err
		}
		_, lesson := findLesson(version.Content, lessonID)
		if lesson == nil {
			return apperror.New(apperror.CodeNotFound, "the lesson is not part of the published version")
		}
		if complete && !domain.CanSelfCompleteLesson(*lesson) {
			return apperror.New(apperror.CodeDenied, "lesson completion requires verified activity")
		}
		now := s.now()
		record, err := repos.Progress().Get(ctx, access.TenantID, enrollment.ID, lessonID)
		if err != nil {
			if e, ok := apperror.As(err); !ok || e.Code != apperror.CodeNotFound {
				return err
			}
			record = &domain.ProgressRecord{
				ID: uuid.New(), TenantID: access.TenantID, EnrollmentID: enrollment.ID,
				LessonID: lessonID, State: "in_progress",
			}
		}
		if seconds > record.Seconds {
			record.Seconds = seconds
		}
		if bookmarked != nil {
			record.Bookmarked = *bookmarked
		}
		if complete && record.State != "completed" {
			record.State = "completed"
			record.CompletedAt = &now
		}
		record.LastViewedAt = now
		record.UpdatedAt = now
		if err := repos.Progress().Upsert(ctx, record); err != nil {
			return err
		}
		all, err := repos.Progress().ListForEnrollment(ctx, access.TenantID, enrollment.ID)
		if err != nil {
			return err
		}
		done := map[uuid.UUID]bool{}
		for _, p := range all {
			if p.State == "completed" {
				done[p.LessonID] = true
			}
		}
		summary = progressFor(version.Content, done)
		return nil
	})
	return summary, err
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

// displayNames resolves many display names in one round trip. Callers must use
// it after their own transaction has committed: the directory opens its own
// tenant-scoped transaction, and calling it while a transaction is open makes
// the request hold one pool connection while waiting for a second one.
// Missing or unresolvable ids map to the empty string, matching displayName.
func (s *Service) displayNames(ctx context.Context, tenantID uuid.UUID, ids []uuid.UUID) map[uuid.UUID]string {
	out := make(map[uuid.UUID]string, len(ids))
	if s.users == nil || len(ids) == 0 {
		return out
	}
	refs, err := s.users.LookupByIDs(ctx, tenantID, ids)
	if err != nil {
		return out
	}
	for id, ref := range refs {
		out[id] = ref.DisplayName
	}
	return out
}

// distinctIDs returns the non-nil, non-zero ids in first-seen order, so a batch
// lookup never repeats a parameter or sends uuid.Nil.
func distinctIDs(ids ...*uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]struct{}, len(ids))
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if id == nil || *id == uuid.Nil {
			continue
		}
		if _, dup := seen[*id]; dup {
			continue
		}
		seen[*id] = struct{}{}
		out = append(out, *id)
	}
	return out
}

func (s *Service) buildSections(in []SectionInput) []domain.Section {
	sections := make([]domain.Section, 0, len(in))
	for si, sIn := range in {
		id := sIn.ID
		if id == uuid.Nil {
			id = uuid.New()
		}
		sec := domain.Section{ID: id, Position: si, Title: sIn.Title}
		for li, lIn := range sIn.Lessons {
			lid := lIn.ID
			if lid == uuid.Nil {
				lid = uuid.New()
			}
			lesson := domain.Lesson{
				ID: lid, SectionID: id, Position: li, Title: lIn.Title, Kind: lIn.Kind,
				Required: lIn.Required, DurationSeconds: lIn.DurationSeconds, Note: lIn.Note,
			}
			for bi, bIn := range lIn.Blocks {
				bid := bIn.ID
				if bid == uuid.Nil {
					bid = uuid.New()
				}
				lesson.Blocks = append(lesson.Blocks, domain.Block{
					ID: bid, LessonID: lid, Position: bi, Kind: bIn.Kind, Title: bIn.Title,
					Body: bIn.Body, Alt: bIn.Alt, Captions: bIn.Captions,
					MediaAssetID: bIn.MediaAssetID, EmbedURL: bIn.EmbedURL,
					Required: bIn.Required, Note: bIn.Note,
				})
			}
			sec.Lessons = append(sec.Lessons, lesson)
		}
		sections = append(sections, sec)
	}
	return sections
}

func initialOfferingStatus(o domain.Offering, now time.Time) domain.OfferingStatus {
	if o.StartAt != nil && now.Before(*o.StartAt) {
		return domain.OfferingScheduled
	}
	if o.EndAt != nil && now.After(*o.EndAt) {
		return domain.OfferingClosed
	}
	return domain.OfferingActive
}

func enrollmentState(e *domain.Enrollment) domain.EnrollmentState {
	if e == nil {
		return ""
	}
	return e.State
}

func outlineFor(content domain.VersionContent, completed map[uuid.UUID]bool) []OutlineItem {
	var out []OutlineItem
	for _, s := range content.Sections {
		for _, l := range s.Lessons {
			out = append(out, OutlineItem{
				ID: l.ID, Title: l.Title, Kind: l.Kind, Required: l.Required,
				DurationSeconds: l.DurationSeconds, Blocks: len(l.Blocks), Completed: completed[l.ID],
			})
		}
	}
	return out
}

func progressFor(content domain.VersionContent, completed map[uuid.UUID]bool) domain.ProgressSummary {
	required, done := 0, 0
	for _, s := range content.Sections {
		for _, l := range s.Lessons {
			if !l.Required {
				continue
			}
			required++
			if completed[l.ID] {
				done++
			}
		}
	}
	return domain.ProgressMath(required, done)
}

func firstIncomplete(content domain.VersionContent, completed map[uuid.UUID]bool) uuid.UUID {
	for _, s := range content.Sections {
		for _, l := range s.Lessons {
			if l.Required && !completed[l.ID] {
				return l.ID
			}
		}
	}
	for _, s := range content.Sections {
		for _, l := range s.Lessons {
			return l.ID
		}
	}
	return uuid.Nil
}

func findLesson(content domain.VersionContent, id uuid.UUID) (string, *domain.VersionLesson) {
	for _, s := range content.Sections {
		for i := range s.Lessons {
			if s.Lessons[i].ID == id {
				return s.Title, &s.Lessons[i]
			}
		}
	}
	return "", nil
}

// preflight verifies media readiness and embed allowlisting before freezing
// content into an immutable version.
func (s *Service) preflight(ctx context.Context, actor authn.Actor, access WorkspaceAccess, sections []domain.Section) error {
	if s.media == nil {
		return nil
	}
	ids := map[uuid.UUID]bool{}
	var hosts []string
	for _, sec := range sections {
		for _, l := range sec.Lessons {
			for _, b := range l.Blocks {
				if b.MediaAssetID != nil {
					ids[*b.MediaAssetID] = true
				}
				if b.Kind == domain.BlockEmbed {
					if u, err := url.Parse(b.EmbedURL); err == nil && u.Hostname() != "" {
						hosts = append(hosts, u.Hostname())
					}
				}
			}
		}
	}
	if len(ids) > 0 {
		list := make([]uuid.UUID, 0, len(ids))
		for id := range ids {
			list = append(list, id)
		}
		statuses, err := s.media.Statuses(ctx, actor.UserID, access.TenantID, list)
		if err != nil {
			return err
		}
		for id := range ids {
			st, ok := statuses[id]
			if !ok {
				return apperror.New(apperror.CodeValidation, "a lesson references media that is not in the library")
			}
			if st.State != "ready" {
				return apperror.New(apperror.CodeValidation, "a lesson references media that is not ready")
			}
		}
	}
	sort.Strings(hosts)
	for _, host := range hosts {
		ok, err := s.media.EmbedAllowed(ctx, actor.UserID, access.TenantID, host)
		if err != nil {
			return err
		}
		if !ok {
			return apperror.New(apperror.CodeValidation, "an embed host is not allowlisted: "+host)
		}
	}
	return nil
}
