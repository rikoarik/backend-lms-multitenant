package application_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	aiApp "github.com/dexotic/dexotic-lms/internal/ai/application"
	aiDomain "github.com/dexotic/dexotic-lms/internal/ai/domain"
	"github.com/dexotic/dexotic-lms/internal/ai/infrastructure/memory"
	"github.com/dexotic/dexotic-lms/internal/ai/infrastructure/provider"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
)

// immTx runs the callback immediately because the in-memory store needs no
// transaction. It proves the service only depends on the Transactor port.
type immTx struct{}

func (immTx) Do(ctx context.Context, scope db.Scope, fn func(db.Executor) error) error {
	return fn(nil)
}

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

type fakeGate struct {
	on  bool
	err error
}

func (g fakeGate) AIEnabled(ctx context.Context, actorID, tenantID uuid.UUID) (bool, error) {
	return g.on, g.err
}

type fakeQuota struct {
	limit int64
	found bool
	err   error
}

func (q fakeQuota) AIMessageLimit(ctx context.Context, actorID, tenantID uuid.UUID) (int64, bool, error) {
	return q.limit, q.found, q.err
}

// unchangingProvider returns an answer with no citations.
type uncitedProvider struct{}

func (uncitedProvider) Complete(ctx context.Context, in aiApp.ModelRequest) (aiApp.ModelResponse, error) {
	return aiApp.ModelResponse{Text: "unverified answer", InputTokens: 3, OutputTokens: 4}, nil
}

// foreignRetriever deliberately returns content from another tenant to prove
// the service re-checks authorization after the adapter.
type foreignRetriever struct {
	chunk aiApp.Chunk
}

func (f foreignRetriever) AuthorizedChunks(ctx context.Context, actor authn.Actor, access aiApp.WorkspaceAccess, courseID uuid.UUID, query string, limit int) ([]aiApp.Chunk, error) {
	return []aiApp.Chunk{f.chunk}, nil
}

type harness struct {
	store     *memory.Store
	sink      *memory.DraftSink
	retriever *memory.ChunkRetriever
	provider  aiApp.ModelProvider
	gate      aiApp.ModuleGate
	quota     aiApp.QuotaCatalog
	clock     fixedClock
	svc       *aiApp.Service
	tenantID  uuid.UUID
	actorID   uuid.UUID
	access    aiApp.WorkspaceAccess
	actor     authn.Actor
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	tenantID := uuid.New()
	actorID := uuid.New()
	h := &harness{
		store:     memory.NewStore(),
		sink:      memory.NewDraftSink(),
		retriever: memory.NewRetriever(),
		provider:  provider.NewStub(),
		gate:      fakeGate{on: true},
		quota:     fakeQuota{limit: 10, found: true},
		clock:     fixedClock{now: now},
		tenantID:  tenantID,
		actorID:   actorID,
		access: aiApp.WorkspaceAccess{
			TenantID: tenantID, TenantSlug: "acme", TenantName: "Acme",
			Preset: "business", Lifecycle: "active", Role: "admin",
		},
		actor: authn.Actor{UserID: actorID, Email: "admin@example.com"},
	}
	h.seedPolicy(aiDomain.Policy{
		TenantID:      tenantID,
		Enabled:       true,
		AllowedModels: []string{"stub-model"},
		DefaultModel:  "stub-model",
		RetentionDays: 30,
	})
	h.grantConsent(aiDomain.ConsentFeatureTutor, aiDomain.ConsentFeatureAuthoring)
	h.rebuild()
	return h
}

// grantConsent records the actor's own consent directly in the store, so the
// gated tests exercise the service rule without an HTTP round trip.
func (h *harness) grantConsent(features ...string) {
	now := h.clock.now
	for _, feature := range features {
		consent := &aiDomain.Consent{
			ID: uuid.New(), TenantID: h.tenantID, UserID: h.actorID,
			Feature: feature, Granted: true, NoticeVersion: "2026-12-11",
			GrantedAt: &now, UpdatedBy: h.actorID, UpdatedAt: now,
		}
		event := &aiDomain.ConsentEvent{
			ID: uuid.New(), TenantID: h.tenantID, UserID: h.actorID,
			Feature: feature, Granted: true, NoticeVersion: consent.NoticeVersion,
			ActorUserID: h.actorID, OccurredAt: now,
		}
		if err := h.store.For(nil).Consents().Save(context.Background(), consent, event); err != nil {
			panic(err)
		}
	}
}

