package application

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/assessment/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// Service implements the WP05 evaluation use cases. Business rules live here
// and in the domain package; handlers only decode input and map results.
type Service struct {
	repos      RepoFactory
	tx         Transactor
	clock      Clock
	users      UserDirectory
	courses    CourseDirectory
	enrollment EnrollmentGate
	gate       ModuleGate
}

// NewService wires the assessment service.
func NewService(repos RepoFactory, tx Transactor, clock Clock, users UserDirectory, courses CourseDirectory, enrollment EnrollmentGate, gate ModuleGate) *Service {
	return &Service{repos: repos, tx: tx, clock: clock, users: users, courses: courses, enrollment: enrollment, gate: gate}
}

// CourseDirectory resolves course titles for read models without reading the
// content module's tables.
type CourseDirectory interface {
	CourseTitles(ctx context.Context, actor authn.Actor, access WorkspaceAccess, ids []uuid.UUID) (map[uuid.UUID]string, error)
	CourseByTitle(ctx context.Context, actor authn.Actor, access WorkspaceAccess, title string) (uuid.UUID, string, error)
}

// EnrollmentGate checks that a learner holds an active seat in the course.
type EnrollmentGate interface {
	ActiveCourseOffering(ctx context.Context, actor authn.Actor, access WorkspaceAccess, learnerUserID, courseID uuid.UUID) (uuid.UUID, bool, error)
	CheckActiveOfferingInTx(ctx context.Context, exec db.Executor, actor authn.Actor, access WorkspaceAccess, offeringID, courseID uuid.UUID) error
}

// ensureLearning enforces the entitlement step before any evaluation action.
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

func (s *Service) displayName(ctx context.Context, tenantID, id uuid.UUID) string {
	if s.users == nil {
		return ""
	}
	ref, err := s.users.LookupByID(ctx, tenantID, id)
	if err != nil || ref == nil {
		return ""
	}
	if ref.DisplayName != "" {
		return ref.DisplayName
	}
	return ref.Email
}

func (s *Service) courseTitles(ctx context.Context, actor authn.Actor, access WorkspaceAccess, ids []uuid.UUID) map[uuid.UUID]string {
	if s.courses == nil || len(ids) == 0 {
		return map[uuid.UUID]string{}
	}
	out, err := s.courses.CourseTitles(ctx, actor, access, ids)
	if err != nil {
		return map[uuid.UUID]string{}
	}
	return out
}

