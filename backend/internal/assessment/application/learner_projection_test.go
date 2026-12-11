package application

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/dexotic/dexotic-lms/backend/internal/assessment/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
	"github.com/google/uuid"
)

type resultTrackedAttempt struct {
	*resultAttemptRepo
	events *[]string
}

func (r resultTrackedAttempt) Latest(ctx context.Context, tenant, assessment, learner uuid.UUID) (*domain.Attempt, error) {
	*r.events = append(*r.events, "latest")
	a, err := r.resultAttemptRepo.Latest(ctx, tenant, assessment, learner)
	if err == nil {
		a.Answers = []domain.Answer{{Feedback: "stale"}}
	}
	return a, err
}

func (r resultTrackedAttempt) GetForUpdate(ctx context.Context, tenant, id uuid.UUID) (*domain.Attempt, error) {
	*r.events = append(*r.events, "attempt lock")
	return r.resultAttemptRepo.GetForUpdate(ctx, tenant, id)
}

type resultTrackedRepos struct {
	Repos
	assessment trackedAssessment
	attempt    resultTrackedAttempt
}

func (r resultTrackedRepos) Assessments() AssessmentRepo { return r.assessment }
func (r resultTrackedRepos) Attempts() AttemptRepo       { return r.attempt }

type resultProjectionFactory struct{ repos resultTrackedRepos }

func (f resultProjectionFactory) For(db.Executor) Repos { return f.repos }

func TestResultLocksBeforeUsingAttemptAnswers(t *testing.T) {
	tenant, assessment, learner := uuid.New(), uuid.New(), uuid.New()
	now := time.Now()
	events := []string{}
	r := &resultAttemptRepo{latest: domain.Attempt{ID: uuid.New(), AssessmentID: assessment, LearnerUserID: learner, State: domain.AttemptGraded, Answers: []domain.Answer{{Feedback: "locked"}}}}
	repos := resultTrackedRepos{assessment: trackedAssessment{assessment: domain.Assessment{ID: assessment, Release: domain.ReleaseImmediate}, events: &events}, attempt: resultTrackedAttempt{r, &events}}
	s := NewService(resultProjectionFactory{repos}, &expiryTx{}, expiryClock{now}, nil, nil, nil, expiryGate{})
	view, err := s.GetLearnerResult(context.Background(), authn.Actor{UserID: learner}, WorkspaceAccess{TenantID: tenant}, assessment)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(events, []string{"assessment lock", "latest", "attempt lock"}) || view.Answers[0].Feedback != "locked" {
		t.Fatalf("events=%v answers=%+v", events, view.Answers)
	}
}

func TestSittingProjectionHidesGradingWithoutMutatingSource(t *testing.T) {
	points := 5
	grader := uuid.New()
	now := time.Now()
	a := domain.Attempt{TotalScore: 5, Answers: []domain.Answer{{CorrectSnapshot: []string{"key"}, AcceptableSnapshot: []string{"key"}, Answer: []string{"response"}, AwardedPoints: &points, Feedback: "private", GradedBy: &grader, GradedAt: &now}}}
	s := &Service{}
	view := s.learnerAttemptView(context.Background(), authn.Actor{}, WorkspaceAccess{}, domain.Assessment{}, a)
	for _, answer := range []domain.Answer{view.Paper[0], view.Attempt.Answers[0]} {
		if len(answer.CorrectSnapshot) != 0 || len(answer.AcceptableSnapshot) != 0 || answer.AwardedPoints != nil || answer.Feedback != "" || answer.GradedBy != nil || answer.GradedAt != nil {
			t.Fatalf("leaked: %+v", answer)
		}
	}
	if view.Attempt.TotalScore != nil {
		t.Fatal("score leaked")
	}
	view.Paper[0].Answer[0] = "changed"
	if a.Answers[0].Answer[0] != "response" || a.Answers[0].Feedback != "private" || a.Answers[0].AwardedPoints == nil {
		t.Fatal("source mutated")
	}
}