func (h *harness) rebuild() {
	h.svc = aiApp.NewService(h.store, immTx{}, h.clock, h.gate, h.quota, h.provider, h.retriever, h.sink)
}

func (h *harness) seedPolicy(p aiDomain.Policy) {
	if err := p.Normalize(); err != nil {
		panic(err)
	}
	if err := h.store.For(nil).Policies().Upsert(context.Background(), &p); err != nil {
		panic(err)
	}
}

func (h *harness) seedUsage(status, feature string, userID uuid.UUID) *aiDomain.UsageEvent {
	event := &aiDomain.UsageEvent{
		ID: uuid.New(), TenantID: h.tenantID, UserID: userID,
		Feature: feature, Model: "stub-model", Status: status,
		CreatedAt: h.clock.now.Add(-time.Hour),
	}
	if err := h.store.For(nil).Usage().Insert(context.Background(), event); err != nil {
		panic(err)
	}
	return event
}

func (h *harness) addChunk(courseID uuid.UUID, ref, text string) {
	h.retriever.Add(aiApp.Chunk{
		TenantID: h.tenantID, CourseID: courseID, Ref: ref,
		Title: "Lesson " + ref, Locator: "section-1/lesson-1", Text: text,
	})
}

func codeOf(t *testing.T, err error) apperror.Code {
	t.Helper()
	appErr, ok := apperror.As(err)
	if !ok {
		t.Fatalf("want a typed application error, got %v", err)
	}
	return appErr.Code
}

func TestTutorCapReachedFailsClosed(t *testing.T) {
	h := newHarness(t)
	h.quota = fakeQuota{limit: 1, found: true}
	h.rebuild()
	h.seedUsage(aiDomain.UsageSucceeded, aiDomain.FeatureTutor, h.actorID)
	h.addChunk(uuid.New(), "chunk-1", "Photosynthesis converts light to energy.")

	_, err := h.svc.Tutor(context.Background(), h.actor, h.access, aiApp.TutorRequest{
		CourseID: uuid.New(), Question: "How does photosynthesis work?",
	})
	if codeOf(t, err) != apperror.CodeDenied {
		t.Fatalf("cap reached must return a clear denial, got %v", err)
	}
}

func TestTutorNoPublishedLimitFailsClosed(t *testing.T) {
	h := newHarness(t)
	h.quota = fakeQuota{found: false}
	h.rebuild()

	_, err := h.svc.Tutor(context.Background(), h.actor, h.access, aiApp.TutorRequest{
		CourseID: uuid.New(), Question: "Any question?",
	})
	if codeOf(t, err) != apperror.CodeUnavailable {
		t.Fatalf("missing published limit must fail closed, got %v", err)
	}
}

func TestTutorModelAllowlistEnforced(t *testing.T) {
	h := newHarness(t)
	courseID := uuid.New()
	h.addChunk(courseID, "chunk-1", "Authorized course text.")

	_, err := h.svc.Tutor(context.Background(), h.actor, h.access, aiApp.TutorRequest{
		CourseID: courseID, Question: "Explain the lesson.", Model: "gpt-not-allowed",
	})
	if codeOf(t, err) != apperror.CodeDenied {
		t.Fatalf("model outside allowlist must be denied, got %v", err)
	}
}

func TestTutorDisabledPolicyDenied(t *testing.T) {
	h := newHarness(t)
	h.seedPolicy(aiDomain.Policy{
		TenantID: h.tenantID, Enabled: false,
		AllowedModels: []string{"stub-model"}, DefaultModel: "stub-model",
		RetentionDays: 30,
	})

	_, err := h.svc.Tutor(context.Background(), h.actor, h.access, aiApp.TutorRequest{
		CourseID: uuid.New(), Question: "Explain.",
	})
	if codeOf(t, err) != apperror.CodeDenied {
		t.Fatalf("disabled policy must deny, got %v", err)
	}
}