func uniqueIDs(ids []uuid.UUID) []uuid.UUID {
	seen := map[uuid.UUID]bool{}
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if id == uuid.Nil || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// ---------------------------------------------------------------------------
// Inputs and views
// ---------------------------------------------------------------------------

// QuestionInput is one bank entry payload.
type QuestionInput struct {
	BranchID          *uuid.UUID
	CourseID          *uuid.UUID
	Kind              domain.QuestionKind
	Prompt            string
	Options           []domain.QuestionOption
	CorrectOptions    []string
	AcceptableAnswers []string
	Points            int
	Subject           string
	Difficulty        string
	Status            domain.QuestionStatus
	Explanation       string
}

// PoolInput is a pool create payload.
type PoolInput struct {
	BranchID    *uuid.UUID
	CourseID    *uuid.UUID
	Title       string
	Description string
	QuestionIDs []uuid.UUID
}

// AssessmentInput is the editable assessment rule set.
type AssessmentInput struct {
	BranchID         *uuid.UUID
	CourseID         uuid.UUID
	PoolID           *uuid.UUID
	Title            string
	AttemptsAllowed  int
	TimeLimitMinutes int
	QuestionCount    int
	Randomize        bool
	PassScore        int
	Release          domain.ResultRelease
	AllowedResources []string
	AIRestriction    string
}

// AssignmentInput is the editable assignment payload.
type AssignmentInput struct {
	BranchID     *uuid.UUID
	CourseID     uuid.UUID
	Title        string
	Instructions string
	Status       domain.AssignmentStatus
	DueAt        *time.Time
	Timezone     string
	LatePolicy   string
	FeedbackMode string
	Rubric       []domain.RubricRow
}

// QuestionView is one bank row.
type QuestionView struct {
	Question domain.Question
	PoolIDs  []uuid.UUID
}

// PoolView includes the approved-question count for assessment rules.
type PoolView struct {
	Pool          domain.Pool
	ApprovedCount int
}

// QuestionBankView is the authoring bank payload.
type QuestionBankView struct {
	Questions []QuestionView
	Pools     []PoolView
}

// AssessmentView adds course metadata for list screens.
type AssessmentView struct {
	Assessment    domain.Assessment
	CourseTitle   string
	PoolSize      int
	ApprovedCount int
	Questions     []domain.Question
}

// AssignmentView adds roster counts for the assignment screen.
type AssignmentView struct {
	Assignment  domain.Assignment
	CourseTitle string
	Submitted   int
	Graded      int
}

// ---------------------------------------------------------------------------
// Question bank and pools
// ---------------------------------------------------------------------------

// ListQuestionBank returns questions and pools in the tenant.
func (s *Service) ListQuestionBank(ctx context.Context, actor authn.Actor, access WorkspaceAccess, courseID *uuid.UUID) (QuestionBankView, error) {
	if !domain.CanAuthor(access.Role) {
		return QuestionBankView{}, apperror.New(apperror.CodeDenied, "the question bank requires an authoring role")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return QuestionBankView{}, err
	}
	var out QuestionBankView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		questions, err := repos.Questions().List(ctx, access.TenantID, courseID)
		if err != nil {
			return err
		}
		ids := make([]uuid.UUID, 0, len(questions))
		for _, q := range questions {
			ids = append(ids, q.ID)
		}
		membership, err := repos.Questions().PoolsForQuestions(ctx, access.TenantID, ids)
		if err != nil {
			return err
		}
		out.Questions = make([]QuestionView, 0, len(questions))
		for _, q := range questions {
			out.Questions = append(out.Questions, QuestionView{Question: q, PoolIDs: membership[q.ID]})
		}
		pools, err := repos.Pools().List(ctx, access.TenantID, courseID)
		if err != nil {
			return err
		}
		out.Pools = make([]PoolView, 0, len(pools))
		for _, p := range pools {
			poolQuestions, err := repos.Questions().ListByPool(ctx, access.TenantID, p.ID)
			if err != nil {
				return err
			}
			out.Pools = append(out.Pools, PoolView{Pool: p, ApprovedCount: len(domain.ApprovedQuestions(poolQuestions))})
		}
		return nil
	})
	return out, err
}

// CreateQuestion adds a bank question.
func (s *Service) CreateQuestion(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in QuestionInput) (QuestionView, error) {
	if !domain.CanAuthor(access.Role) {
		return QuestionView{}, apperror.New(apperror.CodeDenied, "adding questions requires an authoring role")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return QuestionView{}, err
	}
	now := s.now()
	q := domain.Question{
		ID: uuid.New(), TenantID: access.TenantID, BranchID: in.BranchID, CourseID: in.CourseID,
		Kind: in.Kind, Prompt: in.Prompt, Options: in.Options, CorrectOptions: in.CorrectOptions,
		AcceptableAnswers: in.AcceptableAnswers, Points: in.Points, Subject: in.Subject,
		Difficulty: in.Difficulty, Status: in.Status, Explanation: in.Explanation,
		CreatedBy: &actor.UserID, CreatedAt: now, UpdatedAt: now,
	}
	if err := domain.NormalizeQuestion(&q); err != nil {
		return QuestionView{}, err
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		return s.repos.For(exec).Questions().Create(ctx, &q)
	})
	if err != nil {
		return QuestionView{}, err
	}
	return QuestionView{Question: q}, nil
}

// UpdateQuestion edits a bank question.
func (s *Service) UpdateQuestion(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID, in QuestionInput) (QuestionView, error) {
	if !domain.CanAuthor(access.Role) {
		return QuestionView{}, apperror.New(apperror.CodeDenied, "editing questions requires an authoring role")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return QuestionView{}, err
	}
	var out domain.Question
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		current, err := repos.Questions().Get(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		current.BranchID = in.BranchID
		current.CourseID = in.CourseID
		current.Kind = in.Kind
		current.Prompt = in.Prompt
		current.Options = in.Options
		current.CorrectOptions = in.CorrectOptions
		current.AcceptableAnswers = in.AcceptableAnswers
		current.Points = in.Points
		current.Subject = in.Subject
		current.Difficulty = in.Difficulty
		current.Status = in.Status
		current.Explanation = in.Explanation
		current.UpdatedAt = s.now()
		if err := domain.NormalizeQuestion(current); err != nil {
			return err
		}
		if err := repos.Questions().Update(ctx, current); err != nil {
			return err
		}
		out = *current
		return nil
	})
	if err != nil {
		return QuestionView{}, err
	}
	return QuestionView{Question: out}, nil
}

