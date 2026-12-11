package application

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/dexotic/dexotic-lms/backend/internal/assessment/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
	"github.com/google/uuid"
)

type trackedAssessment struct {
	AssessmentRepo
	assessment domain.Assessment
	events     *[]string
}

func (r trackedAssessment) GetForUpdate(context.Context, uuid.UUID, uuid.UUID) (*domain.Assessment, error) {
	*r.events = append(*r.events, "assessment lock")
	a := r.assessment
	return &a, nil
}

type trackedAttempt struct {
	*resultAttemptRepo
	events            *[]string
	changedAssessment uuid.UUID
}

func (r trackedAttempt) Get(ctx context.Context, tenant, id uuid.UUID) (*domain.Attempt, error) {
	*r.events = append(*r.events, "attempt read")
	return r.resultAttemptRepo.Get(ctx, tenant, id)
}
func (r trackedAttempt) GetForUpdate(ctx context.Context, tenant, id uuid.UUID) (*domain.Attempt, error) {
	*r.events = append(*r.events, "attempt lock")
	a, err := r.resultAttemptRepo.GetForUpdate(ctx, tenant, id)
	if r.changedAssessment != uuid.Nil {
		a.AssessmentID = r.changedAssessment
	}
	return a, err
}

type trackedRepos struct {
	Repos
	assessment trackedAssessment
	attempt    trackedAttempt
}

func (r trackedRepos) Assessments() AssessmentRepo { return r.assessment }
func (r trackedRepos) Attempts() AttemptRepo       { return r.attempt }

type trackedFactory struct{ repos trackedRepos }

func (f trackedFactory) For(db.Executor) Repos { return f.repos }

func TestGradeLockOrderAndAnswerConsistency(t *testing.T) {
	tenant, assessment, learner, evaluator, question := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	for _, changed := range []bool{false, true} {
		t.Run(map[bool]string{false: "consistent", true: "binding changed"}[changed], func(t *testing.T) {
			events := []string{}
			r := &resultAttemptRepo{latest: domain.Attempt{ID: uuid.New(), TenantID: tenant, AssessmentID: assessment, LearnerUserID: learner, State: domain.AttemptSubmitted, Answers: []domain.Answer{{ID: uuid.New(), QuestionID: question, KindSnapshot: domain.QuestionEssay, MaxPoints: 5}}}}
			a := trackedAttempt{resultAttemptRepo: r, events: &events}
			if changed {
				a.changedAssessment = uuid.New()
			}
			s := NewService(trackedFactory{trackedRepos{assessment: trackedAssessment{assessment: domain.Assessment{ID: assessment}, events: &events}, attempt: a}}, &expiryTx{}, expiryClock{now}, nil, nil, nil, expiryGate{})
			view, err := s.GradeAttempt(context.Background(), authn.Actor{UserID: evaluator}, WorkspaceAccess{TenantID: tenant, Role: "instructor"}, r.latest.ID, AttemptGradeInput{Answers: []GradedAnswerInput{{QuestionID: question, Awarded: 4, Feedback: "ok"}}})
			if !reflect.DeepEqual(events, []string{"attempt read", "assessment lock", "attempt lock"}) {
				t.Fatalf("order=%v", events)
			}
			if changed {
				e, ok := apperror.As(err)
				if !ok || e.Code != apperror.CodeConflict {
					t.Fatalf("err=%v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(view.Item.Attempt.Answers) != 1 || !reflect.DeepEqual(view.Item.Attempt.Answers, view.Answers) || view.Answers[0].AwardedPoints == nil || *view.Answers[0].AwardedPoints != 4 {
				t.Fatalf("nested=%+v answers=%+v", view.Item.Attempt.Answers, view.Answers)
			}
		})
	}
}
