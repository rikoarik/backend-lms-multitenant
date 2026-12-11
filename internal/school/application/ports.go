package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/school/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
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

// ModuleGate checks the existing learning entitlement. The school workspace is
// only usable when the tenant's learning capability is effective.
type ModuleGate interface {
	LearningEnabled(ctx context.Context, actorID, tenantID uuid.UUID) (bool, error)
}

// AttendanceMembership verifies tenant membership inside the school transaction.
type AttendanceMembership interface {
	IsActiveMember(ctx context.Context, exec db.Executor, tenantID, userID uuid.UUID) (bool, error)
	// LockActiveMember holds the membership row for the rest of the transaction.
	LockActiveMember(ctx context.Context, exec db.Executor, tenantID, userID uuid.UUID) (bool, error)
}

// BranchZone resolves the civil-day time zone of a branch (decision S1). It runs
// inside the caller's tenant-scoped transaction so the branch read is bounded by
// the same verified tenant. A nil, unknown or empty zone falls back to the
// policy default in the service.
type BranchZone interface {
	BranchTimeZone(ctx context.Context, exec db.Executor, tenantID, branchID uuid.UUID) (string, error)
}

// Policy carries the attendance windows (decision S2) as configuration, not as
// magic day counts in the rules.
type Policy struct {
	// BackfillDays is how many civil days before today may receive a new entry.
	BackfillDays int
	// CorrectionDays bounds a delegated teacher's correction window.
	CorrectionDays int
	// DefaultZone is used when a class has no branch or the branch has no zone.
	DefaultZone string
}

// DefaultPolicy is the provisional window policy for this build (decisions S2/S3).
func DefaultPolicy() Policy {
	return Policy{BackfillDays: 7, CorrectionDays: 7, DefaultZone: "Asia/Jakarta"}
}

// RepoFactory binds repositories to a scoped executor.
type RepoFactory interface {
	For(exec db.Executor) Repos
}

// Repos groups the school repositories.
type Repos interface {
	Guardians() GuardianRepo
	Years() YearRepo
	Terms() TermRepo
	Classes() ClassRepo
	Roster() RosterRepo
	Attendance() AttendanceRepo
	Reports() ReportRepo
	Results() ResultRepo
	Promotions() PromotionRepo
}

// GuardianRepo persists verified school guardian relationships and consent.
type GuardianRepo interface {
	List(ctx context.Context, tenantID uuid.UUID) ([]domain.Guardian, error)
	ListForGuardian(ctx context.Context, tenantID, guardianID uuid.UUID) ([]domain.Guardian, error)
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Guardian, error)
	Insert(ctx context.Context, g *domain.Guardian) error
	Verify(ctx context.Context, tenantID, id uuid.UUID, actorID uuid.UUID, at time.Time) error
	SetConsent(ctx context.Context, tenantID, id uuid.UUID, consent string, at time.Time) error
	Revoke(ctx context.Context, tenantID, id uuid.UUID, at time.Time, reason string) error
}

// YearRepo persists academic years.
type YearRepo interface {
	List(ctx context.Context, tenantID uuid.UUID) ([]domain.AcademicYear, error)
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.AcademicYear, error)
	// Period writes lock the year before reading term state; attendance takes a shared year lock first.
	GetForUpdate(ctx context.Context, tenantID, id uuid.UUID) (*domain.AcademicYear, error)
	GetForShare(ctx context.Context, tenantID, id uuid.UUID) (*domain.AcademicYear, error)
	Create(ctx context.Context, y *domain.AcademicYear) error
	Transition(ctx context.Context, tenantID, id uuid.UUID, from, to string, at time.Time) error
}

// TermRepo persists terms.
type TermRepo interface {
	List(ctx context.Context, tenantID uuid.UUID, yearID *uuid.UUID) ([]domain.Term, error)
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Term, error)
	GetForAttendance(ctx context.Context, tenantID, id uuid.UUID) (*domain.Term, error)
	Create(ctx context.Context, t *domain.Term) error
	Transition(ctx context.Context, tenantID, id uuid.UUID, from, to, reason string, at time.Time) error
}

// ClassRepo persists classes and their subject mapping.
type ClassRepo interface {
	List(ctx context.Context, tenantID uuid.UUID, termID *uuid.UUID) ([]domain.Class, error)
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Class, error)
	Create(ctx context.Context, c *domain.Class) error
}

// LearnerPlacement is one active learner placement in a term.
type LearnerPlacement struct {
	UserID      uuid.UUID
	DisplayName string
	ClassID     uuid.UUID
	ClassName   string
}

