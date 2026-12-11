// Package memory provides deterministic in-memory adapters for AI unit and
// transport tests. It is not wired into the production composition root.
package memory

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	aiApp "github.com/dexotic/dexotic-lms/backend/internal/ai/application"
	aiDomain "github.com/dexotic/dexotic-lms/backend/internal/ai/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// Store is a concurrency-safe in-memory tenant repository.
type Store struct {
	mu        sync.Mutex
	policies  map[uuid.UUID]*aiDomain.Policy
	usage     []*aiDomain.UsageEvent
	citations []aiDomain.Citation
	feedback  []aiDomain.Feedback
}

// NewStore builds an empty store.
func NewStore() *Store {
	return &Store{policies: map[uuid.UUID]*aiDomain.Policy{}}
}

// For implements application.RepoFactory.
func (s *Store) For(exec db.Executor) aiApp.Repos { return &bound{store: s} }

type bound struct{ store *Store }

func (b *bound) Policies() aiApp.PolicyRepo    { return &policyRepo{store: b.store} }
func (b *bound) Usage() aiApp.UsageRepo        { return &usageRepo{store: b.store} }
func (b *bound) Citations() aiApp.CitationRepo { return &citationRepo{store: b.store} }
func (b *bound) Feedback() aiApp.FeedbackRepo  { return &feedbackRepo{store: b.store} }

type policyRepo struct{ store *Store }

func clonePolicy(p *aiDomain.Policy) *aiDomain.Policy {
	if p == nil {
		return nil
	}
	out := *p
	out.AllowedModels = append([]string(nil), p.AllowedModels...)
	return &out
}

func (r *policyRepo) Get(ctx context.Context, tenantID uuid.UUID) (*aiDomain.Policy, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	return clonePolicy(r.store.policies[tenantID]), nil
}

func (r *policyRepo) Upsert(ctx context.Context, p *aiDomain.Policy) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	r.store.policies[p.TenantID] = clonePolicy(p)
	return nil
}

func (r *policyRepo) UpdateRetention(_ context.Context, p aiDomain.Policy) (aiDomain.Policy, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	if existing := r.store.policies[p.TenantID]; existing != nil {
		existing.RetentionDays, existing.UpdatedBy, existing.UpdatedAt = p.RetentionDays, p.UpdatedBy, p.UpdatedAt
		return *clonePolicy(existing), nil
	}
	r.store.policies[p.TenantID] = clonePolicy(&p)
	return p, nil
}

type usageRepo struct{ store *Store }

func (r *usageRepo) Insert(ctx context.Context, e *aiDomain.UsageEvent) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	copy := *e
	r.store.usage = append(r.store.usage, &copy)
	return nil
}

func (r *usageRepo) Summary(ctx context.Context, tenantID uuid.UUID, from, to time.Time) (aiApp.UsageSummary, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	out := aiApp.UsageSummary{ByFeature: map[string]int{}}
	for _, event := range r.store.usage {
		if event.TenantID != tenantID || event.CreatedAt.Before(from) || !event.CreatedAt.Before(to) {
			continue
		}
		switch event.Status {
		case aiDomain.UsageSucceeded:
			out.Succeeded++
			out.ByFeature[event.Feature]++
		case aiDomain.UsageRefused:
			out.Refused++
		}
	}
	return out, nil
}

func (r *usageRepo) GetForUser(ctx context.Context, tenantID, userID, id uuid.UUID) (*aiDomain.UsageEvent, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	for _, event := range r.store.usage {
		if event.TenantID == tenantID && event.UserID == userID && event.ID == id {
			copy := *event
			return &copy, nil
		}
	}
	return nil, apperror.New(apperror.CodeNotFound, "usage event not found")
}

type citationRepo struct{ store *Store }

