// Package provider holds AI model adapters. The real provider stays unselected
// until G1; the stub is deterministic and used only for tests/local evidence.
package provider

import (
	"context"
	"strings"
	"unicode/utf8"

	aiApp "github.com/dexotic/dexotic-lms/backend/internal/ai/application"
	aiDomain "github.com/dexotic/dexotic-lms/backend/internal/ai/domain"
)

// Stub is a deterministic provider used by tests and local composition. It
// never performs network I/O.
type Stub struct{}

// NewStub builds the deterministic provider.
func NewStub() *Stub { return &Stub{} }

// Complete returns deterministic text, citations and draft structures derived
// only from the request. It never invents content outside the supplied chunks.
func (s *Stub) Complete(ctx context.Context, in aiApp.ModelRequest) (aiApp.ModelResponse, error) {
	switch in.Feature {
	case aiDomain.FeatureTutor:
		return s.tutor(in), nil
	case aiDomain.FeatureCourseDraft:
		return s.courseDraft(in), nil
	case aiDomain.FeatureQuestionDraft:
		return s.questionDraft(in), nil
	default:
		return aiApp.ModelResponse{}, nil
	}
}

func (s *Stub) tutor(in aiApp.ModelRequest) aiApp.ModelResponse {
	citations := make([]aiApp.CitationRef, 0, 3)
	var text strings.Builder
	if len(in.Chunks) > 0 {
		text.WriteString("According to the authorized course material: ")
		text.WriteString(strings.TrimSpace(in.Chunks[0].Text))
	}
	for i, chunk := range in.Chunks {
		if i >= 3 {
			break
		}
		citations = append(citations, aiApp.CitationRef{ChunkRef: chunk.Ref})
	}
	input := tokenEstimate(in.Prompt, in.Instructions)
	output := tokenEstimate(text.String())
	return aiApp.ModelResponse{
		Text:         text.String(),
		Citations:    citations,
		InputTokens:  input,
		OutputTokens: output,
	}
}

func (s *Stub) courseDraft(in aiApp.ModelRequest) aiApp.ModelResponse {
	brief := strings.TrimSpace(in.Prompt)
	title := brief
	if utf8.RuneCountInString(title) > 80 {
		title = string([]rune(title)[:80])
	}
	if title == "" {
		title = "Untitled draft"
	}
	locale := strings.TrimSpace(in.Locale)
	if locale == "" {
		locale = "id"
	}
	draft := &aiDomain.CourseDraft{
		Title:      title,
		Objective:  brief,
		Locale:     locale,
		Visibility: "private",
		Sections: []aiDomain.CourseDraftSection{{
			Title: "Overview",
			Lessons: []aiDomain.CourseDraftLesson{{
				Title: "Introduction",
				Kind:  "content",
				Body:  brief,
			}},
		}},
	}
	return aiApp.ModelResponse{
		Text:         "Draft outline created for review.",
		CourseDraft:  draft,
		InputTokens:  tokenEstimate(in.Prompt, in.Instructions),
		OutputTokens: tokenEstimate(brief) + 40,
	}
}

func (s *Stub) questionDraft(in aiApp.ModelRequest) aiApp.ModelResponse {
	brief := strings.TrimSpace(in.Prompt)
	kind := strings.TrimSpace(in.QuestionKind)
	if kind == "" {
		kind = "short_answer"
	}
	draft := &aiDomain.QuestionDraft{
		Kind:        kind,
		Prompt:      brief,
		Points:      1,
		Subject:     strings.TrimSpace(in.Subject),
		Difficulty:  strings.TrimSpace(in.Difficulty),
		Explanation: "Draft explanation for review.",
	}
	switch kind {
	case "single_choice", "multiple_choice":
		draft.Options = []string{"Option A", "Option B", "Option C"}
		draft.Correct = []string{"Option A"}
	case "true_false":
		draft.Correct = []string{"true"}
	}
	return aiApp.ModelResponse{
		Text:          "Draft question created for review.",
		QuestionDraft: draft,
		InputTokens:   tokenEstimate(in.Prompt, in.Instructions),
		OutputTokens:  tokenEstimate(brief) + 30,
	}
}

func tokenEstimate(parts ...string) int {
	words := 0
	for _, part := range parts {
		words += len(strings.Fields(part))
	}
	if words == 0 {
		return 0
	}
	// Deterministic approximation: about four tokens per three words.
	return (words*4 + 2) / 3
}
