package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/highered/domain"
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

// ModuleGate checks the existing learning entitlement.
type ModuleGate interface {
	LearningEnabled(ctx context.Context, actorID, tenantID uuid.UUID) (bool, error)
}

// RepoFactory binds repositories to a scoped executor.
type RepoFactory interface {
	For(exec db.Executor) Repos
}

// Repos groups the higher-education repositories.
type Repos interface {
	Programs() ProgramRepo
	Curriculum() CurriculumRepo
	Semesters() SemesterRepo
	Offerings() OfferingRepo
	KRS() KRSRepo
	Results() ResultRepo
}

// ProgramRepo persists study programs.
type ProgramRepo interface {
	List(ctx context.Context, tenantID uuid.UUID) ([]domain.Program, error)
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Program, error)
	Create(ctx context.Context, p *domain.Program) error
}

// CurriculumRepo persists curriculum courses.
type CurriculumRepo interface {
	List(ctx context.Context, tenantID, programID uuid.UUID) ([]domain.CurriculumCourse, error)
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.CurriculumCourse, error)
	Create(ctx context.Context, c *domain.CurriculumCourse) error
}

// SemesterRepo persists semesters.
type SemesterRepo interface {
	List(ctx context.Context, tenantID uuid.UUID, programID *uuid.UUID) ([]domain.Semester, error)
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Semester, error)
	Create(ctx context.Context, s *domain.Semester) error
	Transition(ctx context.Context, tenantID, id uuid.UUID, from, to, reason string, at time.Time) error
}

// OfferingRepo persists course offerings.
type OfferingRepo interface {
	List(ctx context.Context, tenantID, semesterID uuid.UUID) ([]domain.Offering, error)
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Offering, error)
	Create(ctx context.Context, o *domain.Offering) error
}

// KRSRepo persists study plans and their items.
type KRSRepo interface {
	ListBySemester(ctx context.Context, tenantID, semesterID uuid.UUID) ([]domain.KRS, error)
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.KRS, error)
	GetForLearner(ctx context.Context, tenantID, semesterID, learnerID uuid.UUID) (*domain.KRS, error)
	Save(ctx context.Context, tenantID uuid.UUID, k *domain.KRS) error
	Transition(ctx context.Context, tenantID, id uuid.UUID, from, to string, actorID uuid.UUID, reason string, at time.Time) error
}

// ResultRepo reads approved KRS lines joined to released results.
type ResultRepo interface {
	SemesterResults(ctx context.Context, tenantID, semesterID, learnerID uuid.UUID) ([]domain.SemesterResult, error)
	TranscriptRows(ctx context.Context, tenantID, programID, learnerID uuid.UUID) ([]domain.TranscriptRow, error)
	LearnerName(ctx context.Context, tenantID, learnerID uuid.UUID) (string, error)
}

// ---------------------------------------------------------------------------
// Use-case inputs and read models
// ---------------------------------------------------------------------------

// ProgramInput creates a program.
type ProgramInput struct {
	BranchID      *uuid.UUID
	Code          string
	Name          string
	DegreeLevel   string
	TotalCredits  int
	SemesterCount int
}

// CurriculumInput adds a curriculum course.
type CurriculumInput struct {
	Code          string
	Title         string
	SKS           int
	SemesterIndex int
	Prerequisite  string
	Required      bool
}

// SemesterInput creates a semester.
type SemesterInput struct {
	ProgramID    uuid.UUID
	Code         string
	Name         string
	StartsAt     time.Time
	EndsAt       time.Time
	MaxSKS       int
	GradingScale []domain.GradeBand
}

// OfferingInput creates an offering.
type OfferingInput struct {
	CurriculumCourseID *uuid.UUID
	CourseID           *uuid.UUID
	Code               string
	Title              string
	SKS                int
	LecturerUserID     *uuid.UUID
	Capacity           int
}

// KRSInput saves and submits a learner's study plan.
type KRSInput struct {
	SemesterID    uuid.UUID
	LearnerUserID *uuid.UUID
	OfferingIDs   []uuid.UUID
	Note          string
}

// DecisionInput approves or rejects a submitted KRS.
type DecisionInput struct {
	Approve bool
	Reason  string
}

// AcademicView is the program/semester read model.
type AcademicView struct {
	Programs  []domain.Program
	Semesters []domain.Semester
}

// KHSView is the KHS response.
type KHSView struct {
	KHS domain.KHS
}

// TranscriptView is the export response.
type TranscriptView struct {
	Transcript domain.Transcript
}
