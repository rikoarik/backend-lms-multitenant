package application

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/ai/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
)

// Service implements the WP09 AI policy, authoring, tutor, usage and feedback
// use cases. Business rules live here and in the domain package; handlers only
// decode input and map results. AI never publishes, grades, bills or grants
// permission because no such port exists.
type Service struct {
	repos     RepoFactory
	tx        Transactor
	clock     Clock
	gate      ModuleGate
	quota     QuotaCatalog
	provider  ModelProvider
	retriever ContentRetriever
	drafts    DraftSink
}

// NewService wires the AI service.
func NewService(repos RepoFactory, tx Transactor, clock Clock, gate ModuleGate, quota QuotaCatalog, provider ModelProvider, retriever ContentRetriever, drafts DraftSink) *Service {
	return &Service{repos: repos, tx: tx, clock: clock, gate: gate, quota: quota, provider: provider, retriever: retriever, drafts: drafts}
}

// ensureAI enforces the effective AI module entitlement before any tenant
// action. A missing resolver fails closed rather than granting access.
func (s *Service) ensureAI(ctx context.Context, actor authn.Actor, access WorkspaceAccess) error {
	if s.gate == nil {
		return apperror.New(apperror.CodeUnavailable, "the AI entitlement resolver is not configured")
	}
	on, err := s.gate.AIEnabled(ctx, actor.UserID, access.TenantID)
	if err != nil {
		return err
	}
	if !on {
		return apperror.New(apperror.CodeDenied, "the AI module is not enabled for this workspace")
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

func validation(err error) error {
	if msg, ok := domain.ValidationMessage(err); ok {
		return apperror.New(apperror.CodeValidation, msg)
	}
	return err
}

// MonthWindow is the UTC calendar-month usage period. Billing periods are not
// modelled yet; the plan limit is a monthly message cap (provisional).
func MonthWindow(now time.Time) (time.Time, time.Time) {
	utc := now.UTC()
	start := time.Date(utc.Year(), utc.Month(), 1, 0, 0, 0, 0, time.UTC)
	return start, start.AddDate(0, 1, 0)
}

func (s *Service) loadPolicy(ctx context.Context, exec db.Executor, tenantID uuid.UUID) (domain.Policy, error) {
	stored, err := s.repos.For(exec).Policies().Get(ctx, tenantID)
	if err != nil {
		return domain.Policy{}, err
	}
	if stored == nil {
		return domain.DefaultPolicy(tenantID), nil
	}
	return *stored, nil
}

// preflight resolves the effective policy, model and remaining cap for a
// metered request. It fails closed when no ceiling is published because AI has
// variable provider cost and must never become unbounded by omission.
type preflight struct {
	policy    domain.Policy
	model     string
	limit     int64
	used      int
	remaining int64
}

func (s *Service) preflight(
	ctx context.Context, actor authn.Actor, access WorkspaceAccess, feature, requestedModel string,
) (preflight, error) {
	if err := s.ensureAI(ctx, actor, access); err != nil {
		return preflight{}, err
	}
	if s.quota == nil {
		return preflight{}, apperror.New(apperror.CodeUnavailable, "the AI usage catalog is not configured")
	}
	from, to := MonthWindow(s.now())
	var policy domain.Policy
	var used int
	var consentGranted bool
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		p, err := s.loadPolicy(ctx, exec, access.TenantID)
		if err != nil {
			return err
		}
		summary, err := s.repos.For(exec).Usage().Summary(ctx, access.TenantID, from, to)
		if err != nil {
			return err
		}
		granted, err := s.consentGranted(ctx, exec, access.TenantID, actor.UserID, feature)
		if err != nil {
			return err
		}
		consentGranted = granted
		policy = p
		used = summary.Succeeded
		return nil
	})
	if err != nil {
		return preflight{}, err
	}
	if !policy.Enabled {
		return preflight{}, apperror.New(apperror.CodeDenied, "AI is disabled by the tenant policy")
	}
	model, ok := policy.ResolveModel(requestedModel)
	if !ok {
		return preflight{}, apperror.New(apperror.CodeDenied, "the requested model is not in the tenant allowlist")
	}
	// The tenant switch and the model allowlist are reported before the user's
	// own consent, so a disabled policy never masquerades as a consent problem.
	if !consentGranted {
		return preflight{}, apperror.New(apperror.CodeDenied,
			"AI requires your consent for this feature; grant it in AI settings")
	}
	limit, found, err := s.quota.AIMessageLimit(ctx, actor.UserID, access.TenantID)
	if err != nil {
		return preflight{}, err
	}
	if !found {
		return preflight{}, apperror.New(apperror.CodeUnavailable, "no AI message limit is published for this plan")
	}
	if limit <= 0 || int64(used) >= limit {
		return preflight{}, apperror.New(apperror.CodeDenied, "the workspace AI message cap for this period has been reached")
	}
	return preflight{policy: policy, model: model, limit: limit, used: used, remaining: limit - int64(used)}, nil
}