// ListPools returns pools with approved counts.
func (s *Service) ListPools(ctx context.Context, actor authn.Actor, access WorkspaceAccess, courseID *uuid.UUID) ([]PoolView, error) {
	if !domain.CanAuthor(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "the question bank requires an authoring role")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return nil, err
	}
	var out []PoolView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		pools, err := repos.Pools().List(ctx, access.TenantID, courseID)
		if err != nil {
			return err
		}
		out = make([]PoolView, 0, len(pools))
		for _, p := range pools {
			questions, err := repos.Questions().ListByPool(ctx, access.TenantID, p.ID)
			if err != nil {
				return err
			}
			out = append(out, PoolView{Pool: p, ApprovedCount: len(domain.ApprovedQuestions(questions))})
		}
		return nil
	})
	return out, err
}

// CreatePool creates a pool from existing bank questions.
func (s *Service) CreatePool(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in PoolInput) (PoolView, error) {
	if !domain.CanAuthor(access.Role) {
		return PoolView{}, apperror.New(apperror.CodeDenied, "creating pools requires an authoring role")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return PoolView{}, err
	}
	now := s.now()
	p := domain.Pool{
		ID: uuid.New(), TenantID: access.TenantID, BranchID: in.BranchID, CourseID: in.CourseID,
		Title: in.Title, Description: in.Description, CreatedBy: &actor.UserID,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := domain.NormalizePool(&p); err != nil {
		return PoolView{}, err
	}
	ids := uniqueIDs(in.QuestionIDs)
	var approved int
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		questions := make([]domain.Question, 0, len(ids))
		for _, id := range ids {
			q, err := repos.Questions().Get(ctx, access.TenantID, id)
			if err != nil {
				return apperror.New(apperror.CodeValidation, "a selected question does not belong to this workspace")
			}
			questions = append(questions, *q)
		}
		approved = len(domain.ApprovedQuestions(questions))
		if err := repos.Pools().Create(ctx, &p); err != nil {
			return err
		}
		return repos.Pools().ReplaceMembers(ctx, access.TenantID, p.ID, ids)
	})
	if err != nil {
		return PoolView{}, err
	}
	p.QuestionIDs = ids
	p.QuestionCount = len(ids)
	return PoolView{Pool: p, ApprovedCount: approved}, nil
}

// ReplacePoolMembers replaces the question set of a pool.
func (s *Service) ReplacePoolMembers(ctx context.Context, actor authn.Actor, access WorkspaceAccess, poolID uuid.UUID, questionIDs []uuid.UUID) (PoolView, error) {
	if !domain.CanAuthor(access.Role) {
		return PoolView{}, apperror.New(apperror.CodeDenied, "editing pools requires an authoring role")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return PoolView{}, err
	}
	ids := uniqueIDs(questionIDs)
	var out PoolView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		p, err := repos.Pools().Get(ctx, access.TenantID, poolID)
		if err != nil {
			return err
		}
		questions := make([]domain.Question, 0, len(ids))
		for _, id := range ids {
			q, err := repos.Questions().Get(ctx, access.TenantID, id)
			if err != nil {
				return apperror.New(apperror.CodeValidation, "a selected question does not belong to this workspace")
			}
			questions = append(questions, *q)
		}
		if err := repos.Pools().ReplaceMembers(ctx, access.TenantID, poolID, ids); err != nil {
			return err
		}
		out = PoolView{Pool: *p, ApprovedCount: len(domain.ApprovedQuestions(questions))}
		return nil
	})
	return out, err
}

// ---------------------------------------------------------------------------
// Assessments
// ---------------------------------------------------------------------------

