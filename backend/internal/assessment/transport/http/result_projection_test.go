package http

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/dexotic/dexotic-lms/backend/internal/assessment/application"
	"github.com/dexotic/dexotic-lms/backend/internal/assessment/domain"
	"github.com/google/uuid"
)

func TestLearnerResultAttemptJSONPreservesNullableScores(t *testing.T) {
	score := 3
	for _, tc := range []struct {
		name    string
		attempt application.LearnerResultAttempt
		want    string
	}{
		{"pending", application.LearnerResultAttempt{ID: uuid.New(), Answers: []domain.Answer{{Answer: []string{"response"}}}}, `"totalScore":null`},
		{"released", application.LearnerResultAttempt{ID: uuid.New(), TotalScore: &score, Answers: []domain.Answer{{AwardedPoints: &score, Feedback: "released feedback", CorrectSnapshot: []string{"key"}}}}, `"totalScore":3`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, err := json.Marshal(learnerResultAttemptOf(tc.attempt))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(b), tc.want) {
				t.Fatalf("unexpected JSON: %s", b)
			}
			if tc.name == "pending" && (strings.Contains(string(b), `"awarded"`) || strings.Contains(string(b), `"correctAnswer"`) || !strings.Contains(string(b), `"feedback":""`)) {
				t.Fatalf("unexpected pending JSON: %s", b)
			}
			if tc.name == "released" && (!strings.Contains(string(b), `"correctAnswer":["key"]`) || !strings.Contains(string(b), `"feedback":"released feedback"`)) {
				t.Fatalf("unexpected released JSON: %s", b)
			}
		})
	}
}