// Policy returns the tenant AI policy. A missing row is the fail-closed default.
func (s *Service) Policy(ctx context.Context, actor authn.Actor, access WorkspaceAccess) (domain.Policy, error) {
	if !domain.CanManagePolicy(access.Role) {
		return domain.Policy{}, apperror.New(apperror.CodeDenied, "AI policy requires a tenant administrator grant")
	}
	if err := s.ensureAI(ctx, actor, access); err != nil {
		return domain.Policy{}, err
	}
	var policy domain.Policy
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		p, err := s.loadPolicy(ctx, exec, access.TenantID)
		if err != nil {
			return err
		}
		policy = p
		return nil
	})
	if err != nil {
		return domain.Policy{}, err
	}
	return policy, nil
}

// UpdatePolicy replaces the tenant AI policy. It never stores a provider key.
func (s *Service) UpdatePolicy(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in PolicyInput) (domain.Policy, error) {
	if !domain.CanManagePolicy(access.Role) {
		return domain.Policy{}, apperror.New(apperror.CodeDenied, "AI policy requires a tenant administrator grant")
	}
	if err := s.ensureAI(ctx, actor, access); err != nil {
		return domain.Policy{}, err
	}
	now := s.now()
	policy := &domain.Policy{
		ID:                    uuid.New(),
		TenantID:              access.TenantID,
		Enabled:               in.Enabled,
		AllowedModels:         append([]string(nil), in.AllowedModels...),
		DefaultModel:          in.DefaultModel,
		RetentionDays:         in.RetentionDays,
		TutorInstructions:     in.TutorInstructions,
		AuthoringInstructions: in.AuthoringInstructions,
		UpdatedBy:             &actor.UserID,
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	if err := policy.Normalize(); err != nil {
		return domain.Policy{}, validation(err)
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		existing, err := s.repos.For(exec).Policies().Get(ctx, access.TenantID)
		if err != nil {
			return err
		}
		if existing != nil {
			policy.ID = existing.ID
			policy.CreatedAt = existing.CreatedAt
		}
		policy.UpdatedAt = now
		return s.repos.For(exec).Policies().Upsert(ctx, policy)
	})
	if err != nil {
		return domain.Policy{}, err
	}
	return *policy, nil
}

