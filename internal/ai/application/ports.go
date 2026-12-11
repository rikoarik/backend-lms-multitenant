package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/ai/domain"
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

// ModuleGate checks the effective AI entitlement (module key "ai"). A missing
// resolver fails closed.
type ModuleGate interface {
	AIEnabled(ctx context.Context, actorID, tenantID uuid.UUID) (bool, error)
}

// QuotaCatalog reads the published `ai_messages` plan limit. found=false means
// no ceiling has been published; the service then fails closed rather than
// inventing a number, because AI has variable provider cost.
type QuotaCatalog interface {
	AIMessageLimit(ctx context.Context, actorID, tenantID uuid.UUID) (limit int64, found bool, err error)
}

// ModelRequest is the provider-neutral completion request. It carries tenant
// policy instructions and only chunks the retriever already authorized.
type ModelRequest struct {
	Feature         string
	Model           string
	Instructions    string
	Prompt          string
	Chunks          []Chunk
	Locale          string
	QuestionKind    string
	Difficulty      string
	Subject         string
	MaxOutputTokens int
}

// Chunk is one authorized content fragment returned by the retriever. The
// service re-checks tenant and course before using it.
type Chunk struct {
	TenantID uuid.UUID
	CourseID uuid.UUID
	LessonID *uuid.UUID
	Ref      string
	Title    string
	Locator  string
	Text     string
}

// CitationRef is a provider-proposed citation by chunk reference.
type CitationRef struct {
	ChunkRef string
}

// ModelResponse is the provider-neutral completion result. CourseDraft and
// QuestionDraft are only set for the matching authoring feature.
type ModelResponse struct {
	Text          string
	Citations     []CitationRef
	CourseDraft   *domain.CourseDraft
	QuestionDraft *domain.QuestionDraft
	InputTokens   int
	OutputTokens  int
}

// ModelProvider is the only model boundary. A real provider adapter must fail
// closed until G1 selects a vendor; a deterministic stub is used in tests.
type ModelProvider interface {
	Complete(ctx context.Context, in ModelRequest) (ModelResponse, error)
}

// ContentRetriever must return only content authorized for the actor, tenant
// and course. The adapter owns enrollment checks; the service additionally
// rejects any chunk that names a different tenant or course.
type ContentRetriever interface {
	AuthorizedChunks(ctx context.Context, actor authn.Actor, access WorkspaceAccess, courseID uuid.UUID, query string, limit int) ([]Chunk, error)
}

// DraftSink writes an AI-authored course or question as a draft through the
// owning module (learning/assessment). It has no publish method by design.
type DraftSink interface {
	SaveCourseDraft(ctx context.Context, actor authn.Actor, access WorkspaceAccess, draft domain.CourseDraft) (uuid.UUID, error)
	SaveQuestionDraft(ctx context.Context, actor authn.Actor, access WorkspaceAccess, draft domain.QuestionDraft) (uuid.UUID, error)
}

// RepoFactory binds repositories to a scoped executor.
type RepoFactory interface {
	For(exec db.Executor) Repos
}

// Repos groups tenant repositories.
type Repos interface {
	Policies() PolicyRepo
	Usage() UsageRepo
	Citations() CitationRepo
	Feedback() FeedbackRepo
	Consents() ConsentRepo
}

// ConsentRepo reads and writes per-user AI consent and its append-only events.
type ConsentRepo interface {
	List(ctx context.Context, tenantID, userID uuid.UUID) ([]domain.Consent, error)
	// Save upserts the current row and appends the matching event atomically.
	Save(ctx context.Context, c *domain.Consent, event *domain.ConsentEvent) error
	Events(ctx context.Context, tenantID, userID uuid.UUID) ([]domain.ConsentEvent, error)
}

// PolicyRepo reads and writes the tenant policy.
type PolicyRepo interface {
	Get(ctx context.Context, tenantID uuid.UUID) (*domain.Policy, error)
	Upsert(ctx context.Context, p *domain.Policy) error
	UpdateRetention(ctx context.Context, p domain.Policy) (domain.Policy, error)
}

// UsageSummary is the period aggregate used for quota and the usage screen.
type UsageSummary struct {
	Succeeded int
	Refused   int
	ByFeature map[string]int
}

// UsageRepo appends metered events and reads scoped aggregates.
type UsageRepo interface {
	Insert(ctx context.Context, e *domain.UsageEvent) error
	Summary(ctx context.Context, tenantID uuid.UUID, from, to time.Time) (UsageSummary, error)
	GetForUser(ctx context.Context, tenantID, userID, id uuid.UUID) (*domain.UsageEvent, error)
}

// CitationRepo appends and reads grounded citations.
type CitationRepo interface {
	InsertMany(ctx context.Context, tenantID uuid.UUID, citations []domain.Citation) error
	ListForEvent(ctx context.Context, tenantID, usageEventID uuid.UUID) ([]domain.Citation, error)
}

// FeedbackRepo appends answer feedback.
type FeedbackRepo interface {
	Insert(ctx context.Context, f *domain.Feedback) error
}

// PolicyInput is a full policy replacement.
// ConsentInput records the actor's own decision for one AI feature.
type ConsentInput struct {
	Feature       string
	Granted       bool
	NoticeVersion string
}

type PolicyInput struct {
	Enabled               bool
	AllowedModels         []string
	DefaultModel          string
	RetentionDays         int
	TutorInstructions     string
	AuthoringInstructions string
}

// CourseDraftRequest starts an AI authoring draft. The owning module decides
// which course/section a saved draft belongs to; the AI port only writes draft
// content.
type CourseDraftRequest struct {
	Brief  string
	Locale string
	Model  string
}

// QuestionDraftRequest starts an AI question draft.
type QuestionDraftRequest struct {
	Brief      string
	Kind       string
	Difficulty string
	Subject    string
	Model      string
}

// TutorRequest is one grounded learner question.
type TutorRequest struct {
	CourseID uuid.UUID
	Question string
	Model    string
}

// CitationView is the transport-safe citation projection.
type CitationView struct {
	ChunkRef      string
	SourceTitle   string
	SourceLocator string
	Quote         string
}

// TutorAnswer is a grounded answer or an explicit refusal.
type TutorAnswer struct {
	Text         string
	Refused      bool
	Model        string
	UsageEventID uuid.UUID
	Citations    []CitationView
	Remaining    *int64
}

// DraftResult reports a draft write. It can never report published state.
type DraftResult struct {
	DraftID      uuid.UUID
	Status       string
	Model        string
	UsageEventID uuid.UUID
	Remaining    *int64
}

// UsageView is the tenant usage and cap status.
type UsageView struct {
	PeriodStart   time.Time
	PeriodEnd     time.Time
	Limit         *int64
	Used          int
	Remaining     *int64
	ByFeature     map[string]int
	Refused       int
	RetentionDays int
	PolicyEnabled bool
}

// FeedbackInput is one rating for an answer the caller owns.
type FeedbackInput struct {
	UsageEventID uuid.UUID
	Helpful      bool
	Comment      string
}
