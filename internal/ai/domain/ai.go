// Package domain holds the WP09 AI policy, grounding, draft and usage rules.
// It imports no HTTP, SQL or provider SDK; prompts and model identifiers are
// tenant configuration, never hardcoded in a transport handler.
package domain

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Feature keys are stable usage-ledger categories.
const (
	FeatureTutor          = "tutor"
	FeatureCourseDraft    = "course_draft"
	FeatureQuestionDraft  = "question_draft"
	DefaultRetentionDays  = 30
	MaxRetentionDays      = 3650
	MaxInstructionRunes   = 4000
	MaxModelIDRunes       = 128
	MaxCitationQuoteRunes = 2000
)

// Usage statuses. A refused answer is recorded honestly and does not count as a
// successful billed message.
const (
	UsageSucceeded = "succeeded"
	UsageRefused   = "refused"
	UsageFailed    = "failed"
	UsageDenied    = "denied"
)

// Honest refusals when the assistant cannot ground an answer in authorized
// course content. They are returned as normal answers, not fabricated text.
const (
	RefusalNoSources = "No authorized course source covers this question, so I cannot give a grounded answer."
	RefusalUncited   = "The assistant did not return a citation from the authorized course content, so it declined to answer."
)

// Policy is the tenant-owned AI configuration. It never stores provider keys.
type Policy struct {
	ID                    uuid.UUID
	TenantID              uuid.UUID
	Enabled               bool
	AllowedModels         []string
	DefaultModel          string
	RetentionDays         int
	TutorInstructions     string
	AuthoringInstructions string
	UpdatedBy             *uuid.UUID
	CreatedAt             time.Time
	UpdatedAt             time.Time
}

// DefaultPolicy is the fail-closed policy used until an administrator enables
// the module for the tenant. It names no model and therefore cannot call out.
func DefaultPolicy(tenantID uuid.UUID) Policy {
	return Policy{
		TenantID:      tenantID,
		Enabled:       false,
		AllowedModels: []string{},
		RetentionDays: DefaultRetentionDays,
	}
}

// Normalize trims and validates the policy, deduplicating the allowlist while
// keeping its authored order. When the policy is enabled a default model is
// required; if exactly one model is allowed it becomes the deterministic default
// rather than a separate hardcoded provider choice.
func (p *Policy) Normalize() error {
	models := make([]string, 0, len(p.AllowedModels))
	seen := make(map[string]bool, len(p.AllowedModels))
	for _, raw := range p.AllowedModels {
		model := strings.TrimSpace(raw)
		if model == "" {
			continue
		}
		if utf8.RuneCountInString(model) > MaxModelIDRunes {
			return errValidation("model identifiers must be 128 characters or fewer")
		}
		if strings.ContainsAny(model, " \t\r\n") {
			return errValidation("a model identifier must be a single token")
		}
		if !seen[model] {
			seen[model] = true
			models = append(models, model)
		}
	}
	p.AllowedModels = models
	p.DefaultModel = strings.TrimSpace(p.DefaultModel)
	p.TutorInstructions = strings.TrimSpace(p.TutorInstructions)
	p.AuthoringInstructions = strings.TrimSpace(p.AuthoringInstructions)

	if p.RetentionDays == 0 {
		p.RetentionDays = DefaultRetentionDays
	}
	if p.RetentionDays < 1 || p.RetentionDays > MaxRetentionDays {
		return errValidation("retentionDays must be between 1 and 3650")
	}
	if utf8.RuneCountInString(p.TutorInstructions) > MaxInstructionRunes {
		return errValidation("tutor instructions must be 4000 characters or fewer")
	}
	if utf8.RuneCountInString(p.AuthoringInstructions) > MaxInstructionRunes {
		return errValidation("authoring instructions must be 4000 characters or fewer")
	}
	if p.Enabled && len(models) == 0 {
		return errValidation("an enabled AI policy needs at least one allowed model")
	}
	if p.DefaultModel != "" && !seen[p.DefaultModel] {
		return errValidation("the default model must be in the allowed model list")
	}
	if p.Enabled && p.DefaultModel == "" {
		p.DefaultModel = models[0]
	}
	if !p.Enabled {
		p.DefaultModel = ""
	}
	return nil
}