func (s *Service) UpdateRetention(ctx context.Context, actor authn.Actor, access WorkspaceAccess, days int) (domain.Policy, error) {
	if !domain.CanManagePolicy(access.Role) {
		return domain.Policy{}, apperror.New(apperror.CodeDenied, "AI policy requires a tenant administrator grant")
	}
	if err := s.ensureAI(ctx, actor, access); err != nil {
		return domain.Policy{}, err
	}
	if days < 1 || days > domain.MaxRetentionDays {
		return domain.Policy{}, apperror.New(apperror.CodeValidation, "retentionDays must be between 1 and 3650")
	}
	policy := domain.DefaultPolicy(access.TenantID)
	policy.ID = uuid.New()
	policy.RetentionDays = days
	policy.UpdatedBy = &actor.UserID
	policy.UpdatedAt = s.now()
	policy.CreatedAt = policy.UpdatedAt
	var saved domain.Policy
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		var err error
		saved, err = s.repos.For(exec).Policies().UpdateRetention(ctx, policy)
		return err
	})
	if err != nil {
		return domain.Policy{}, err
	}
	return saved, nil
}

func (s *Service) recordUsage(ctx context.Context, actor authn.Actor, access WorkspaceAccess, feature, model, status string, inputTokens, outputTokens int) (*domain.UsageEvent, error) {
	event := &domain.UsageEvent{
		ID:           uuid.New(),
		TenantID:     access.TenantID,
		UserID:       actor.UserID,
		Feature:      feature,
		Model:        model,
		Status:       status,
		InputTokens:  inputTokens,
		OutputTokens: outputTokens,
		CreatedAt:    s.now(),
	}
	if err := event.Normalize(); err != nil {
		return nil, validation(err)
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		return s.repos.For(exec).Usage().Insert(ctx, event)
	})
	if err != nil {
		return nil, err
	}
	return event, nil
}

// AuthorCourseDraft asks the provider for a course outline and writes it as a
// draft through the learning module. Publishing is impossible by contract.
func (s *Service) AuthorCourseDraft(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in CourseDraftRequest) (DraftResult, error) {
	if !domain.CanAuthor(access.Role) {
		return DraftResult{}, apperror.New(apperror.CodeDenied, "AI authoring requires an instructor or administrator grant")
	}
	pf, err := s.preflight(ctx, actor, access, domain.FeatureCourseDraft, in.Model)
	if err != nil {
		return DraftResult{}, err
	}
	brief := strings.TrimSpace(in.Brief)
	if brief == "" {
		return DraftResult{}, apperror.New(apperror.CodeValidation, "an authoring brief is required")
	}
	if s.provider == nil {
		return DraftResult{}, apperror.New(apperror.CodeUnavailable, "no AI model provider is configured")
	}
	if s.drafts == nil {
		return DraftResult{}, apperror.New(apperror.CodeUnavailable, "the authoring draft sink is not configured")
	}
	resp, err := s.provider.Complete(ctx, ModelRequest{
		Feature:         domain.FeatureCourseDraft,
		Model:           pf.model,
		Instructions:    pf.policy.AuthoringInstructions,
		Prompt:          brief,
		Locale:          strings.TrimSpace(in.Locale),
		MaxOutputTokens: 1200,
	})
	if err != nil {
		if _, recErr := s.recordUsage(ctx, actor, access, domain.FeatureCourseDraft, pf.model, domain.UsageFailed, 0, 0); recErr != nil {
			return DraftResult{}, recErr
		}
		return DraftResult{}, err
	}
	if resp.CourseDraft == nil {
		if _, recErr := s.recordUsage(ctx, actor, access, domain.FeatureCourseDraft, pf.model, domain.UsageFailed, resp.InputTokens, resp.OutputTokens); recErr != nil {
			return DraftResult{}, recErr
		}
		return DraftResult{}, apperror.New(apperror.CodeUnavailable, "the model returned no course draft")
	}
	if err := domain.NormalizeCourseDraft(resp.CourseDraft); err != nil {
		if _, recErr := s.recordUsage(ctx, actor, access, domain.FeatureCourseDraft, pf.model, domain.UsageFailed, resp.InputTokens, resp.OutputTokens); recErr != nil {
			return DraftResult{}, recErr
		}
		return DraftResult{}, validation(err)
	}
	draftID, err := s.drafts.SaveCourseDraft(ctx, actor, access, *resp.CourseDraft)
	if err != nil {
		if _, recErr := s.recordUsage(ctx, actor, access, domain.FeatureCourseDraft, pf.model, domain.UsageFailed, resp.InputTokens, resp.OutputTokens); recErr != nil {
			return DraftResult{}, recErr
		}
		return DraftResult{}, err
	}
	event, err := s.recordUsage(ctx, actor, access, domain.FeatureCourseDraft, pf.model, domain.UsageSucceeded, resp.InputTokens, resp.OutputTokens)
	if err != nil {
		return DraftResult{}, err
	}
	remaining := pf.remaining - 1
	return DraftResult{DraftID: draftID, Status: "draft", Model: pf.model, UsageEventID: event.ID, Remaining: &remaining}, nil
}