// ListAssessments returns assessments and pools for the authoring screen.
func (s *Service) ListAssessments(ctx context.Context, actor authn.Actor, access WorkspaceAccess, courseID *uuid.UUID) ([]AssessmentView, error) {
	if !domain.CanAuthor(access.Role) && !domain.CanGrade(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "assessments require an authoring or evaluation role")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return nil, err
	}
	var out []AssessmentView
	var courses []uuid.UUID
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		assessments, err := repos.Assessments().List(ctx, access.TenantID, courseID)
		if err != nil {
			return err
		}
		out = make([]AssessmentView, 0, len(assessments))
		for _, a := range assessments {
			view := AssessmentView{Assessment: a}
			if a.PoolID != nil {
				questions, err := repos.Questions().ListByPool(ctx, access.TenantID, *a.PoolID)
				if err != nil {
					return err
				}
				view.PoolSize = len(questions)
				view.ApprovedCount = len(domain.ApprovedQuestions(questions))
			}
			out = append(out, view)
			courses = append(courses, a.CourseID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	titles := s.courseTitles(ctx, actor, access, uniqueIDs(courses))
	for i := range out {
		out[i].CourseTitle = titles[out[i].Assessment.CourseID]
	}
	return out, nil
}

// GetAssessment returns one assessment with its authoring pool questions.
func (s *Service) GetAssessment(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID) (AssessmentView, error) {
	if !domain.CanAuthor(access.Role) {
		return AssessmentView{}, apperror.New(apperror.CodeDenied, "assessment authoring requires an authoring role")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return AssessmentView{}, err
	}
	var out AssessmentView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		a, err := repos.Assessments().Get(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		out = AssessmentView{Assessment: *a}
		if a.PoolID != nil {
			questions, err := repos.Questions().ListByPool(ctx, access.TenantID, *a.PoolID)
			if err != nil {
				return err
			}
			out.Questions = questions
			out.PoolSize = len(questions)
			out.ApprovedCount = len(domain.ApprovedQuestions(questions))
		}
		return nil
	})
	if err != nil {
		return AssessmentView{}, err
	}
	if titles := s.courseTitles(ctx, actor, access, []uuid.UUID{out.Assessment.CourseID}); titles != nil {
		out.CourseTitle = titles[out.Assessment.CourseID]
	}
	return out, nil
}

// CreateAssessment creates a draft assessment.
func (s *Service) CreateAssessment(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in AssessmentInput) (AssessmentView, error) {
	if !domain.CanAuthor(access.Role) {
		return AssessmentView{}, apperror.New(apperror.CodeDenied, "creating assessments requires an authoring role")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return AssessmentView{}, err
	}
	now := s.now()
	a := domain.Assessment{
		ID: uuid.New(), TenantID: access.TenantID, BranchID: in.BranchID, CourseID: in.CourseID,
		PoolID: in.PoolID, Title: in.Title, Status: domain.AssessmentDraft,
		AttemptsAllowed: in.AttemptsAllowed, TimeLimitMinutes: in.TimeLimitMinutes,
		QuestionCount: in.QuestionCount, Randomize: in.Randomize, PassScore: in.PassScore,
		Release: in.Release, AllowedResources: in.AllowedResources, AIRestriction: in.AIRestriction,
		CreatedBy: &actor.UserID, CreatedAt: now, UpdatedAt: now,
	}
	if err := domain.NormalizeAssessment(&a); err != nil {
		return AssessmentView{}, err
	}
	var approved, poolSize int
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		if a.PoolID != nil {
			questions, err := repos.Questions().ListByPool(ctx, access.TenantID, *a.PoolID)
			if err != nil {
				return err
			}
			poolSize = len(questions)
			approved = len(domain.ApprovedQuestions(questions))
			a.TotalPoints = domain.SumPoints(domain.ApprovedQuestions(questions))
		}
		if a.QuestionCount > approved && approved > 0 {
			return apperror.New(apperror.CodeValidation, "the question count exceeds the approved pool")
		}
		if err := repos.Assessments().Create(ctx, &a); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return AssessmentView{}, err
	}
	view := AssessmentView{Assessment: a, PoolSize: poolSize, ApprovedCount: approved}
	if titles := s.courseTitles(ctx, actor, access, []uuid.UUID{a.CourseID}); titles != nil {
		view.CourseTitle = titles[a.CourseID]
	}
	return view, nil
}