func TestTutorDisabledModuleDenied(t *testing.T) {
	h := newHarness(t)
	h.gate = fakeGate{on: false}
	h.rebuild()

	_, err := h.svc.Tutor(context.Background(), h.actor, h.access, aiApp.TutorRequest{
		CourseID: uuid.New(), Question: "Explain.",
	})
	if codeOf(t, err) != apperror.CodeDenied {
		t.Fatalf("module gate must deny, got %v", err)
	}
}

func TestTutorRefusesWithoutAuthorizedSources(t *testing.T) {
	h := newHarness(t)
	courseID := uuid.New()

	answer, err := h.svc.Tutor(context.Background(), h.actor, h.access, aiApp.TutorRequest{
		CourseID: courseID, Question: "What is covered in this course?",
	})
	if err != nil {
		t.Fatalf("tutor: %v", err)
	}
	if !answer.Refused || answer.Text != aiDomain.RefusalNoSources {
		t.Fatalf("want honest no-source refusal, got refused=%v text=%q", answer.Refused, answer.Text)
	}
	events := h.store.UsageEvents()
	if len(events) != 1 || events[0].Status != aiDomain.UsageRefused {
		t.Fatalf("want one refused usage event, got %+v", events)
	}
	if h.store.CitationCount() != 0 {
		t.Fatalf("refusal must not store citations, got %d", h.store.CitationCount())
	}
}

func TestTutorRequiresRealCitation(t *testing.T) {
	h := newHarness(t)
	h.provider = uncitedProvider{}
	h.rebuild()
	courseID := uuid.New()
	h.addChunk(courseID, "chunk-1", "Authorized course text about the topic.")

	answer, err := h.svc.Tutor(context.Background(), h.actor, h.access, aiApp.TutorRequest{
		CourseID: courseID, Question: "Explain the topic.",
	})
	if err != nil {
		t.Fatalf("tutor: %v", err)
	}
	if !answer.Refused || answer.Text != aiDomain.RefusalUncited {
		t.Fatalf("uncited answer must be refused, got refused=%v text=%q", answer.Refused, answer.Text)
	}
	if h.store.CitationCount() != 0 {
		t.Fatalf("uncited answer must not store citations, got %d", h.store.CitationCount())
	}
}

func TestTutorGroundedAnswerStoresCitations(t *testing.T) {
	h := newHarness(t)
	courseID := uuid.New()
	h.addChunk(courseID, "chunk-1", "Grounded lesson content for the learner.")
	h.addChunk(courseID, "chunk-2", "Supporting content for the same lesson.")

	answer, err := h.svc.Tutor(context.Background(), h.actor, h.access, aiApp.TutorRequest{
		CourseID: courseID, Question: "What does the lesson cover?",
	})
	if err != nil {
		t.Fatalf("tutor: %v", err)
	}
	if answer.Refused {
		t.Fatalf("grounded answer should not be refused: %q", answer.Text)
	}
	if len(answer.Citations) != 2 {
		t.Fatalf("want two citations, got %d", len(answer.Citations))
	}
	if h.store.CitationCount() != 2 {
		t.Fatalf("want two stored citations, got %d", h.store.CitationCount())
	}
	if answer.Remaining == nil || *answer.Remaining != 9 {
		t.Fatalf("want remaining 9, got %v", answer.Remaining)
	}
}

func TestTutorRejectsCrossTenantRetrieval(t *testing.T) {
	h := newHarness(t)
	foreignTenant := uuid.New()
	h.retriever = nil
	h.rebuild()
	h.svc = aiApp.NewService(h.store, immTx{}, h.clock, h.gate, h.quota, h.provider,
		foreignRetriever{chunk: aiApp.Chunk{
			TenantID: foreignTenant, CourseID: uuid.New(), Ref: "leak",
			Text: "other tenant secret",
		}}, h.sink)

	_, err := h.svc.Tutor(context.Background(), h.actor, h.access, aiApp.TutorRequest{
		CourseID: uuid.New(), Question: "Show me other tenants' content.",
	})
	if codeOf(t, err) != apperror.CodeDenied {
		t.Fatalf("cross-tenant retrieval must be denied, got %v", err)
	}
	if h.store.UsageCount() != 0 {
		t.Fatalf("denied request must not append usage, got %d", h.store.UsageCount())
	}
}