// AuthorQuestionDraft asks the provider for a bank question and writes it as a
// draft through the assessment module. Approval and grading stay outside AI.
func (s *Service) AuthorQuestionDraft(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in QuestionDraftRequest) (DraftResult, error) {
	if !domain.CanAuthor(access.Role) {
		return DraftResult{}, apperror.New(apperror.CodeDenied, "AI authoring requires an instructor or administrator grant")
	}
	pf, err := s.preflight(ctx, actor, access, domain.FeatureQuestionDraft, in.Model)
	if err != nil {
		return DraftResult{}, err
	}
	brief := strings.TrimSpace(in.Brief)
	if brief == "" {
		return DraftResult{}, apperror.New(apperror.CodeValidation, "an authoring brief is required")
	}
	if s.provider == nil {
		return DraftResult{}, apperror.New(apperror.CodeUnavailable, "no AI model provider is configured")
	}
	if s.drafts == nil {
		return DraftResult{}, apperror.New(apperror.CodeUnavailable, "the authoring draft sink is not configured")
	}
	resp, err := s.provider.Complete(ctx, ModelRequest{
		Feature:         domain.FeatureQuestionDraft,
		Model:           pf.model,
		Instructions:    pf.policy.AuthoringInstructions,
		Prompt:          brief,
		Locale:          "id",
		QuestionKind:    strings.TrimSpace(in.Kind),
		Difficulty:      strings.TrimSpace(in.Difficulty),
		Subject:         strings.TrimSpace(in.Subject),
		MaxOutputTokens: 800,
	})
	if err != nil {
		if _, recErr := s.recordUsage(ctx, actor, access, domain.FeatureQuestionDraft, pf.model, domain.UsageFailed, 0, 0); recErr != nil {
			return DraftResult{}, recErr
		}
		return DraftResult{}, err
	}
	if resp.QuestionDraft == nil {
		if _, recErr := s.recordUsage(ctx, actor, access, domain.FeatureQuestionDraft, pf.model, domain.UsageFailed, resp.InputTokens, resp.OutputTokens); recErr != nil {
			return DraftResult{}, recErr
		}
		return DraftResult{}, apperror.New(apperror.CodeUnavailable, "the model returned no question draft")
	}
	if err := domain.NormalizeQuestionDraft(resp.QuestionDraft); err != nil {
		if _, recErr := s.recordUsage(ctx, actor, access, domain.FeatureQuestionDraft, pf.model, domain.UsageFailed, resp.InputTokens, resp.OutputTokens); recErr != nil {
			return DraftResult{}, recErr
		}
		return DraftResult{}, validation(err)
	}
	draftID, err := s.drafts.SaveQuestionDraft(ctx, actor, access, *resp.QuestionDraft)
	if err != nil {
		if _, recErr := s.recordUsage(ctx, actor, access, domain.FeatureQuestionDraft, pf.model, domain.UsageFailed, resp.InputTokens, resp.OutputTokens); recErr != nil {
			return DraftResult{}, recErr
		}
		return DraftResult{}, err
	}
	event, err := s.recordUsage(ctx, actor, access, domain.FeatureQuestionDraft, pf.model, domain.UsageSucceeded, resp.InputTokens, resp.OutputTokens)
	if err != nil {
		return DraftResult{}, err
	}
	remaining := pf.remaining - 1
	return DraftResult{DraftID: draftID, Status: "draft", Model: pf.model, UsageEventID: event.ID, Remaining: &remaining}, nil
}

