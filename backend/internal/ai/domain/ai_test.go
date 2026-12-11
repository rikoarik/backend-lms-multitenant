package domain_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	aiDomain "github.com/dexotic/dexotic-lms/backend/internal/ai/domain"
)

func TestPolicyNormalizeDeduplicatesAllowlist(t *testing.T) {
	p := aiDomain.Policy{
		TenantID:      uuid.New(),
		Enabled:       true,
		AllowedModels: []string{" model-a ", "model-b", "model-a", ""},
	}
	if err := p.Normalize(); err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if len(p.AllowedModels) != 2 || p.AllowedModels[0] != "model-a" || p.AllowedModels[1] != "model-b" {
		t.Fatalf("allowlist not normalized: %v", p.AllowedModels)
	}
	if p.DefaultModel != "model-a" {
		t.Fatalf("a single/first allowed model should become the default, got %q", p.DefaultModel)
	}
	if !p.Allows("model-b") || p.Allows("unknown") {
		t.Fatalf("allowlist check is wrong")
	}
}

func TestPolicyDisabledClearsDefaultModel(t *testing.T) {
	p := aiDomain.Policy{
		TenantID:      uuid.New(),
		Enabled:       false,
		AllowedModels: []string{"model-a"},
		DefaultModel:  "model-a",
	}
	if err := p.Normalize(); err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if p.DefaultModel != "" {
		t.Fatalf("disabled policy must not name a model, got %q", p.DefaultModel)
	}
	if _, ok := p.ResolveModel(""); ok {
		t.Fatal("disabled policy must not resolve a model")
	}
}

func TestPolicyEnabledRequiresModel(t *testing.T) {
	p := aiDomain.Policy{TenantID: uuid.New(), Enabled: true}
	if err := p.Normalize(); err == nil {
		t.Fatal("enabled policy without an allowlist must be rejected")
	}
	if _, ok := aiDomain.ValidationMessage(p.Normalize()); !ok {
		t.Fatal("policy error must be a validation error")
	}
}

func TestPolicyDefaultMustBeAllowlisted(t *testing.T) {
	p := aiDomain.Policy{
		TenantID: uuid.New(), Enabled: true,
		AllowedModels: []string{"model-a"}, DefaultModel: "model-b",
	}
	if err := p.Normalize(); err == nil {
		t.Fatal("default model outside the allowlist must be rejected")
	}
}

func TestPolicyRejectsMultiTokenModel(t *testing.T) {
	p := aiDomain.Policy{
		TenantID: uuid.New(), Enabled: true,
		AllowedModels: []string{"model with spaces"},
	}
	if err := p.Normalize(); err == nil {
		t.Fatal("model identifiers must be single tokens")
	}
}

func TestPolicyRetentionBounds(t *testing.T) {
	if err := (&aiDomain.Policy{TenantID: uuid.New(), RetentionDays: 0}).Normalize(); err != nil {
		t.Fatalf("zero retention should fall back to the default: %v", err)
	}
	if err := (&aiDomain.Policy{TenantID: uuid.New(), RetentionDays: aiDomain.MaxRetentionDays + 1}).Normalize(); err == nil {
		t.Fatal("retention above the max must be rejected")
	}
}

func TestSanitizeCitationsDropsHallucinations(t *testing.T) {
	authorized := map[string]aiDomain.TutorCitation{
		"chunk-1": {ChunkRef: "chunk-1", Quote: "first"},
		"chunk-2": {ChunkRef: "chunk-2", Quote: "second"},
	}
	got := aiDomain.SanitizeCitations([]string{"chunk-1", "made-up", "chunk-1", " chunk-2 "}, authorized)
	if len(got) != 2 {
		t.Fatalf("want two grounded citations, got %d (%+v)", len(got), got)
	}
	if got[0].ChunkRef != "chunk-1" || got[1].ChunkRef != "chunk-2" {
		t.Fatalf("order or refs changed: %+v", got)
	}
	if out := aiDomain.SanitizeCitations([]string{"nope"}, authorized); len(out) != 0 {
		t.Fatalf("hallucinated refs must be dropped, got %+v", out)
	}
}

func TestTruncateQuoteCountsRunes(t *testing.T) {
	characters := "日本語のテキスト"
	got := aiDomain.TruncateQuote(characters, 3)
	if got != "日本語" {
		t.Fatalf("truncate must count runes, got %q", got)
	}
}

func TestCourseDraftValidation(t *testing.T) {
	base := func() aiDomain.CourseDraft {
		return aiDomain.CourseDraft{
			Title: "Draft",
			Sections: []aiDomain.CourseDraftSection{{
				Title:   "Section",
				Lessons: []aiDomain.CourseDraftLesson{{Title: "Lesson"}},
			}},
		}
	}
	d := base()
	if err := aiDomain.NormalizeCourseDraft(&d); err != nil {
		t.Fatalf("valid draft rejected: %v", err)
	}
	if d.Sections[0].Lessons[0].Kind != "content" {
		t.Fatalf("lesson kind default missing: %q", d.Sections[0].Lessons[0].Kind)
	}

	noTitle := base()
	noTitle.Title = " "
	if err := aiDomain.NormalizeCourseDraft(&noTitle); err == nil {
		t.Fatal("draft without a title must be rejected")
	}

	noSections := base()
	noSections.Sections = nil
	if err := aiDomain.NormalizeCourseDraft(&noSections); err == nil {
		t.Fatal("draft without sections must be rejected")
	}

	badKind := base()
	badKind.Sections[0].Lessons[0].Kind = "published"
	if err := aiDomain.NormalizeCourseDraft(&badKind); err == nil {
		t.Fatal("unsupported lesson kind must be rejected")
	}
}

