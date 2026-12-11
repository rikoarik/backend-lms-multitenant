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

type resultAssessmentRepo struct {
	AssessmentRepo
	assessment domain.Assessment
}

func (r resultAssessmentRepo) Get(context.Context, uuid.UUID, uuid.UUID) (*domain.Assessment, error) {
	a := r.assessment
	return &a, nil
}
func (r resultAssessmentRepo) GetForUpdate(ctx context.Context, tenantID, id uuid.UUID) (*domain.Assessment, error) {
	return r.Get(ctx, tenantID, id)
}

type resultAttemptRepo struct {
	AttemptRepo
	latest  domain.Attempt
	history []domain.Attempt
}

func (r *resultAttemptRepo) Latest(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*domain.Attempt, error) {
	a := r.latest
	return &a, nil
}
func (r *resultAttemptRepo) Get(context.Context, uuid.UUID, uuid.UUID) (*domain.Attempt, error) {
	a := r.latest
	return &a, nil
}
func (r *resultAttemptRepo) GetForUpdate(ctx context.Context, tenantID, id uuid.UUID) (*domain.Attempt, error) {
	return r.Get(ctx, tenantID, id)
}
func (r *resultAttemptRepo) ListForLearner(context.Context, uuid.UUID, uuid.UUID) ([]domain.Attempt, error) {
	return r.history, nil
}
func (r *resultAttemptRepo) ListAnswers(context.Context, uuid.UUID, uuid.UUID) ([]domain.Answer, error) {
	return append([]domain.Answer(nil), r.latest.Answers...), nil
}
func (r *resultAttemptRepo) UpdateAnswer(_ context.Context, a *domain.Answer) error {
	for i := range r.latest.Answers {
		if r.latest.Answers[i].ID == a.ID {
			r.latest.Answers[i] = *a
		}
	}
	return nil
}
func (r *resultAttemptRepo) Update(_ context.Context, a *domain.Attempt) error {
	r.latest = *a
	return nil
}

type resultRepos struct {
	Repos
	assessment resultAssessmentRepo
	attempts   *resultAttemptRepo
	grades     *resultGradeRepo
}

func (r resultRepos) Assessments() AssessmentRepo { return r.assessment }
func (r resultRepos) Attempts() AttemptRepo       { return r.attempts }
func (r resultRepos) Grades() GradeRepo           { return r.grades }

type resultGradeRepo struct {
	GradeRepo
	revisions []domain.GradeRevision
}

func (r *resultGradeRepo) CreateRevision(_ context.Context, rev *domain.GradeRevision) error {
	r.revisions = append(r.revisions, *rev)
	return nil
}

type resultFactory struct{ repos resultRepos }

func (f resultFactory) For(db.Executor) Repos { return f.repos }

