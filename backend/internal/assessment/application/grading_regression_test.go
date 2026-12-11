package application

import (
	"context"
	"testing"
	"time"

	"github.com/dexotic/dexotic-lms/backend/internal/assessment/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/google/uuid"
)

func TestGradeNoopPreservesReleaseAndRevisionAudit(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	tenant, learner, evaluator, assessment, question := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	points := 3
	r := &resultAttemptRepo{latest: domain.Attempt{ID: uuid.New(), TenantID: tenant, AssessmentID: assessment, LearnerUserID: learner, State: domain.AttemptReleased, ReleasedAt: &now, TotalScore: 3, ManualScore: 3, Answers: []domain.Answer{{ID: uuid.New(), QuestionID: question, KindSnapshot: domain.QuestionEssay, MaxPoints: 5, AwardedPoints: &points, Feedback: "good"}}}}
	grades := &resultGradeRepo{}
	s := NewService(resultFactory{resultRepos{assessment: resultAssessmentRepo{assessment: domain.Assessment{ID: assessment}}, attempts: r, grades: grades}}, &expiryTx{}, expiryClock{now}, nil, nil, nil, expiryGate{})
	actor, access := authn.Actor{UserID: evaluator}, WorkspaceAccess{TenantID: tenant, Role: "instructor"}
	for _, input := range []AttemptGradeInput{{}, {Answers: []GradedAnswerInput{{QuestionID: question, Awarded: 3, Feedback: " good "}}}} {
		view, err := s.GradeAttempt(context.Background(), actor, access, r.latest.ID, input)
		if err != nil || r.latest.State != domain.AttemptReleased || r.latest.ReleasedAt == nil || view.GradeChanged || len(grades.revisions) != 0 {
			t.Fatalf("no-op state=%s changed=%v revisions=%d err=%v", r.latest.State, view.GradeChanged, len(grades.revisions), err)
		}
	}
}

func TestPartialGradeRevisionRequiresReasonAndAudit(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	tenant, learner, evaluator, assessment, question := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	points := 3
	r := &resultAttemptRepo{latest: domain.Attempt{ID: uuid.New(), TenantID: tenant, AssessmentID: assessment, LearnerUserID: learner, State: domain.AttemptSubmitted, TotalScore: 3, ManualScore: 3, Answers: []domain.Answer{{ID: uuid.New(), QuestionID: question, KindSnapshot: domain.QuestionEssay, MaxPoints: 5, AwardedPoints: &points, Feedback: "old"}, {ID: uuid.New(), QuestionID: uuid.New(), KindSnapshot: domain.QuestionEssay, MaxPoints: 5}}}}
	grades := &resultGradeRepo{}
	s := NewService(resultFactory{resultRepos{assessment: resultAssessmentRepo{assessment: domain.Assessment{ID: assessment}}, attempts: r, grades: grades}}, &expiryTx{}, expiryClock{now}, nil, nil, nil, expiryGate{})
	actor, access := authn.Actor{UserID: evaluator}, WorkspaceAccess{TenantID: tenant, Role: "instructor"}
	input := AttemptGradeInput{Answers: []GradedAnswerInput{{QuestionID: question, Awarded: 3, Feedback: "new"}}}
	_, err := s.GradeAttempt(context.Background(), actor, access, r.latest.ID, input)
	typed, ok := apperror.As(err)
	if !ok || typed.Code != apperror.CodeValidation || r.latest.Answers[0].Feedback != "old" || len(grades.revisions) != 0 {
		t.Fatalf("err=%v answer=%+v revisions=%d", err, r.latest.Answers[0], len(grades.revisions))
	}
	input.Reason = "feedback correction"
	view, err := s.GradeAttempt(context.Background(), actor, access, r.latest.ID, input)
	if err != nil || !view.GradeChanged || r.latest.State != domain.AttemptSubmitted || len(grades.revisions) != 1 || *grades.revisions[0].PreviousScore != 3 || *grades.revisions[0].NewScore != 3 {
		t.Fatalf("view=%+v revisions=%+v err=%v", view, grades.revisions, err)
	}
}