func (r *citationRepo) InsertMany(ctx context.Context, tenantID uuid.UUID, citations []aiDomain.Citation) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	for _, citation := range citations {
		if citation.TenantID != tenantID {
			return apperror.New(apperror.CodeDenied, "citation belongs to another tenant")
		}
		r.store.citations = append(r.store.citations, citation)
	}
	return nil
}

func (r *citationRepo) ListForEvent(ctx context.Context, tenantID, usageEventID uuid.UUID) ([]aiDomain.Citation, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	var out []aiDomain.Citation
	for _, citation := range r.store.citations {
		if citation.TenantID == tenantID && citation.UsageEventID == usageEventID {
			out = append(out, citation)
		}
	}
	return out, nil
}

type feedbackRepo struct{ store *Store }

func (r *feedbackRepo) Insert(ctx context.Context, f *aiDomain.Feedback) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()
	for _, existing := range r.store.feedback {
		if existing.TenantID == f.TenantID && existing.UsageEventID == f.UsageEventID && existing.UserID == f.UserID {
			return apperror.New(apperror.CodeConflict, "feedback already recorded for this answer")
		}
	}
	r.store.feedback = append(r.store.feedback, *f)
	return nil
}

// CitationCount is a test helper.
func (s *Store) CitationCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.citations)
}

// FeedbackCount is a test helper.
func (s *Store) FeedbackCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.feedback)
}

// UsageCount is a test helper.
func (s *Store) UsageCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.usage)
}

// UsageEvents returns a copy of the append-only event log for assertions.
func (s *Store) UsageEvents() []aiDomain.UsageEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]aiDomain.UsageEvent, 0, len(s.usage))
	for _, event := range s.usage {
		out = append(out, *event)
	}
	return out
}

// ChunkRetriever returns only chunks matching the requested tenant and course.
type ChunkRetriever struct {
	mu     sync.Mutex
	chunks []aiApp.Chunk
}

// NewRetriever builds an empty deterministic retriever.
func NewRetriever() *ChunkRetriever { return &ChunkRetriever{} }

// Add appends authorized chunks to the corpus.
func (r *ChunkRetriever) Add(chunks ...aiApp.Chunk) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.chunks = append(r.chunks, chunks...)
}

// AuthorizedChunks filters by tenant and course, returning at most limit rows.
func (r *ChunkRetriever) AuthorizedChunks(ctx context.Context, actor authn.Actor, access aiApp.WorkspaceAccess, courseID uuid.UUID, query string, limit int) ([]aiApp.Chunk, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]aiApp.Chunk, 0, limit)
	for _, chunk := range r.chunks {
		if chunk.TenantID != access.TenantID || chunk.CourseID != courseID {
			continue
		}
		out = append(out, chunk)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}

// DraftSink records drafts without publishing anything.
type DraftSink struct {
	mu        sync.Mutex
	Courses   []aiDomain.CourseDraft
	Questions []aiDomain.QuestionDraft
}

// NewDraftSink builds an empty recording sink.
func NewDraftSink() *DraftSink { return &DraftSink{} }

// SaveCourseDraft records one course draft and returns a new id.
func (s *DraftSink) SaveCourseDraft(ctx context.Context, actor authn.Actor, access aiApp.WorkspaceAccess, draft aiDomain.CourseDraft) (uuid.UUID, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Courses = append(s.Courses, draft)
	return uuid.New(), nil
}

// SaveQuestionDraft records one question draft and returns a new id.
func (s *DraftSink) SaveQuestionDraft(ctx context.Context, actor authn.Actor, access aiApp.WorkspaceAccess, draft aiDomain.QuestionDraft) (uuid.UUID, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Questions = append(s.Questions, draft)
	return uuid.New(), nil
}

// HasPublishMethod is intentionally absent: the sink only writes drafts.

// MatchesKeyword is a small helper used by tests to assert retrieval filters.
func MatchesKeyword(text, query string) bool {
	return strings.Contains(strings.ToLower(text), strings.ToLower(strings.TrimSpace(query)))
}