// Allows reports whether the model is explicitly allowlisted.
func (p Policy) Allows(model string) bool {
	model = strings.TrimSpace(model)
	if model == "" {
		return false
	}
	for _, allowed := range p.AllowedModels {
		if allowed == model {
			return true
		}
	}
	return false
}

// ResolveModel returns the requested model, or the policy default when the
// request leaves it empty. It never falls back to a hardcoded vendor model.
func (p Policy) ResolveModel(requested string) (string, bool) {
	requested = strings.TrimSpace(requested)
	if requested == "" {
		requested = p.DefaultModel
	}
	if requested == "" || !p.Allows(requested) {
		return "", false
	}
	return requested, true
}

// UsageEvent is one append-only metered request. Prompts and answers are not
// stored in this record; correlations, tokens and status only.
type UsageEvent struct {
	ID            uuid.UUID
	TenantID      uuid.UUID
	UserID        uuid.UUID
	Feature       string
	Model         string
	Status        string
	InputTokens   int
	OutputTokens  int
	CorrelationID string
	CreatedAt     time.Time
}

// AI consent is per user and per feature (decision A1).
const (
	ConsentFeatureTutor     = "tutor"
	ConsentFeatureAuthoring = "authoring"
)

// Consent is one user's current AI consent for one feature.
type Consent struct {
	ID            uuid.UUID
	TenantID      uuid.UUID
	UserID        uuid.UUID
	Feature       string
	Granted       bool
	NoticeVersion string
	GrantedAt     *time.Time
	RevokedAt     *time.Time
	UpdatedBy     uuid.UUID
	UpdatedAt     time.Time
}

// ConsentEvent is the append-only evidence for one grant or withdrawal.
type ConsentEvent struct {
	ID            uuid.UUID
	TenantID      uuid.UUID
	UserID        uuid.UUID
	Feature       string
	Granted       bool
	NoticeVersion string
	ActorUserID   uuid.UUID
	OccurredAt    time.Time
}

// ConsentFeatureFor maps an AI feature onto its consent feature.
func ConsentFeatureFor(feature string) string {
	switch feature {
	case FeatureCourseDraft, FeatureQuestionDraft:
		return ConsentFeatureAuthoring
	case FeatureTutor:
		return ConsentFeatureTutor
	default:
		return ""
	}
}

// ValidateConsentFeature validates the consent feature vocabulary.
func ValidateConsentFeature(feature string) error {
	switch feature {
	case ConsentFeatureTutor, ConsentFeatureAuthoring:
		return nil
	default:
		return errValidation("consent feature must be tutor or authoring")
	}
}

// ValidateNoticeVersion bounds the notice version the user accepted.
func ValidateNoticeVersion(version string) error {
	trimmed := strings.TrimSpace(version)
	if trimmed == "" {
		return errValidation("notice version is required")
	}
	if utf8.RuneCountInString(trimmed) > 60 {
		return errValidation("notice version must be 60 characters or fewer")
	}
	return nil
}

// Normalize validates a usage event before it is appended.
func (e *UsageEvent) Normalize() error {
	if e.TenantID == uuid.Nil || e.UserID == uuid.Nil {
		return errValidation("usage events need a tenant and user")
	}
	switch e.Feature {
	case FeatureTutor, FeatureCourseDraft, FeatureQuestionDraft:
	default:
		return errValidation("unsupported AI feature")
	}
	switch e.Status {
	case UsageSucceeded, UsageRefused, UsageFailed, UsageDenied:
	default:
		return errValidation("unsupported usage status")
	}
	if e.InputTokens < 0 || e.OutputTokens < 0 {
		return errValidation("token counts cannot be negative")
	}
	if utf8.RuneCountInString(e.CorrelationID) > 128 {
		return errValidation("correlation id must be 128 characters or fewer")
	}
	return nil
}