func TestLearnerResultUsesAttemptScopedRelease(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	tenant, learner, assessmentID := uuid.New(), uuid.New(), uuid.New()
	for _, tc := range []struct {
		name       string
		state      domain.AttemptState
		release    domain.ResultRelease
		releasedAt *time.Time
		want       string
	}{
		{"later submitted attempt with older publication", domain.AttemptSubmitted, domain.ReleaseManual, nil, "pending"},
		{"later graded attempt with older publication", domain.AttemptGraded, domain.ReleaseManual, nil, "pending"},
		{"released attempt", domain.AttemptReleased, domain.ReleaseManual, &now, "released"},
		{"inconsistent released state", domain.AttemptReleased, domain.ReleaseManual, nil, "pending"},
		{"withheld overrides stale marker", domain.AttemptWithheld, domain.ReleaseManual, &now, "withheld"},
		{"immediate graded", domain.AttemptGraded, domain.ReleaseImmediate, nil, "released"},
		{"immediate ungraded", domain.AttemptSubmitted, domain.ReleaseImmediate, nil, "pending"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			points := 4
			attempt := domain.Attempt{ID: uuid.New(), TenantID: tenant, AssessmentID: assessmentID, LearnerUserID: learner, State: tc.state, ReleasedAt: tc.releasedAt, ObjectiveScore: 4, TotalScore: 4, Answers: []domain.Answer{{CorrectSnapshot: []string{"secret"}, AcceptableSnapshot: []string{"secret"}, AwardedPoints: &points, Feedback: "private feedback", GradedBy: &learner, GradedAt: &now, Answer: []string{"learner answer"}}}}
			older := attempt
			older.ID, older.State, older.ReleasedAt = uuid.New(), domain.AttemptReleased, &now
			r := &resultAttemptRepo{latest: attempt, history: []domain.Attempt{older, attempt, {AssessmentID: uuid.New()}}}
			before := learnerResultAnswers(r.latest.Answers, true)
			s := NewService(resultFactory{resultRepos{assessment: resultAssessmentRepo{assessment: domain.Assessment{ID: assessmentID, Release: tc.release}}, attempts: r}}, &expiryTx{}, expiryClock{now}, nil, nil, nil, expiryGate{})
			view, err := s.GetLearnerResult(context.Background(), authn.Actor{UserID: learner}, WorkspaceAccess{TenantID: tenant}, assessmentID)
			if err != nil || view.State != tc.want {
				t.Fatalf("state=%s err=%v", view.State, err)
			}
			if len(view.Answers) != 1 {
				t.Fatalf("answers=%v", view.Answers)
			}
			if got := len(view.Answers[0].CorrectSnapshot) > 0 || len(view.Answers[0].AcceptableSnapshot) > 0; got != (tc.want == "released") {
				t.Fatalf("key exposure=%v", got)
			}
			released := tc.want == "released"
			if (view.Attempt.TotalScore != nil) != released || (view.Attempt.Answers[0].AwardedPoints != nil) != released || (view.Answers[0].Feedback != "") != released {
				t.Fatalf("latest projection leaked or withheld released data: %+v", view)
			}
			if !released && (view.Attempt.Answers[0].Feedback != "" || len(view.Attempt.Answers[0].CorrectSnapshot) != 0 || view.Attempt.Answers[0].GradedBy != nil || view.Attempt.Answers[0].GradedAt != nil) {
				t.Fatalf("unreleased raw attempt leaked grading: %+v", view.Attempt.Answers[0])
			}
			if len(view.History) != 2 || view.History[0].TotalScore == nil || view.History[0].Answers[0].Feedback == "" {
				t.Fatalf("released history missing: %+v", view.History)
			}
			historyReleased := tc.state == domain.AttemptReleased && tc.releasedAt != nil
			if (view.History[1].TotalScore != nil) != historyReleased || (view.History[1].Answers[0].AwardedPoints != nil) != historyReleased {
				t.Fatalf("history used latest release policy: %+v", view.History[1])
			}
			if !reflect.DeepEqual(before, r.latest.Answers) {
				t.Fatalf("projection mutated repository answers: %+v", r.latest.Answers)
			}
			view.Answers[0].Answer[0] = "changed"
			if r.latest.Answers[0].Answer[0] != "learner answer" {
				t.Fatal("projection aliases repository answer slice")
			}
		})
	}
}

func TestPartialManualGradeRemainsSubmitted(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	tenant, assessor, learner, assessmentID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	q1, q2 := uuid.New(), uuid.New()
	r := &resultAttemptRepo{latest: domain.Attempt{ID: uuid.New(), TenantID: tenant, AssessmentID: assessmentID, LearnerUserID: learner, State: domain.AttemptSubmitted, Answers: []domain.Answer{{ID: uuid.New(), QuestionID: q1, KindSnapshot: domain.QuestionEssay, MaxPoints: 5}, {ID: uuid.New(), QuestionID: q2, KindSnapshot: domain.QuestionEssay, MaxPoints: 5}}}}
	s := NewService(resultFactory{resultRepos{assessment: resultAssessmentRepo{assessment: domain.Assessment{ID: assessmentID, Release: domain.ReleaseImmediate}}, attempts: r}}, &expiryTx{}, expiryClock{now}, nil, nil, nil, expiryGate{})
	actor, access := authn.Actor{UserID: assessor}, WorkspaceAccess{TenantID: tenant, Role: "instructor"}
	_, err := s.GradeAttempt(context.Background(), actor, access, r.latest.ID, AttemptGradeInput{Answers: []GradedAnswerInput{{QuestionID: q1, Awarded: 4}}})
	if err != nil || r.latest.State != domain.AttemptSubmitted {
		t.Fatalf("state=%s err=%v", r.latest.State, err)
	}
	_, err = s.GradeAttempt(context.Background(), actor, access, r.latest.ID, AttemptGradeInput{Answers: []GradedAnswerInput{{QuestionID: q2, Awarded: 3}}})
	if err != nil || r.latest.State != domain.AttemptGraded || r.latest.TotalScore != 7 {
		t.Fatalf("state=%s total=%d err=%v", r.latest.State, r.latest.TotalScore, err)
	}
}