func TestTutorRequiresConfiguredPorts(t *testing.T) {
	h := newHarness(t)
	courseID := uuid.New()
	h.addChunk(courseID, "chunk-1", "Authorized content.")
	h.svc = aiApp.NewService(h.store, immTx{}, h.clock, h.gate, h.quota, nil, h.retriever, h.sink)

	_, err := h.svc.Tutor(context.Background(), h.actor, h.access, aiApp.TutorRequest{
		CourseID: courseID, Question: "Question",
	})
	if codeOf(t, err) != apperror.CodeUnavailable {
		t.Fatalf("missing provider must be unavailable, got %v", err)
	}
}

func TestAuthorCourseDraftWritesDraftOnly(t *testing.T) {
	h := newHarness(t)
	result, err := h.svc.AuthorCourseDraft(context.Background(), h.actor, h.access, aiApp.CourseDraftRequest{
		Brief: "A short module on safe password handling.", Locale: "id",
	})
	if err != nil {
		t.Fatalf("author: %v", err)
	}
	if result.Status != "draft" {
		t.Fatalf("AI may only write drafts, got status %q", result.Status)
	}
	if result.DraftID == uuid.Nil || result.UsageEventID == uuid.Nil {
		t.Fatalf("draft and usage ids are required: %+v", result)
	}
	if len(h.sink.Courses) != 1 {
		t.Fatalf("want one recorded course draft, got %d", len(h.sink.Courses))
	}
	if h.sink.Courses[0].Title == "" {
		t.Fatal("recorded draft lost its title")
	}
	events := h.store.UsageEvents()
	if len(events) != 1 || events[0].Feature != aiDomain.FeatureCourseDraft || events[0].Status != aiDomain.UsageSucceeded {
		t.Fatalf("want one succeeded course_draft usage event, got %+v", events)
	}
}

func TestAuthorQuestionDraftWritesDraftOnly(t *testing.T) {
	h := newHarness(t)
	result, err := h.svc.AuthorQuestionDraft(context.Background(), h.actor, h.access, aiApp.QuestionDraftRequest{
		Brief: "Which practice prevents credential theft?", Kind: "single_choice",
		Difficulty: "easy", Subject: "security",
	})
	if err != nil {
		t.Fatalf("author: %v", err)
	}
	if result.Status != "draft" {
		t.Fatalf("AI may only write drafts, got status %q", result.Status)
	}
	if len(h.sink.Questions) != 1 {
		t.Fatalf("want one recorded question draft, got %d", len(h.sink.Questions))
	}
	if h.sink.Questions[0].Kind != "single_choice" {
		t.Fatalf("draft kind lost: %q", h.sink.Questions[0].Kind)
	}
}

func TestAuthorRequiresAuthorRole(t *testing.T) {
	h := newHarness(t)
	learner := h.access
	learner.Role = "learner"

	_, err := h.svc.AuthorCourseDraft(context.Background(), h.actor, learner, aiApp.CourseDraftRequest{Brief: "x"})
	if codeOf(t, err) != apperror.CodeDenied {
		t.Fatalf("learners cannot author, got %v", err)
	}
}

func TestPolicyUpdateValidation(t *testing.T) {
	h := newHarness(t)
	cases := []struct {
		name string
		in   aiApp.PolicyInput
	}{
		{"enabled without models", aiApp.PolicyInput{Enabled: true, RetentionDays: 30}},
		{"default outside allowlist", aiApp.PolicyInput{
			Enabled: true, AllowedModels: []string{"stub-model"}, DefaultModel: "other", RetentionDays: 30,
		}},
		{"retention below bounds", aiApp.PolicyInput{
			Enabled: true, AllowedModels: []string{"stub-model"}, DefaultModel: "stub-model", RetentionDays: -5,
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := h.svc.UpdatePolicy(context.Background(), h.actor, h.access, tc.in); codeOf(t, err) != apperror.CodeValidation {
				t.Fatalf("want validation, got %v", err)
			}
		})
	}
}

