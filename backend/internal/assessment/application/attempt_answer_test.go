package application

import (
	"github.com/dexotic/dexotic-lms/backend/internal/assessment/domain"
	"reflect"
	"testing"
)

func TestAttemptAnswerValues(t *testing.T) {
	multi := &domain.Answer{KindSnapshot: domain.QuestionMultipleChoice, OptionsSnapshot: []domain.QuestionOption{{ID: "a"}, {ID: "b"}, {ID: "c"}}}
	values, err := normalizeAttemptAnswer(multi, []string{"b", "a"})
	if err != nil || !reflect.DeepEqual(values, []string{"b", "a"}) {
		t.Fatalf("values=%v err=%v", values, err)
	}
	points, objective := domain.ScoreAnswer(multi.KindSnapshot, []string{"a", "b"}, nil, values, 5)
	if !objective || points != 5 {
		t.Fatalf("score=%d objective=%v", points, objective)
	}
	points, _ = domain.ScoreAnswer(multi.KindSnapshot, []string{"a", "b"}, nil, []string{"a"}, 5)
	if points != 0 {
		t.Fatalf("partial answer scored %d", points)
	}
	for _, bad := range [][]string{{"a", "a"}, {"outside"}} {
		if _, err := normalizeAttemptAnswer(multi, bad); err == nil {
			t.Fatalf("accepted %v", bad)
		}
	}
	single := &domain.Answer{KindSnapshot: domain.QuestionSingleChoice, OptionsSnapshot: multi.OptionsSnapshot}
	if _, err := normalizeAttemptAnswer(single, []string{"a", "b"}); err == nil {
		t.Fatal("single-choice accepted multiple values")
	}
	empty, err := normalizeAttemptAnswer(multi, []string{})
	if err != nil || len(empty) != 0 {
		t.Fatalf("clear failed: %v %v", empty, err)
	}
}