// RosterRepo persists class placement without deleting history.
type RosterRepo interface {
	List(ctx context.Context, tenantID, classID uuid.UUID) ([]domain.RosterMember, error)
	LockActiveLearner(ctx context.Context, tenantID, classID, learnerID uuid.UUID) error
	// LockAssignedTeacher verifies an active roster-teacher placement for the
	// class. The homeroom-teacher binding is checked by the caller against
	// the loaded class row.
	LockAssignedTeacher(ctx context.Context, tenantID, classID, teacherID uuid.UUID) error
	ListLearnersByTerm(ctx context.Context, tenantID, termID uuid.UUID) ([]LearnerPlacement, error)
	CurrentPlacement(ctx context.Context, tenantID, learnerID uuid.UUID) (*LearnerPlacement, error)
	Upsert(ctx context.Context, tenantID, classID uuid.UUID, member *domain.RosterMember) error
	SetState(ctx context.Context, tenantID, classID, userID uuid.UUID, state string, at time.Time) error
}

// AttendanceRepo persists explicit attendance entries.
type AttendanceRepo interface {
	List(ctx context.Context, tenantID, classID uuid.UUID, from, to time.Time) ([]domain.AttendanceRecord, error)
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.AttendanceRecord, error)
	Insert(ctx context.Context, tenantID uuid.UUID, a *domain.AttendanceRecord, actorID uuid.UUID, at time.Time) error
	// Correct updates the current row and appends one revision in the same
	// transaction. It never deletes or rewrites history.
	Correct(
		ctx context.Context, tenantID uuid.UUID, a *domain.AttendanceRecord,
		r *domain.AttendanceRevision, at time.Time,
	) error
	Revisions(ctx context.Context, tenantID, attendanceID uuid.UUID) ([]domain.AttendanceRevision, error)
	Summary(ctx context.Context, tenantID, termID, learnerID uuid.UUID) (domain.AttendanceSummary, error)
}

// ReportRepo persists server-computed report cards and frozen snapshots.
type ReportRepo interface {
	Get(ctx context.Context, tenantID, termID, learnerID uuid.UUID) (*domain.ReportCard, error)
	ListByTerm(ctx context.Context, tenantID, termID uuid.UUID) ([]domain.ReportCard, error)
	Publish(ctx context.Context, tenantID uuid.UUID, card *domain.ReportCard, snapshot []byte, actorID uuid.UUID, at time.Time) error
}

// ResultRepo reads released assessment results through a scoped projection.
type ResultRepo interface {
	Scores(ctx context.Context, tenantID, learnerID uuid.UUID) (map[uuid.UUID]int, error)
}

// PromotionRepo records promotion history.
type PromotionRepo interface {
	Insert(ctx context.Context, tenantID, fromTermID, toTermID, learnerID uuid.UUID, fromClassID, toClassID *uuid.UUID, state, reason string, actorID uuid.UUID, at time.Time) error
	List(ctx context.Context, tenantID, fromTermID uuid.UUID) ([]Promotion, error)
}

// Promotion is one recorded promotion/retention/graduation decision.
type Promotion struct {
	LearnerID   uuid.UUID
	State       string
	FromClassID *uuid.UUID
	ToClassID   *uuid.UUID
	Reason      string
}

// SessionInput is a live-session request forwarded to WP08.
type SessionInput struct {
	ClassID  uuid.UUID
	Title    string
	StartsAt time.Time
	EndsAt   time.Time
}

// SessionRef is the provider handle for a scheduled live session.
type SessionRef struct {
	ID     string
	Status string
}

// JoinToken is a scoped live-session capability.
type JoinToken struct {
	Token     string
	ExpiresAt time.Time
}

// LiveSessionPort is the WP08 boundary. A service without an adapter must fail
// closed for live-sourced attendance; it never invents a session.
type LiveSessionPort interface {
	Schedule(ctx context.Context, tenantID uuid.UUID, in SessionInput) (SessionRef, error)
	JoinToken(ctx context.Context, tenantID, sessionID, userID uuid.UUID) (JoinToken, error)
}

// InvoiceInput asks commerce (WP07) to issue a receivable. The provider owns
// pricing; the school never submits an amount.
type InvoiceInput struct {
	LearnerUserID uuid.UUID
	Period        string
	Kind          string
	Description   string
	DueAt         time.Time
}

// InvoiceRef is the commerce handle for a created invoice.
type InvoiceRef struct {
	ID    string
	State string
}

