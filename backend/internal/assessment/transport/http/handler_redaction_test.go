package http

import (
	"encoding/json"
	"github.com/dexotic/dexotic-lms/backend/internal/assessment/domain"
	"github.com/google/uuid"
	"strings"
	"testing"
)

func TestAttemptScoreVisibility(t *testing.T) {
	awarded := 5
	attempt := domain.Attempt{ID: uuid.New(), AssessmentID: uuid.New(), LearnerUserID: uuid.New(), ObjectiveScore: 5, TotalScore: 5,
		Answers: []domain.Answer{{ID: uuid.New(), QuestionID: uuid.New(), AwardedPoints: &awarded, Feedback: "Private feedback", CorrectSnapshot: []string{"b"}}}}
	hidden := attemptOf(attempt, false)
	if hidden.TotalScore != nil || hidden.ObjectiveScore != nil || hidden.ManualScore != nil || hidden.Answers[0].Awarded != nil || hidden.Answers[0].Feedback != "" || len(hidden.Answers[0].CorrectAnswer) != 0 {
		t.Fatalf("unreleased data leaked: %+v", hidden)
	}
	encoded, err := json.Marshal(hidden)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"totalScore":null`) {
		t.Fatalf("score must be explicitly unavailable: %s", encoded)
	}
	released := attemptOf(attempt, true)
	if released.TotalScore == nil || *released.TotalScore != 5 || released.Answers[0].Awarded == nil || released.Answers[0].Feedback != "Private feedback" {
		t.Fatalf("released data missing: %+v", released)
	}
}
