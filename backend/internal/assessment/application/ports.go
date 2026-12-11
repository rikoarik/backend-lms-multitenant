package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/assessment/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// WorkspaceAccess is the verified tenant membership resolved from a slug.
type WorkspaceAccess struct {
	TenantID   uuid.UUID
	TenantSlug string
	TenantName string
	Preset     string
	Lifecycle  string
	Role       string
}

// WorkspaceAccessor resolves tenant membership; implemented by tenancy.
type WorkspaceAccessor interface {
	WorkspaceAccess(ctx context.Context, actor authn.Actor, slug string) (WorkspaceAccess, error)
}

// Clock supplies the current time for deterministic tests.
type Clock interface{ Now() time.Time }

// Transactor runs fn inside a tenant-scoped transaction.
type Transactor interface {
	Do(ctx context.Context, scope db.Scope, fn func(db.Executor) error) error
}

// QuestionRepo persists the question bank and pool membership.
type QuestionRepo interface {
	Create(ctx context.Context, q *domain.Question) error
	Update(ctx context.Context, q *domain.Question) error
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Question, error)
	List(ctx context.Context, tenantID uuid.UUID, courseID *uuid.UUID) ([]domain.Question, error)
	ListByPool(ctx context.Context, tenantID, poolID uuid.UUID) ([]domain.Question, error)
	PoolsForQuestions(ctx context.Context, tenantID uuid.UUID, questionIDs []uuid.UUID) (map[uuid.UUID][]uuid.UUID, error)
}

// PoolRepo persists question pools.
type PoolRepo interface {
	Create(ctx context.Context, p *domain.Pool) error
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Pool, error)
	List(ctx context.Context, tenantID uuid.UUID, courseID *uuid.UUID) ([]domain.Pool, error)
	ReplaceMembers(ctx context.Context, tenantID, poolID uuid.UUID, questionIDs []uuid.UUID) error
}

// AssessmentRepo persists assessment definitions.
type AssessmentRepo interface {
	Create(ctx context.Context, a *domain.Assessment) error
	Update(ctx context.Context, a *domain.Assessment) error
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Assessment, error)
	GetForUpdate(ctx context.Context, tenantID, id uuid.UUID) (*domain.Assessment, error)
	List(ctx context.Context, tenantID uuid.UUID, courseID *uuid.UUID) ([]domain.Assessment, error)
}

// AttemptRepo persists attempts and their answer snapshots.
type AttemptRepo interface {
	Create(ctx context.Context, a *domain.Attempt) error
	Update(ctx context.Context, a *domain.Attempt) error
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Attempt, error)
	GetForUpdate(ctx context.Context, tenantID, id uuid.UUID) (*domain.Attempt, error)
	Latest(ctx context.Context, tenantID, assessmentID, learnerID uuid.UUID) (*domain.Attempt, error)
	ListForAssessment(ctx context.Context, tenantID, assessmentID uuid.UUID) ([]domain.Attempt, error)
	ListForLearner(ctx context.Context, tenantID, learnerID uuid.UUID) ([]domain.Attempt, error)
	CountForLearner(ctx context.Context, tenantID, assessmentID, learnerID uuid.UUID) (int, error)
	MaxAttemptNumber(ctx context.Context, tenantID, assessmentID, learnerID uuid.UUID) (int, error)
	ReplaceAnswers(ctx context.Context, tenantID, attemptID uuid.UUID, answers []domain.Answer) error
	ListAnswers(ctx context.Context, tenantID, attemptID uuid.UUID) ([]domain.Answer, error)
	UpdateAnswer(ctx context.Context, a *domain.Answer) error
}

// AssignmentRepo persists assignments.
type AssignmentRepo interface {
	Create(ctx context.Context, a *domain.Assignment) error
	Update(ctx context.Context, a *domain.Assignment) error
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Assignment, error)
	List(ctx context.Context, tenantID uuid.UUID, courseID *uuid.UUID) ([]domain.Assignment, error)
}

// SubmissionRepo persists assignment submissions.
type SubmissionRepo interface {
	Upsert(ctx context.Context, s *domain.Submission) error
	Update(ctx context.Context, s *domain.Submission) error
	Get(ctx context.Context, tenantID, assignmentID, learnerID uuid.UUID) (*domain.Submission, error)
	GetByID(ctx context.Context, tenantID, id uuid.UUID) (*domain.Submission, error)
	ListForAssignment(ctx context.Context, tenantID, assignmentID uuid.UUID) ([]domain.Submission, error)
	CountForAssignment(ctx context.Context, tenantID, assignmentID uuid.UUID) (submitted, graded int, err error)
}

// GradeRepo persists publications and append-only revisions.
type GradeRepo interface {
	CreatePublication(ctx context.Context, p *domain.GradePublication) error
	UpdatePublication(ctx context.Context, p *domain.GradePublication) error
	PublicationExists(ctx context.Context, tenantID, assessmentID, learnerID uuid.UUID) (bool, error)
	CreateRevision(ctx context.Context, r *domain.GradeRevision) error
	ListRevisions(ctx context.Context, tenantID uuid.UUID, limit int) ([]domain.GradeRevision, error)
}

// ExamRepo persists CBT sessions, registrations, incidents and history.
type ExamRepo interface {
	CreateSession(ctx context.Context, s *domain.ExamSession) error
	UpdateSession(ctx context.Context, s *domain.ExamSession) error
	GetSession(ctx context.Context, tenantID, id uuid.UUID) (*domain.ExamSession, error)
	ListSessions(ctx context.Context, tenantID uuid.UUID) ([]domain.ExamSession, error)
	CountRegistrations(ctx context.Context, tenantID, sessionID uuid.UUID) (int, error)
	CreateIncident(ctx context.Context, i *domain.ExamIncident) error
	UpdateIncident(ctx context.Context, i *domain.ExamIncident) error
	GetIncident(ctx context.Context, tenantID, id uuid.UUID) (*domain.ExamIncident, error)
	ListIncidents(ctx context.Context, tenantID uuid.UUID) ([]domain.ExamIncident, error)
	CreateIncidentEvent(ctx context.Context, e *domain.IncidentEvent) error
	ListIncidentEvents(ctx context.Context, tenantID, incidentID uuid.UUID) ([]domain.IncidentEvent, error)
}

// UserRef is the minimal learner/author identity the module needs.
type UserRef struct {
	ID          uuid.UUID
	Email       string
	DisplayName string
}

// UserDirectory resolves identities across the module boundary.
type UserDirectory interface {
	LookupByEmail(ctx context.Context, tenantID uuid.UUID, email string) (*UserRef, error)
	LookupByID(ctx context.Context, tenantID, id uuid.UUID) (*UserRef, error)
}

// ModuleGate answers whether the tenant may use the learning module, which
// bundles assessment in this build. A missing resolver fails closed.
type ModuleGate interface {
	LearningEnabled(ctx context.Context, actorID, tenantID uuid.UUID) (bool, error)
}

// Repos groups the module repositories bound to one executor.
type Repos interface {
	Questions() QuestionRepo
	Pools() PoolRepo
	Assessments() AssessmentRepo
	Attempts() AttemptRepo
	Assignments() AssignmentRepo
	Submissions() SubmissionRepo
	Grades() GradeRepo
	Exams() ExamRepo
}

// RepoFactory binds repositories to a scoped executor.
type RepoFactory interface{ For(exec db.Executor) Repos }