// Invoice is a read projection from commerce.
type Invoice struct {
	ID          string
	Period      string
	Kind        string
	State       string
	AmountMinor int64
	Currency    string
	DueAt       *time.Time
}

// InvoicePort is the WP07 boundary. Nil means no adapter is configured and the
// tuition screen fails closed with CodeUnavailable.
type InvoicePort interface {
	CreateInvoice(ctx context.Context, tenantID uuid.UUID, in InvoiceInput) (InvoiceRef, error)
	ListInvoices(ctx context.Context, tenantID uuid.UUID, learnerID *uuid.UUID) ([]Invoice, error)
}

// ---------------------------------------------------------------------------
// Use-case inputs and read models
// ---------------------------------------------------------------------------

// AcademicView is the SC-01 read model.
type AcademicView struct {
	Years   []domain.AcademicYear
	Terms   []domain.Term
	Classes []domain.Class
}

// YearInput creates an academic year.
type YearInput struct {
	Name         string
	StartsAt     time.Time
	EndsAt       time.Time
	GradingScale []domain.GradeBand
}

// TermInput creates a term.
type TermInput struct {
	AcademicYearID uuid.UUID
	Name           string
	Sequence       int
	StartsAt       time.Time
	EndsAt         time.Time
	GradingScale   []domain.GradeBand
}

// ClassInput creates a class with subject mapping.
type ClassInput struct {
	BranchID          *uuid.UUID
	TermID            uuid.UUID
	Name              string
	HomeroomTeacherID *uuid.UUID
	Room              string
	Capacity          int
	Subjects          []domain.Subject
}

// RosterView is the SC-02 read model.
type RosterView struct {
	Members []domain.RosterMember
	Class   domain.Class
}

// AddRosterInput places a member in a class.
type AddRosterInput struct {
	UserID uuid.UUID
	Role   string
}

// AttendanceView is the SC-03 read model.
type AttendanceView struct {
	Class     domain.Class
	Date      time.Time
	Records   []domain.AttendanceRecord
	Roster    []domain.RosterMember
	Summary   domain.AttendanceSummary
	CanRecord bool
}

// AttendanceInput records one learner/day.
type AttendanceInput struct {
	ClassID          uuid.UUID
	LearnerUserID    uuid.UUID
	SessionDate      time.Time
	State            string
	Source           string
	Minutes          int
	CorrectionReason string
}

// CorrectionInput corrects an existing entry; reason is mandatory evidence.
type CorrectionInput struct {
	State   string
	Source  string
	Minutes int
	Reason  string
}

// ReportCardsView is the SC-04 read model.
type ReportCardsView struct {
	Term    domain.Term
	Cards   []domain.ReportCard
	Classes []domain.Class
}

// PublishReportInput publishes one learner's frozen report card.
type PublishReportInput struct {
	TermID    uuid.UUID
	LearnerID uuid.UUID
}

// PromotionInput promotes a class into a target term.
type PromotionInput struct {
	FromClassID uuid.UUID
	ToTermID    uuid.UUID
	ToClassID   *uuid.UUID
	State       string
	Reason      string
}

// PromotionResult reports how many learners moved.
type PromotionResult struct {
	Promoted int
	State    string
}

// GuardianView is the SC-05 read model.
type GuardianView struct {
	Guardians []domain.Guardian
	Policy    string
}

// GuardianInput creates a school guardian relationship.
type GuardianInput struct {
	GuardianUserID uuid.UUID
	LearnerUserID  uuid.UUID
	Relationship   string
}

// ConsentInput grants or revokes the guardian consent basis.
type ConsentInput struct {
	Granted bool
}

// GuardianPortalView is the SC-07 read model for the signed-in guardian.
type GuardianPortalView struct {
	Children         []domain.ChildSummary
	Policy           string
	TuitionReady     bool
	TuitionState     string
	OutstandingMinor int64
	Currency         string
}

// TuitionView is the SC-06 read model.
type TuitionView struct {
	Invoices      []Invoice
	ProviderReady bool
}

// TuitionInvoiceInput issues an SPP receivable through commerce.
type TuitionInvoiceInput struct {
	LearnerUserID uuid.UUID
	Period        string
	Kind          string
	Description   string
	DueAt         time.Time
}

// ScheduleLiveInput is a live class session request (WP08 boundary).
type ScheduleLiveInput struct {
	ClassID  uuid.UUID
	Title    string
	StartsAt time.Time
	EndsAt   time.Time
}