// Tutor returns a grounded answer from authorized course chunks. It refuses
// honestly when no source exists or the model returns no valid citation. The
// answer cannot mutate grades, billing or permissions because no such port is
// available to this service.
func (s *Service) Tutor(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in TutorRequest) (TutorAnswer, error) {
	if !domain.CanUseTutor(access.Role) {
		return TutorAnswer{}, apperror.New(apperror.CodeDenied, "the AI tutor is not available to this role")
	}
	if in.CourseID == uuid.Nil {
		return TutorAnswer{}, apperror.New(apperror.CodeValidation, "courseId is required")
	}
	question := strings.TrimSpace(in.Question)
	if question == "" {
		return TutorAnswer{}, apperror.New(apperror.CodeValidation, "a question is required")
	}
	pf, err := s.preflight(ctx, actor, access, domain.FeatureTutor, in.Model)
	if err != nil {
		return TutorAnswer{}, err
	}
	if s.retriever == nil {
		return TutorAnswer{}, apperror.New(apperror.CodeUnavailable, "the authorized content retriever is not configured")
	}
	chunks, err := s.retriever.AuthorizedChunks(ctx, actor, access, in.CourseID, question, 6)
	if err != nil {
		return TutorAnswer{}, err
	}
	authorized := make(map[string]domain.TutorCitation, len(chunks))
	modelChunks := make([]Chunk, 0, len(chunks))
	for _, chunk := range chunks {
		// Fail closed if a buggy or hostile adapter returns content that belongs
		// to another tenant or a different course.
		if chunk.TenantID != access.TenantID || chunk.CourseID != in.CourseID {
			return TutorAnswer{}, apperror.New(apperror.CodeDenied, "retrieved content is not authorized for this workspace and course")
		}
		ref := strings.TrimSpace(chunk.Ref)
		if ref == "" {
			continue
		}
		if _, exists := authorized[ref]; exists {
			continue
		}
		authorized[ref] = domain.TutorCitation{
			ChunkRef:      ref,
			SourceTitle:   chunk.Title,
			SourceLocator: chunk.Locator,
			Quote:         domain.TruncateQuote(chunk.Text, 800),
		}
		modelChunks = append(modelChunks, chunk)
	}
	if len(modelChunks) == 0 {
		event, err := s.recordUsage(ctx, actor, access, domain.FeatureTutor, pf.model, domain.UsageRefused, 0, 0)
		if err != nil {
			return TutorAnswer{}, err
		}
		remaining := pf.remaining
		return TutorAnswer{Text: domain.RefusalNoSources, Refused: true, Model: pf.model, UsageEventID: event.ID, Remaining: &remaining}, nil
	}
	if s.provider == nil {
		return TutorAnswer{}, apperror.New(apperror.CodeUnavailable, "no AI model provider is configured")
	}
	resp, err := s.provider.Complete(ctx, ModelRequest{
		Feature:         domain.FeatureTutor,
		Model:           pf.model,
		Instructions:    pf.policy.TutorInstructions,
		Prompt:          question,
		Chunks:          modelChunks,
		MaxOutputTokens: 700,
	})
	if err != nil {
		if _, recErr := s.recordUsage(ctx, actor, access, domain.FeatureTutor, pf.model, domain.UsageFailed, 0, 0); recErr != nil {
			return TutorAnswer{}, recErr
		}
		return TutorAnswer{}, err
	}
	refs := make([]string, 0, len(resp.Citations))
	for _, citation := range resp.Citations {
		refs = append(refs, citation.ChunkRef)
	}
	citations := domain.SanitizeCitations(refs, authorized)
	if len(citations) == 0 {
		event, err := s.recordUsage(ctx, actor, access, domain.FeatureTutor, pf.model, domain.UsageRefused, resp.InputTokens, resp.OutputTokens)
		if err != nil {
			return TutorAnswer{}, err
		}
		remaining := pf.remaining
		return TutorAnswer{Text: domain.RefusalUncited, Refused: true, Model: pf.model, UsageEventID: event.ID, Remaining: &remaining}, nil
	}

	now := s.now()
	event := &domain.UsageEvent{
		ID:           uuid.New(),
		TenantID:     access.TenantID,
		UserID:       actor.UserID,
		Feature:      domain.FeatureTutor,
		Model:        pf.model,
		Status:       domain.UsageSucceeded,
		InputTokens:  resp.InputTokens,
		OutputTokens: resp.OutputTokens,
		CreatedAt:    now,
	}
	if err := event.Normalize(); err != nil {
		return TutorAnswer{}, validation(err)
	}
	rows := make([]domain.Citation, 0, len(citations))
	views := make([]CitationView, 0, len(citations))
	for _, citation := range citations {
		row := domain.Citation{
			ID:            uuid.New(),
			TenantID:      access.TenantID,
			UsageEventID:  event.ID,
			CourseID:      in.CourseID,
			ChunkRef:      citation.ChunkRef,
			SourceTitle:   citation.SourceTitle,
			SourceLocator: citation.SourceLocator,
			Quote:         citation.Quote,
			CreatedAt:     now,
		}
		if err := row.Normalize(); err != nil {
			return TutorAnswer{}, validation(err)
		}
		rows = append(rows, row)
		views = append(views, CitationView{
			ChunkRef: citation.ChunkRef, SourceTitle: citation.SourceTitle,
			SourceLocator: citation.SourceLocator, Quote: citation.Quote,
		})
	}
	err = s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		if err := repos.Usage().Insert(ctx, event); err != nil {
			return err
		}
		return repos.Citations().InsertMany(ctx, access.TenantID, rows)
	})
	if err != nil {
		return TutorAnswer{}, err
	}
	remaining := pf.remaining - 1
	return TutorAnswer{
		Text:         strings.TrimSpace(resp.Text),
		Model:        pf.model,
		UsageEventID: event.ID,
		Citations:    views,
		Remaining:    &remaining,
	}, nil
}