func TestPolicyUpdatePersistsAllowlist(t *testing.T) {
	h := newHarness(t)
	updated, err := h.svc.UpdatePolicy(context.Background(), h.actor, h.access, aiApp.PolicyInput{
		Enabled: true, AllowedModels: []string{"stub-model", "stub-model", "alt-model"},
		DefaultModel: "alt-model", RetentionDays: 90,
		TutorInstructions: "Answer only from course material.",
	})
	if err != nil {
		t.Fatalf("update policy: %v", err)
	}
	if len(updated.AllowedModels) != 2 {
		t.Fatalf("allowlist was not deduplicated: %v", updated.AllowedModels)
	}
	if updated.DefaultModel != "alt-model" || updated.RetentionDays != 90 {
		t.Fatalf("policy did not persist: %+v", updated)
	}
	read, err := h.svc.Policy(context.Background(), h.actor, h.access)
	if err != nil {
		t.Fatalf("read policy: %v", err)
	}
	if !read.Enabled || read.DefaultModel != "alt-model" || read.RetentionDays != 90 {
		t.Fatalf("policy read did not match write: %+v", read)
	}
}

func TestPolicyRequiresAdmin(t *testing.T) {
	h := newHarness(t)
	instructor := h.access
	instructor.Role = "instructor"
	if _, err := h.svc.Policy(context.Background(), h.actor, instructor); codeOf(t, err) != apperror.CodeDenied {
		t.Fatalf("instructor must not read policy, got %v", err)
	}
}

func TestUsageViewReportsCap(t *testing.T) {
	h := newHarness(t)
	h.quota = fakeQuota{limit: 5, found: true}
	h.rebuild()
	h.seedUsage(aiDomain.UsageSucceeded, aiDomain.FeatureTutor, h.actorID)
	h.seedUsage(aiDomain.UsageRefused, aiDomain.FeatureTutor, h.actorID)

	view, err := h.svc.Usage(context.Background(), h.actor, h.access)
	if err != nil {
		t.Fatalf("usage: %v", err)
	}
	if view.Used != 1 || view.Limit == nil || *view.Limit != 5 || view.Remaining == nil || *view.Remaining != 4 {
		t.Fatalf("unexpected usage view: %+v", view)
	}
	if view.Refused != 1 {
		t.Fatalf("want one refused event counted, got %d", view.Refused)
	}
	if view.ByFeature[aiDomain.FeatureTutor] != 1 {
		t.Fatalf("want tutor feature count 1, got %v", view.ByFeature)
	}
	if !view.PolicyEnabled || view.RetentionDays != 30 {
		t.Fatalf("usage view must expose policy state: %+v", view)
	}
}

func TestFeedbackRequiresOwnedAnswer(t *testing.T) {
	h := newHarness(t)
	otherUser := uuid.New()
	event := h.seedUsage(aiDomain.UsageSucceeded, aiDomain.FeatureTutor, otherUser)

	err := h.svc.Feedback(context.Background(), h.actor, h.access, aiApp.FeedbackInput{
		UsageEventID: event.ID, Helpful: true,
	})
	if codeOf(t, err) != apperror.CodeNotFound {
		t.Fatalf("rating another user's answer must be denied as not found, got %v", err)
	}
	if h.store.FeedbackCount() != 0 {
		t.Fatalf("rejected feedback must not be stored")
	}
}

func TestFeedbackRecordsOwnedAnswerOnce(t *testing.T) {
	h := newHarness(t)
	event := h.seedUsage(aiDomain.UsageSucceeded, aiDomain.FeatureTutor, h.actorID)
	in := aiApp.FeedbackInput{UsageEventID: event.ID, Helpful: false, Comment: "  wrong citation  "}
	if err := h.svc.Feedback(context.Background(), h.actor, h.access, in); err != nil {
		t.Fatalf("feedback: %v", err)
	}
	if h.store.FeedbackCount() != 1 {
		t.Fatalf("want one feedback row, got %d", h.store.FeedbackCount())
	}
	if err := h.svc.Feedback(context.Background(), h.actor, h.access, in); codeOf(t, err) != apperror.CodeConflict {
		t.Fatalf("duplicate feedback must conflict, got %v", err)
	}
}