// Citation binds one grounded answer to an authorized source chunk.
type Citation struct {
	ID            uuid.UUID
	TenantID      uuid.UUID
	UsageEventID  uuid.UUID
	CourseID      uuid.UUID
	ChunkRef      string
	SourceTitle   string
	SourceLocator string
	Quote         string
	CreatedAt     time.Time
}

// Normalize validates a citation excerpt.
func (c *Citation) Normalize() error {
	c.ChunkRef = strings.TrimSpace(c.ChunkRef)
	c.SourceTitle = strings.TrimSpace(c.SourceTitle)
	c.SourceLocator = strings.TrimSpace(c.SourceLocator)
	c.Quote = strings.TrimSpace(c.Quote)
	if c.TenantID == uuid.Nil || c.UsageEventID == uuid.Nil || c.CourseID == uuid.Nil {
		return errValidation("citations need a tenant, usage event and course")
	}
	if c.ChunkRef == "" {
		return errValidation("a citation chunk reference is required")
	}
	if c.Quote == "" {
		return errValidation("a citation excerpt is required")
	}
	if utf8.RuneCountInString(c.Quote) > MaxCitationQuoteRunes {
		return errValidation("a citation excerpt must be 2000 characters or fewer")
	}
	return nil
}

// Feedback is an explicit learner or author rating of one answer.
type Feedback struct {
	ID           uuid.UUID
	TenantID     uuid.UUID
	UsageEventID uuid.UUID
	UserID       uuid.UUID
	Helpful      bool
	Comment      string
	CreatedAt    time.Time
}

// Normalize validates feedback text.
func (f *Feedback) Normalize() error {
	f.Comment = strings.TrimSpace(f.Comment)
	if f.TenantID == uuid.Nil || f.UsageEventID == uuid.Nil || f.UserID == uuid.Nil {
		return errValidation("feedback needs a tenant, usage event and user")
	}
	if utf8.RuneCountInString(f.Comment) > 2000 {
		return errValidation("feedback must be 2000 characters or fewer")
	}
	return nil
}

// CourseDraftLesson is one lesson inside an AI-authored draft.
type CourseDraftLesson struct {
	Title string
	Kind  string
	Body  string
}

// CourseDraftSection is one section inside an AI-authored draft.
type CourseDraftSection struct {
	Title   string
	Lessons []CourseDraftLesson
}

// CourseDraft is the only course shape AI may write. It is always a draft: the
// learning module owns publishing and version freezing.
type CourseDraft struct {
	Title          string
	Objective      string
	Locale         string
	Visibility     string
	Prerequisite   string
	CompletionRule string
	Sections       []CourseDraftSection
}