// Usage returns the tenant's period usage and remaining cap. Any active member
// may see it; it contains no prompts, answers or other users' identities.
func (s *Service) Usage(ctx context.Context, actor authn.Actor, access WorkspaceAccess) (UsageView, error) {
	if err := s.ensureAI(ctx, actor, access); err != nil {
		return UsageView{}, err
	}
	from, to := MonthWindow(s.now())
	var policy domain.Policy
	var summary UsageSummary
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		p, err := s.loadPolicy(ctx, exec, access.TenantID)
		if err != nil {
			return err
		}
		sum, err := s.repos.For(exec).Usage().Summary(ctx, access.TenantID, from, to)
		if err != nil {
			return err
		}
		policy = p
		summary = sum
		return nil
	})
	if err != nil {
		return UsageView{}, err
	}
	view := UsageView{
		PeriodStart:   from,
		PeriodEnd:     to,
		Used:          summary.Succeeded,
		ByFeature:     summary.ByFeature,
		Refused:       summary.Refused,
		RetentionDays: policy.RetentionDays,
		PolicyEnabled: policy.Enabled,
	}
	if view.ByFeature == nil {
		view.ByFeature = map[string]int{}
	}
	if s.quota == nil {
		return UsageView{}, apperror.New(apperror.CodeUnavailable, "the AI usage catalog is not configured")
	}
	limit, found, err := s.quota.AIMessageLimit(ctx, actor.UserID, access.TenantID)
	if err != nil {
		return UsageView{}, err
	}
	if found {
		view.Limit = &limit
		remaining := limit - int64(summary.Succeeded)
		if remaining < 0 {
			remaining = 0
		}
		view.Remaining = &remaining
	}
	return view, nil
}

