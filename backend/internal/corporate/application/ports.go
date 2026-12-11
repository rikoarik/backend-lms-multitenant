package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/corporate/domain"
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

// Repos groups the corporate repositories.
type Repos interface {
	Programs() ProgramRepo
	Competencies() CompetencyRepo
	Paths() PathRepo
	Assignments() AssignmentRepo
	Evidence() EvidenceRepo
	Completion() CompletionRepo
}

// ProgramRepo persists training programs.
type ProgramRepo interface {
	List(ctx context.Context, tenantID uuid.UUID) ([]domain.Program, error)
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Program, error)
	Create(ctx context.Context, p *domain.Program) error
	Transition(ctx context.Context, tenantID, id uuid.UUID, from, to string, at time.Time) error
}

// CompetencyRepo persists the competency framework.
type CompetencyRepo interface {
	List(ctx context.Context, tenantID uuid.UUID) ([]domain.Competency, error)
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Competency, error)
	Create(ctx context.Context, c *domain.Competency) error
}

// PathRepo persists learning paths and their items.
type PathRepo interface {
	List(ctx context.Context, tenantID uuid.UUID, programID *uuid.UUID) ([]domain.Path, error)
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Path, error)
	Create(ctx context.Context, p *domain.Path) error
	Transition(ctx context.Context, tenantID, id uuid.UUID, from, to string, at time.Time) error
}

// AssignmentRepo persists employee assignments.
type AssignmentRepo interface {
	List(ctx context.Context, tenantID uuid.UUID, pathID, groupID *uuid.UUID) ([]domain.Assignment, error)
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Assignment, error)
	Create(ctx context.Context, a *domain.Assignment, actorID uuid.UUID) error
	Extend(ctx context.Context, tenantID, id uuid.UUID, dueAt time.Time, reason string, actorID uuid.UUID, at time.Time) error
	MarkCompleted(ctx context.Context, tenantID, id uuid.UUID, at time.Time) error
}

// EvidenceRepo persists competency evidence.
type EvidenceRepo interface {
	List(ctx context.Context, tenantID uuid.UUID, learnerID, competencyID *uuid.UUID) ([]domain.Evidence, error)
	Create(ctx context.Context, e *domain.Evidence) error
}

// CompletionRepo reads the learning module's completion projection.
type CompletionRepo interface {
	ByCourse(ctx context.Context, tenantID, learnerID uuid.UUID, courseIDs []uuid.UUID) (map[uuid.UUID]domain.Completion, error)
}

// ---------------------------------------------------------------------------
// Use-case inputs and read models
// ---------------------------------------------------------------------------

// ProgramInput creates a training program.
type ProgramInput struct {
	Name        string
	Description string
}

// CompetencyInput creates a competency.
type CompetencyInput struct {
	Code        string
	Name        string
	Description string
	ScaleMin    int
	ScaleMax    int
}

// PathItemInput is one requested path item.
type PathItemInput struct {
	Title    string
	CourseID *uuid.UUID
	Required bool
}

// PathInput creates a learning path.
type PathInput struct {
	ProgramID    uuid.UUID
	Name         string
	Description  string
	ValidityDays int
	Items        []PathItemInput
}

// AssignmentInput assigns a path to an employee.
type AssignmentInput struct {
	PathID        uuid.UUID
	LearnerUserID uuid.UUID
	GroupID       *uuid.UUID
	DueAt         time.Time
}

// ExtensionInput moves an assignment's due date.
type ExtensionInput struct {
	DueAt  time.Time
	Reason string
}

// EvidenceInput records a competency observation.
type EvidenceInput struct {
	CompetencyID uuid.UUID
	LearnerID    uuid.UUID
	Score        int
	Source       string
	Note         string
}

// AssignmentView enriches an assignment with derived completion and compliance.
type AssignmentView struct {
	Assignment        domain.Assignment
	CompletionPercent int
	Compliance        string
	ValidityExpiresAt *time.Time
}

// Overview is the corporate workspace read model.
type Overview struct {
	Programs     []domain.Program
	Competencies []domain.Competency
	Paths        []domain.Path
	Assignments  []AssignmentView
}
