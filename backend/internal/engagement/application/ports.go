package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/engagement/domain"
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

// ModuleGate checks the existing learning entitlement. WP06 has no separate
// catalog module in this release (ADR-008).
type ModuleGate interface {
	LearningEnabled(ctx context.Context, actorID, tenantID uuid.UUID) (bool, error)
}

// RepoFactory binds repositories to a scoped executor.
type RepoFactory interface {
	For(exec db.Executor) Repos
}

// Repos groups tenant repositories.
type Repos interface {
	Calendar() CalendarRepo
	Announcements() AnnouncementRepo
	Notifications() NotificationRepo
	Certificates() CertificateRepo
	Reports() ReportRepo
	Members() MemberRepo
}

// CalendarEvent is a derived schedule row. The event id is the source row id.
type CalendarEvent struct {
	ID          uuid.UUID
	Title       string
	Type        string
	StartsAt    time.Time
	EndsAt      time.Time
	Timezone    string
	Status      string
	CourseTitle string
	Note        string
}

// CalendarRepo reads the security-invoker calendar projection.
type CalendarRepo interface {
	Events(ctx context.Context, tenantID uuid.UUID, branchID *uuid.UUID, from, to time.Time) ([]CalendarEvent, error)
}

// Announcement repo persists drafts and fan-out delivery.
type AnnouncementRepo interface {
	CreateDraft(ctx context.Context, a *domain.Announcement) error
	LatestDraft(ctx context.Context, tenantID uuid.UUID) (*domain.Announcement, error)
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Announcement, error)
	MarkPublished(ctx context.Context, tenantID, id uuid.UUID, at time.Time) error
	InsertRecipients(ctx context.Context, tenantID, announcementID uuid.UUID, userIDs []uuid.UUID) error
}

// Notification repo persists in-app messages and preferences.
type NotificationRepo interface {
	Deliver(ctx context.Context, n *domain.Notification) error
	ListForUser(ctx context.Context, tenantID, userID uuid.UUID) ([]domain.Notification, error)
	MarkRead(ctx context.Context, tenantID, userID, id uuid.UUID, at time.Time) (bool, error)
	Preferences(ctx context.Context, tenantID, userID uuid.UUID) ([]domain.NotificationPreference, error)
	UpsertPreference(ctx context.Context, p *domain.NotificationPreference) error
}

// Certificate repo persists templates, credentials and public verification.
type CertificateRepo interface {
	Templates(ctx context.Context, tenantID uuid.UUID) ([]domain.CertificateTemplate, error)
	ActiveTemplate(ctx context.Context, tenantID uuid.UUID) (*domain.CertificateTemplate, error)
	InsertTemplate(ctx context.Context, tenantID uuid.UUID, t *domain.CertificateTemplate) error
	Candidates(ctx context.Context, tenantID uuid.UUID, branchID *uuid.UUID) ([]domain.CertificateCandidate, error)
	CandidatesForLearner(ctx context.Context, tenantID, learnerID uuid.UUID) ([]domain.CertificateCandidate, error)
	CandidateByEnrollment(ctx context.Context, tenantID, enrollmentID uuid.UUID) (*domain.CertificateCandidate, error)
	Certificates(ctx context.Context, tenantID uuid.UUID) ([]domain.Certificate, error)
	CertificateForCandidate(ctx context.Context, tenantID uuid.UUID, offeringID, learnerID uuid.UUID) (*domain.Certificate, error)
	Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Certificate, error)
	Insert(ctx context.Context, c *domain.Certificate) error
	Revoke(ctx context.Context, tenantID, id uuid.UUID, at time.Time, reason string) error
	ForLearner(ctx context.Context, tenantID, learnerID uuid.UUID) ([]domain.Certificate, error)
	Verify(ctx context.Context, token string) (*domain.CertificatePublic, error)
}

// Report repo reads scoped measurements and persists export jobs.
type ReportRepo interface {
	Completion(ctx context.Context, tenantID uuid.UUID, branchID *uuid.UUID) (value float64, sample int, err error)
	ScoreMean(ctx context.Context, tenantID uuid.UUID, branchID *uuid.UUID) (value float64, sample int, err error)
	Exports(ctx context.Context, tenantID uuid.UUID) ([]domain.ReportExport, error)
	LockExportRequest(ctx context.Context, tenantID uuid.UUID, definitionID, format string) error
	FindActiveExport(ctx context.Context, tenantID uuid.UUID, definitionID, format string) (*domain.ReportExport, error)
	InsertExport(ctx context.Context, e *domain.ReportExport) error
}