// Feedback records one rating for an answer the caller owns. It never edits the
// answer or the usage event.
func (s *Service) Feedback(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in FeedbackInput) error {
	if !domain.CanGiveFeedback(access.Role) {
		return apperror.New(apperror.CodeDenied, "feedback requires an active tenant membership")
	}
	if err := s.ensureAI(ctx, actor, access); err != nil {
		return err
	}
	feedback := &domain.Feedback{
		ID:           uuid.New(),
		TenantID:     access.TenantID,
		UsageEventID: in.UsageEventID,
		UserID:       actor.UserID,
		Helpful:      in.Helpful,
		Comment:      in.Comment,
		CreatedAt:    s.now(),
	}
	if err := feedback.Normalize(); err != nil {
		return validation(err)
	}
	return s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		if _, err := repos.Usage().GetForUser(ctx, access.TenantID, actor.UserID, in.UsageEventID); err != nil {
			return err
		}
		return repos.Feedback().Insert(ctx, feedback)
	})
}

// Consents returns the actor's own AI consent state for every feature.
func (s *Service) Consents(
	ctx context.Context, actor authn.Actor, access WorkspaceAccess,
) ([]domain.Consent, error) {
	if err := s.ensureAI(ctx, actor, access); err != nil {
		return nil, err
	}
	var out []domain.Consent
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		stored, err := s.repos.For(exec).Consents().List(ctx, access.TenantID, actor.UserID)
		if err != nil {
			return err
		}
		out = stored
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// SetConsent records the actor's own decision for one feature. A withdrawal
// keeps the previous grants in the append-only event ledger.
func (s *Service) SetConsent(
	ctx context.Context, actor authn.Actor, access WorkspaceAccess, in ConsentInput,
) (*domain.Consent, error) {
	if err := s.ensureAI(ctx, actor, access); err != nil {
		return nil, err
	}
	feature := strings.TrimSpace(in.Feature)
	if err := domain.ValidateConsentFeature(feature); err != nil {
		return nil, validation(err)
	}
	if err := domain.ValidateNoticeVersion(in.NoticeVersion); err != nil {
		return nil, validation(err)
	}
	now := s.now()
	consent := &domain.Consent{
		ID: uuid.New(), TenantID: access.TenantID, UserID: actor.UserID,
		Feature: feature, Granted: in.Granted,
		NoticeVersion: strings.TrimSpace(in.NoticeVersion),
		UpdatedBy:     actor.UserID, UpdatedAt: now,
	}
	if in.Granted {
		consent.GrantedAt = &now
	} else {
		consent.RevokedAt = &now
	}
	event := &domain.ConsentEvent{
		ID: uuid.New(), TenantID: access.TenantID, UserID: actor.UserID,
		Feature: feature, Granted: in.Granted,
		NoticeVersion: consent.NoticeVersion, ActorUserID: actor.UserID, OccurredAt: now,
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		return s.repos.For(exec).Consents().Save(ctx, consent, event)
	})
	if err != nil {
		return nil, err
	}
	return consent, nil
}

// consentGranted reads the stored consent for one feature. A missing row is not
// consent: the AI feature stays disabled until the user grants it.
func (s *Service) consentGranted(
	ctx context.Context, exec db.Executor, tenantID, userID uuid.UUID, feature string,
) (bool, error) {
	consentFeature := domain.ConsentFeatureFor(feature)
	if consentFeature == "" {
		return false, nil
	}
	stored, err := s.repos.For(exec).Consents().List(ctx, tenantID, userID)
	if err != nil {
		return false, err
	}
	for _, c := range stored {
		if c.Feature == consentFeature {
			return c.Granted, nil
		}
	}
	return false, nil
}