// SaveAssessmentRules edits a draft assessment. Published rules are immutable.
func (s *Service) SaveAssessmentRules(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID, in AssessmentInput) (AssessmentView, error) {
	if !domain.CanAuthor(access.Role) {
		return AssessmentView{}, apperror.New(apperror.CodeDenied, "editing assessments requires an authoring role")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return AssessmentView{}, err
	}
	var out AssessmentView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		a, err := repos.Assessments().GetForUpdate(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		if a.Status == domain.AssessmentPublished {
			return apperror.New(apperror.CodeConflict, "published assessment rules are immutable; create a new assessment instead")
		}
		a.CourseID = in.CourseID
		a.BranchID = in.BranchID
		a.PoolID = in.PoolID
		a.Title = in.Title
		a.AttemptsAllowed = in.AttemptsAllowed
		a.TimeLimitMinutes = in.TimeLimitMinutes
		a.QuestionCount = in.QuestionCount
		a.Randomize = in.Randomize
		a.PassScore = in.PassScore
		a.Release = in.Release
		a.AllowedResources = in.AllowedResources
		a.AIRestriction = in.AIRestriction
		a.UpdatedAt = s.now()
		if err := domain.NormalizeAssessment(a); err != nil {
			return err
		}
		if a.PoolID != nil {
			questions, err := repos.Questions().ListByPool(ctx, access.TenantID, *a.PoolID)
			if err != nil {
				return err
			}
			approved := domain.ApprovedQuestions(questions)
			out.PoolSize = len(questions)
			out.ApprovedCount = len(approved)
			a.TotalPoints = domain.SumPoints(approved)
			if a.QuestionCount > len(approved) && len(approved) > 0 {
				return apperror.New(apperror.CodeValidation, "the question count exceeds the approved pool")
			}
		}
		if err := repos.Assessments().Update(ctx, a); err != nil {
			return err
		}
		out.Assessment = *a
		return nil
	})
	if err != nil {
		return AssessmentView{}, err
	}
	if titles := s.courseTitles(ctx, actor, access, []uuid.UUID{out.Assessment.CourseID}); titles != nil {
		out.CourseTitle = titles[out.Assessment.CourseID]
	}
	return out, nil
}