// Member repo resolves tenant-wide announcement audiences.
type MemberRepo interface {
	AudienceCounts(ctx context.Context, tenantID uuid.UUID) (map[string]int, error)
	AudienceUserIDs(ctx context.Context, tenantID uuid.UUID, audience string) ([]uuid.UUID, error)
}

// ---------------------------------------------------------------------------
// Use-case inputs and read models. These are application types: the transport
// maps them to JSON and the postgres adapter maps rows into them.
// ---------------------------------------------------------------------------

// AnnouncementInput is a draft save. Nothing is delivered here.
type AnnouncementInput struct {
	Subject     string
	Body        string
	Audience    string
	ScheduledAt *time.Time
}

// AudienceOption is a server-computed delivery audience.
type AudienceOption struct {
	Value          string
	RecipientCount int
}

// CalendarView is the LR-11 read model.
type CalendarView struct {
	Events    []CalendarEvent
	Draft     *domain.Announcement
	Audiences []AudienceOption
	From      time.Time
	To        time.Time
	TimeZone  string
}

// CertificateRow is one candidate or issued credential in the staff register.
type CertificateRow struct {
	ID                string
	TemplateID        string
	LearnerName       string
	OfferingTitle     string
	BranchName        string
	CompletedAt       *time.Time
	Eligibility       string
	CertificateID     *string
	IssuedAt          *time.Time
	RevokedReason     string
	CompletionPercent int
}

// CertificatesView is the LR-13 read model.
type CertificatesView struct {
	Templates       []domain.CertificateTemplate
	Rows            []CertificateRow
	Counts          map[string]int
	TemplateReady   bool
	IssueBlocked    string
	RevokeNeedsText string
}

// CertificateChangeInput is the single issue/revoke command.
type CertificateChangeInput struct {
	RowID  uuid.UUID
	Intent string
	Reason string
}

// CertificateTemplateInput creates the tenant's certificate authority record.
type CertificateTemplateInput struct {
	Name           string
	Issuer         string
	Criteria       []string
	ValidityMonths int
}

// CertificateChangeResult reports what happened.
type CertificateChangeResult struct {
	CertificateID uuid.UUID
	Status        string
	Message       string
}

// LearnerCertificate is one of the caller's own credentials.
type LearnerCertificate struct {
	ID                string
	CourseTitle       string
	State             string
	IssuedAt          *time.Time
	VerificationToken string
	RevokedReason     string
}

// LearnerPending is an active enrolment without a credential yet.
type LearnerPending struct {
	OfferingID  string
	CourseTitle string
}

// LearnerCertificatesView is the LE-10 read model.
type LearnerCertificatesView struct {
	Certificates []LearnerCertificate
	Pending      []LearnerPending
	Policy       string
}

// QuietHours is the provisional quiet window (ADR-008).
type QuietHours struct {
	From     string
	To       string
	TimeZone string
}

// NotificationsView is the LE-11 read model.
type NotificationsView struct {
	Notifications []domain.Notification
	Preferences   []domain.NotificationPreference
	QuietHours    QuietHours
}

// ReportMeasurement is one computed report value. A nil Value means "not
// measured", never zero.
type ReportMeasurement struct {
	Definition domain.ReportDefinition
	Value      *float64
	Note       string
}

// ReportCatalogView is the RP-01 read model.
type ReportCatalogView struct {
	Definitions  []ReportMeasurement
	From         time.Time
	To           time.Time
	PeriodLabel  string
	BranchScoped bool
}

// ExportJobsView is the RP-02 read model.
type ExportJobsView struct {
	Jobs        []domain.ReportExport
	Definitions []domain.ReportDefinition
}

// ExportRequestResult reports the idempotent queue outcome.
type ExportRequestResult struct {
	JobID        uuid.UUID
	DefinitionID string
	Format       string
	Created      bool
	Status       string
	Message      string
}