func TestTutorRequiresCourseAndQuestion(t *testing.T) {
	h := newHarness(t)
	if _, err := h.svc.Tutor(context.Background(), h.actor, h.access, aiApp.TutorRequest{Question: "q"}); codeOf(t, err) != apperror.CodeValidation {
		t.Fatalf("missing course must be validation, got %v", err)
	}
	if _, err := h.svc.Tutor(context.Background(), h.actor, h.access, aiApp.TutorRequest{CourseID: uuid.New()}); codeOf(t, err) != apperror.CodeValidation {
		t.Fatalf("missing question must be validation, got %v", err)
	}
}

func TestAuthorRequiresBrief(t *testing.T) {
	h := newHarness(t)
	_, err := h.svc.AuthorCourseDraft(context.Background(), h.actor, h.access, aiApp.CourseDraftRequest{Brief: "   "})
	if codeOf(t, err) != apperror.CodeValidation {
		t.Fatalf("blank brief must be validation, got %v", err)
	}
}

func TestProviderUnavailableFailsClosed(t *testing.T) {
	h := newHarness(t)
	h.provider = provider.NewUnavailable()
	h.rebuild()

	_, err := h.svc.AuthorCourseDraft(context.Background(), h.actor, h.access, aiApp.CourseDraftRequest{Brief: "Draft this."})
	if codeOf(t, err) != apperror.CodeUnavailable {
		t.Fatalf("unselected provider must fail closed, got %v", err)
	}
	if !strings.Contains(err.Error(), "G1") {
		t.Fatalf("fail-closed message should name the pending gate, got %q", err.Error())
	}
}

func TestTutorRequiresPerFeatureConsent(t *testing.T) {
	h := newHarness(t)
	courseID := uuid.New()
	h.addChunk(courseID, "chunk-1", "Authorized lesson text.")

	// Withdrawing the tutor consent disables only the tutor.
	if _, err := h.svc.SetConsent(context.Background(), h.actor, h.access, aiApp.ConsentInput{
		Feature: aiDomain.ConsentFeatureTutor, Granted: false, NoticeVersion: "2026-12-11",
	}); err != nil {
		t.Fatalf("withdraw tutor consent: %v", err)
	}
	_, err := h.svc.Tutor(context.Background(), h.actor, h.access, aiApp.TutorRequest{
		CourseID: courseID, Question: "What does the lesson cover?",
	})
	if codeOf(t, err) != apperror.CodeDenied {
		t.Fatalf("tutor without consent: got %v, want denied", err)
	}
	if !strings.Contains(err.Error(), "consent") {
		t.Fatalf("denial must name consent: %v", err)
	}

	// Authoring consent is a separate decision and still allows a draft.
	if _, err := h.svc.AuthorCourseDraft(context.Background(), h.actor, h.access, aiApp.CourseDraftRequest{
		Brief: "Introduce fractions", Locale: "en",
	}); err != nil {
		t.Fatalf("authoring with its own consent: %v", err)
	}
}

func TestConsentWithdrawalAppendsEvidence(t *testing.T) {
	h := newHarness(t)
	if _, err := h.svc.SetConsent(context.Background(), h.actor, h.access, aiApp.ConsentInput{
		Feature: aiDomain.ConsentFeatureAuthoring, Granted: false, NoticeVersion: "2026-12-11",
	}); err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	events, err := h.store.For(nil).Consents().Events(context.Background(), h.tenantID, h.actorID)
	if err != nil {
		t.Fatalf("events: %v", err)
	}
	// The harness grants both features, so the withdrawal is the third event.
	if len(events) != 3 {
		t.Fatalf("events = %d, want 3", len(events))
	}
	last := events[len(events)-1]
	if last.Feature != aiDomain.ConsentFeatureAuthoring || last.Granted {
		t.Fatalf("last event = %#v", last)
	}
	if last.ActorUserID != h.actorID {
		t.Fatalf("event actor = %s, want %s", last.ActorUserID, h.actorID)
	}

	consents, err := h.svc.Consents(context.Background(), h.actor, h.access)
	if err != nil {
		t.Fatalf("consents: %v", err)
	}
	for _, c := range consents {
		if c.Feature == aiDomain.ConsentFeatureAuthoring && c.Granted {
			t.Fatalf("authoring consent still granted: %#v", c)
		}
	}
}