// PublishAssessment freezes the rules and opens the assessment to learners.
func (s *Service) PublishAssessment(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID, reason string, confirm bool) (AssessmentView, error) {
	if !domain.CanAuthor(access.Role) {
		return AssessmentView{}, apperror.New(apperror.CodeDenied, "publishing assessments requires an authoring role")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return AssessmentView{}, err
	}
	if !confirm {
		return AssessmentView{}, apperror.New(apperror.CodeValidation, "publishing must be confirmed")
	}
	if utf8.RuneCountInString(strings.TrimSpace(reason)) < 3 {
		return AssessmentView{}, apperror.New(apperror.CodeValidation, "a publish reason is required")
	}
	var out AssessmentView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		a, err := repos.Assessments().GetForUpdate(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		var questions []domain.Question
		if a.PoolID != nil {
			questions, err = repos.Questions().ListByPool(ctx, access.TenantID, *a.PoolID)
			if err != nil {
				return err
			}
		}
		if err := domain.ValidatePublishableAssessment(*a, questions); err != nil {
			return err
		}
		now := s.now()
		a.Status = domain.AssessmentPublished
		a.PublishedAt = &now
		a.TotalPoints = domain.SumPoints(domain.ApprovedQuestions(questions))
		a.UpdatedAt = now
		if err := repos.Assessments().Update(ctx, a); err != nil {
			return err
		}
		out = AssessmentView{Assessment: *a, Questions: questions}
		out.PoolSize = len(questions)
		out.ApprovedCount = len(domain.ApprovedQuestions(questions))
		return nil
	})
	if err != nil {
		return AssessmentView{}, err
	}
	if titles := s.courseTitles(ctx, actor, access, []uuid.UUID{out.Assessment.CourseID}); titles != nil {
		out.CourseTitle = titles[out.Assessment.CourseID]
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Assignments
// ---------------------------------------------------------------------------

// ListAssignments returns assignments with submission counts.
func (s *Service) ListAssignments(ctx context.Context, actor authn.Actor, access WorkspaceAccess, courseID *uuid.UUID) ([]AssignmentView, error) {
	if !domain.CanAuthor(access.Role) && !domain.CanGrade(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "assignments require an authoring or evaluation role")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return nil, err
	}
	var out []AssignmentView
	var courses []uuid.UUID
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		assignments, err := repos.Assignments().List(ctx, access.TenantID, courseID)
		if err != nil {
			return err
		}
		out = make([]AssignmentView, 0, len(assignments))
		for _, a := range assignments {
			submitted, graded, err := repos.Submissions().CountForAssignment(ctx, access.TenantID, a.ID)
			if err != nil {
				return err
			}
			out = append(out, AssignmentView{Assignment: a, Submitted: submitted, Graded: graded})
			courses = append(courses, a.CourseID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	titles := s.courseTitles(ctx, actor, access, uniqueIDs(courses))
	for i := range out {
		out[i].CourseTitle = titles[out[i].Assignment.CourseID]
	}
	return out, nil
}

// GetAssignment returns one assignment with counts.
func (s *Service) GetAssignment(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID) (AssignmentView, error) {
	if !domain.CanAuthor(access.Role) && !domain.CanGrade(access.Role) {
		return AssignmentView{}, apperror.New(apperror.CodeDenied, "assignments require an authoring or evaluation role")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return AssignmentView{}, err
	}
	var out AssignmentView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		a, err := repos.Assignments().Get(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		submitted, graded, err := repos.Submissions().CountForAssignment(ctx, access.TenantID, a.ID)
		if err != nil {
			return err
		}
		out = AssignmentView{Assignment: *a, Submitted: submitted, Graded: graded}
		return nil
	})
	if err != nil {
		return AssignmentView{}, err
	}
	if titles := s.courseTitles(ctx, actor, access, []uuid.UUID{out.Assignment.CourseID}); titles != nil {
		out.CourseTitle = titles[out.Assignment.CourseID]
	}
	return out, nil
}

// CreateAssignment creates an assignment. New assignments open to learners;
// closing later is an explicit policy action, not a side effect of editing.
func (s *Service) CreateAssignment(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in AssignmentInput) (AssignmentView, error) {
	if !domain.CanAuthor(access.Role) {
		return AssignmentView{}, apperror.New(apperror.CodeDenied, "creating assignments requires an authoring role")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return AssignmentView{}, err
	}
	now := s.now()
	a := domain.Assignment{
		ID: uuid.New(), TenantID: access.TenantID, BranchID: in.BranchID, CourseID: in.CourseID,
		Title: in.Title, Instructions: in.Instructions, Status: in.Status, DueAt: in.DueAt,
		Timezone: in.Timezone, LatePolicy: in.LatePolicy, FeedbackMode: in.FeedbackMode,
		Rubric: in.Rubric, CreatedBy: &actor.UserID, CreatedAt: now, UpdatedAt: now,
	}
	if a.Status == "" {
		a.Status = domain.AssignmentOpen
	}
	if err := domain.NormalizeAssignment(&a); err != nil {
		return AssignmentView{}, err
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		return s.repos.For(exec).Assignments().Create(ctx, &a)
	})
	if err != nil {
		return AssignmentView{}, err
	}
	out := AssignmentView{Assignment: a}
	if titles := s.courseTitles(ctx, actor, access, []uuid.UUID{a.CourseID}); titles != nil {
		out.CourseTitle = titles[a.CourseID]
	}
	return out, nil
}

// SaveAssignment edits an assignment; the status is preserved when omitted.
func (s *Service) SaveAssignment(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID, in AssignmentInput) (AssignmentView, error) {
	if !domain.CanAuthor(access.Role) {
		return AssignmentView{}, apperror.New(apperror.CodeDenied, "editing assignments requires an authoring role")
	}
	if err := s.ensureLearning(ctx, actor, access); err != nil {
		return AssignmentView{}, err
	}
	var out AssignmentView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		a, err := repos.Assignments().Get(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		if in.Title != "" {
			a.Title = in.Title
		}
		a.Instructions = in.Instructions
		if in.Status != "" {
			a.Status = in.Status
		}
		a.DueAt = in.DueAt
		a.Timezone = in.Timezone
		a.LatePolicy = in.LatePolicy
		a.FeedbackMode = in.FeedbackMode
		a.Rubric = in.Rubric
		a.UpdatedAt = s.now()
		if err := domain.NormalizeAssignment(a); err != nil {
			return err
		}
		if err := repos.Assignments().Update(ctx, a); err != nil {
			return err
		}
		submitted, graded, err := repos.Submissions().CountForAssignment(ctx, access.TenantID, a.ID)
		if err != nil {
			return err
		}
		out = AssignmentView{Assignment: *a, Submitted: submitted, Graded: graded}
		return nil
	})
	if err != nil {
		return AssignmentView{}, err
	}
	if titles := s.courseTitles(ctx, actor, access, []uuid.UUID{out.Assignment.CourseID}); titles != nil {
		out.CourseTitle = titles[out.Assignment.CourseID]
	}
	return out, nil
}