// NormalizeCourseDraft validates the draft without publishing it.
func NormalizeCourseDraft(d *CourseDraft) error {
	d.Title = strings.TrimSpace(d.Title)
	d.Objective = strings.TrimSpace(d.Objective)
	d.Locale = strings.TrimSpace(d.Locale)
	d.Visibility = strings.TrimSpace(d.Visibility)
	d.Prerequisite = strings.TrimSpace(d.Prerequisite)
	d.CompletionRule = strings.TrimSpace(d.CompletionRule)

	if d.Title == "" {
		return errValidation("a course draft needs a title")
	}
	if utf8.RuneCountInString(d.Title) > 200 {
		return errValidation("the draft title must be 200 characters or fewer")
	}
	if utf8.RuneCountInString(d.Objective) > 2000 {
		return errValidation("the draft objective must be 2000 characters or fewer")
	}
	if d.Visibility != "" && d.Visibility != "private" && d.Visibility != "tenant" && d.Visibility != "public" {
		return errValidation("visibility must be private, tenant or public")
	}
	if len(d.Sections) == 0 {
		return errValidation("a course draft needs at least one section")
	}
	if len(d.Sections) > 50 {
		return errValidation("a course draft supports at most 50 sections")
	}
	for i := range d.Sections {
		section := &d.Sections[i]
		section.Title = strings.TrimSpace(section.Title)
		if section.Title == "" {
			return errValidation("every draft section needs a title")
		}
		if utf8.RuneCountInString(section.Title) > 200 {
			return errValidation("section titles must be 200 characters or fewer")
		}
		if len(section.Lessons) == 0 {
			return errValidation("every draft section needs at least one lesson")
		}
		if len(section.Lessons) > 50 {
			return errValidation("a section supports at most 50 lessons")
		}
		for j := range section.Lessons {
			lesson := &section.Lessons[j]
			lesson.Title = strings.TrimSpace(lesson.Title)
			lesson.Kind = strings.TrimSpace(lesson.Kind)
			lesson.Body = strings.TrimSpace(lesson.Body)
			if lesson.Title == "" {
				return errValidation("every draft lesson needs a title")
			}
			if utf8.RuneCountInString(lesson.Title) > 200 {
				return errValidation("lesson titles must be 200 characters or fewer")
			}
			if lesson.Kind == "" {
				lesson.Kind = "content"
			}
			switch lesson.Kind {
			case "content", "quiz", "assignment":
			default:
				return errValidation("lesson kind must be content, quiz or assignment")
			}
			if utf8.RuneCountInString(lesson.Body) > 20000 {
				return errValidation("a lesson body must be 20000 characters or fewer")
			}
		}
	}
	return nil
}

// QuestionDraft is the only question shape AI may write. The assessment module
// owns approval, publication and grading; AI only produces a draft bank entry.
type QuestionDraft struct {
	Kind        string
	Prompt      string
	Options     []string
	Correct     []string
	Points      int
	Subject     string
	Difficulty  string
	Explanation string
}

// NormalizeQuestionDraft validates a draft for the five supported question
// kinds without approving it.
func NormalizeQuestionDraft(q *QuestionDraft) error {
	q.Kind = strings.TrimSpace(q.Kind)
	q.Prompt = strings.TrimSpace(q.Prompt)
	q.Subject = strings.TrimSpace(q.Subject)
	q.Difficulty = strings.TrimSpace(q.Difficulty)
	q.Explanation = strings.TrimSpace(q.Explanation)

	switch q.Kind {
	case "single_choice", "multiple_choice", "true_false", "short_answer", "essay":
	default:
		return errValidation("unsupported question kind")
	}
	if utf8.RuneCountInString(q.Prompt) < 3 {
		return errValidation("a question draft needs a prompt")
	}
	if utf8.RuneCountInString(q.Prompt) > 4000 {
		return errValidation("a question prompt must be 4000 characters or fewer")
	}
	if q.Points < 1 || q.Points > 100 {
		return errValidation("points must be between 1 and 100")
	}
	if utf8.RuneCountInString(q.Subject) > 120 || utf8.RuneCountInString(q.Difficulty) > 120 {
		return errValidation("subject and difficulty must be 120 characters or fewer")
	}
	if utf8.RuneCountInString(q.Explanation) > 4000 {
		return errValidation("the explanation must be 4000 characters or fewer")
	}

	options := make([]string, 0, len(q.Options))
	seen := make(map[string]bool, len(q.Options))
	for _, raw := range q.Options {
		option := strings.TrimSpace(raw)
		if option == "" {
			continue
		}
		if utf8.RuneCountInString(option) > 500 {
			return errValidation("question options must be 500 characters or fewer")
		}
		if !seen[option] {
			seen[option] = true
			options = append(options, option)
		}
	}
	q.Options = options

	switch q.Kind {
	case "single_choice":
		if len(options) < 2 {
			return errValidation("a single-choice draft needs at least two options")
		}
		if len(q.Correct) != 1 || !seen[strings.TrimSpace(q.Correct[0])] {
			return errValidation("a single-choice draft needs exactly one existing correct option")
		}
	case "multiple_choice":
		if len(options) < 2 {
			return errValidation("a multiple-choice draft needs at least two options")
		}
		if len(q.Correct) == 0 {
			return errValidation("a multiple-choice draft needs at least one correct option")
		}
		for i, raw := range q.Correct {
			correct := strings.TrimSpace(raw)
			if !seen[correct] {
				return errValidation("every correct option must exist in the option list")
			}
			q.Correct[i] = correct
		}
	case "true_false":
		if len(q.Correct) != 1 {
			return errValidation("a true/false draft needs exactly one correct answer")
		}
		correct := strings.ToLower(strings.TrimSpace(q.Correct[0]))
		if correct != "true" && correct != "false" {
			return errValidation("a true/false answer must be true or false")
		}
		q.Correct = []string{correct}
		q.Options = nil
	case "short_answer", "essay":
		q.Options = nil
		q.Correct = nil
	}
	return nil
}