func TestQuestionDraftValidation(t *testing.T) {
	single := aiDomain.QuestionDraft{
		Kind: "single_choice", Prompt: "Pick one", Points: 1,
		Options: []string{"A", "B"}, Correct: []string{"A"},
	}
	if err := aiDomain.NormalizeQuestionDraft(&single); err != nil {
		t.Fatalf("valid question rejected: %v", err)
	}

	badCorrect := single
	badCorrect.Correct = []string{"Z"}
	if err := aiDomain.NormalizeQuestionDraft(&badCorrect); err == nil {
		t.Fatal("correct option outside the option list must be rejected")
	}

	tf := aiDomain.QuestionDraft{Kind: "true_false", Prompt: "Is this true?", Points: 1, Correct: []string{"TRUE"}}
	if err := aiDomain.NormalizeQuestionDraft(&tf); err != nil {
		t.Fatalf("true/false rejected: %v", err)
	}
	if tf.Correct[0] != "true" || len(tf.Options) != 0 {
		t.Fatalf("true/false not normalized: %+v", tf)
	}

	essay := aiDomain.QuestionDraft{Kind: "essay", Prompt: "Explain", Points: 5, Options: []string{"x"}, Correct: []string{"y"}}
	if err := aiDomain.NormalizeQuestionDraft(&essay); err != nil {
		t.Fatalf("essay rejected: %v", err)
	}
	if len(essay.Options) != 0 || len(essay.Correct) != 0 {
		t.Fatalf("essay must not carry options/correct: %+v", essay)
	}

	badPoints := aiDomain.QuestionDraft{Kind: "essay", Prompt: "Explain", Points: 0}
	if err := aiDomain.NormalizeQuestionDraft(&badPoints); err == nil {
		t.Fatal("points below one must be rejected")
	}
}

func TestUsageEventValidation(t *testing.T) {
	valid := aiDomain.UsageEvent{
		TenantID: uuid.New(), UserID: uuid.New(),
		Feature: aiDomain.FeatureTutor, Status: aiDomain.UsageSucceeded,
	}
	if err := valid.Normalize(); err != nil {
		t.Fatalf("valid event rejected: %v", err)
	}

	badFeature := valid
	badFeature.Feature = "publish_course"
	if err := badFeature.Normalize(); err == nil {
		t.Fatal("unsupported feature must be rejected")
	}

	badTokens := valid
	badTokens.OutputTokens = -1
	if err := badTokens.Normalize(); err == nil {
		t.Fatal("negative token counts must be rejected")
	}
}

func TestCitationValidation(t *testing.T) {
	c := aiDomain.Citation{
		TenantID: uuid.New(), UsageEventID: uuid.New(), CourseID: uuid.New(),
		ChunkRef: "chunk-1", Quote: "excerpt",
	}
	if err := c.Normalize(); err != nil {
		t.Fatalf("valid citation rejected: %v", err)
	}

	noQuote := c
	noQuote.Quote = " "
	if err := noQuote.Normalize(); err == nil {
		t.Fatal("citation without an excerpt must be rejected")
	}

	noRef := c
	noRef.ChunkRef = ""
	if err := noRef.Normalize(); err == nil {
		t.Fatal("citation without a chunk reference must be rejected")
	}
}

func TestRolePolicy(t *testing.T) {
	if !aiDomain.CanManagePolicy("owner") || !aiDomain.CanManagePolicy("admin") {
		t.Fatal("owners and admins manage policy")
	}
	if aiDomain.CanManagePolicy("instructor") || aiDomain.CanManagePolicy("learner") {
		t.Fatal("instructors and learners cannot manage policy")
	}
	if !aiDomain.CanAuthor("instructor") || aiDomain.CanAuthor("learner") {
		t.Fatal("authoring role policy is wrong")
	}
	if !aiDomain.CanUseTutor("learner") || aiDomain.CanUseTutor("guardian") {
		t.Fatal("tutor role policy is wrong")
	}
}

func TestRetentionCutoff(t *testing.T) {
	now := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)
	if got := aiDomain.RetentionCutoff(now, 30); !got.Equal(now.AddDate(0, 0, -30)) {
		t.Fatalf("cutoff mismatch: %v", got)
	}
	if got := aiDomain.RetentionCutoff(now, 0); !got.Equal(now.AddDate(0, 0, -aiDomain.DefaultRetentionDays)) {
		t.Fatalf("zero retention must use the default: %v", got)
	}
}