// TutorCitation is one validated citation returned with a grounded answer.
type TutorCitation struct {
	ChunkRef      string
	SourceTitle   string
	SourceLocator string
	Quote         string
}

// SanitizeCitations keeps only citations that refer to chunks the retriever
// actually authorized, deduplicates them and preserves the model order. It never
// accepts a hallucinated reference.
func SanitizeCitations(refs []string, chunks map[string]TutorCitation) []TutorCitation {
	out := make([]TutorCitation, 0, len(refs))
	seen := make(map[string]bool, len(refs))
	for _, raw := range refs {
		ref := strings.TrimSpace(raw)
		if ref == "" || seen[ref] {
			continue
		}
		chunk, ok := chunks[ref]
		if !ok {
			continue
		}
		seen[ref] = true
		out = append(out, chunk)
	}
	return out
}

// TruncateQuote bounds an excerpt by runes so a citation cannot store an
// unbounded content dump.
func TruncateQuote(text string, limit int) string {
	text = strings.TrimSpace(text)
	if limit <= 0 {
		return ""
	}
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	runes := []rune(text)
	return string(runes[:limit])
}

// RetentionCutoff is the oldest timestamp the policy still allows the tenant to
// keep. A maintenance worker uses it; the API never deletes on read.
func RetentionCutoff(now time.Time, retentionDays int) time.Time {
	if retentionDays < 1 {
		retentionDays = DefaultRetentionDays
	}
	return now.AddDate(0, 0, -retentionDays)
}

// Role policy. Administrators own the tenant AI policy; instructors may author
// drafts; learners and teaching roles may use the grounded tutor.
func CanManagePolicy(role string) bool {
	return role == "owner" || role == "admin"
}

// CanAuthor reports whether the role may request AI course or question drafts.
func CanAuthor(role string) bool {
	switch role {
	case "owner", "admin", "instructor":
		return true
	default:
		return false
	}
}

// CanUseTutor reports whether the role may ask the grounded tutor.
func CanUseTutor(role string) bool {
	switch role {
	case "learner", "owner", "admin", "branch_admin", "instructor", "evaluator":
		return true
	default:
		return false
	}
}

// CanGiveFeedback reports whether the role may rate an answer. Any active
// member may rate an answer they own; the repository enforces ownership.
func CanGiveFeedback(role string) bool {
	return role != ""
}

type validationError string

func (e validationError) Error() string { return string(e) }

func errValidation(msg string) error { return validationError(msg) }

// ValidationMessage returns the message when err is a validation error.
func ValidationMessage(err error) (string, bool) {
	if v, ok := err.(validationError); ok {
		return string(v), true
	}
	return "", false
}
