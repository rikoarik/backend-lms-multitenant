package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dexotic/dexotic-lms/backend/internal/assessment/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
	"github.com/google/uuid"
)

type orderedAttemptRepo struct {
	AttemptRepo
	attempts    map[uuid.UUID]domain.Attempt
	locks       []uuid.UUID
	events      *[]string
	failLearner uuid.UUID
	failure     error
}

func (r *orderedAttemptRepo) Latest(_ context.Context, _, _, learner uuid.UUID) (*domain.Attempt, error) {
	if learner == r.failLearner && r.failure != nil {
		return nil, r.failure
	}
	a := r.attempts[learner]
	return &a, nil
}
func (r *orderedAttemptRepo) GetForUpdate(_ context.Context, _, id uuid.UUID) (*domain.Attempt, error) {
	*r.events = append(*r.events, "attempt lock")
	for _, a := range r.attempts {
		if a.ID == id {
			r.locks = append(r.locks, a.LearnerUserID)
			return &a, nil
		}
	}
	panic("unknown attempt")
}
func (r *orderedAttemptRepo) Update(context.Context, *domain.Attempt) error { return nil }

type orderedGradeRepo struct{ GradeRepo }

func (*orderedGradeRepo) CreatePublication(context.Context, *domain.GradePublication) error {
	return nil
}

func (*orderedGradeRepo) UpdatePublication(context.Context, *domain.GradePublication) error {
	return nil
}

func (*orderedGradeRepo) PublicationExists(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (bool, error) {
	return false, nil
}

type orderedRepos struct {
	Repos
	assessment trackedAssessment
	attempts   *orderedAttemptRepo
	grades     *orderedGradeRepo
}

func (r orderedRepos) Assessments() AssessmentRepo { return r.assessment }
func (r orderedRepos) Attempts() AttemptRepo       { return r.attempts }
func (r orderedRepos) Grades() GradeRepo           { return r.grades }

type orderedFactory struct{ repos orderedRepos }

func (f orderedFactory) For(db.Executor) Repos { return f.repos }

func TestPublishGradesDiscardsResultsAndPropagatesLookupFailure(t *testing.T) {
	tenant, assessor, assessment := uuid.New(), uuid.New(), uuid.New()
	low := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	high := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	failure := errors.New("database unavailable")
	events := []string{}
	attempts := &orderedAttemptRepo{attempts: map[uuid.UUID]domain.Attempt{
		low: {ID: uuid.New(), TenantID: tenant, AssessmentID: assessment, LearnerUserID: low, State: domain.AttemptGraded},
	}, events: &events, failLearner: high, failure: failure}
	s := NewService(orderedFactory{orderedRepos{assessment: trackedAssessment{assessment: domain.Assessment{ID: assessment}, events: &events}, attempts: attempts, grades: &orderedGradeRepo{}}}, &expiryTx{}, expiryClock{time.Now()}, nil, nil, nil, expiryGate{})
	out, err := s.PublishGrades(context.Background(), authn.Actor{UserID: assessor}, WorkspaceAccess{TenantID: tenant, Role: "instructor"}, assessment, []uuid.UUID{low, high}, "reviewed")
	if !errors.Is(err, failure) || out != nil {
		t.Fatalf("out=%v err=%v", out, err)
	}
}

func TestPublishGradesLocksInLearnerOrder(t *testing.T) {
	tenant, assessor, assessment := uuid.New(), uuid.New(), uuid.New()
	low := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	high := uuid.MustParse("00000000-0000-0000-0000-000000000002")
	events := []string{}
	attempts := &orderedAttemptRepo{attempts: map[uuid.UUID]domain.Attempt{}, events: &events}
	for _, learner := range []uuid.UUID{low, high} {
		attempts.attempts[learner] = domain.Attempt{ID: uuid.New(), TenantID: tenant, AssessmentID: assessment, LearnerUserID: learner, State: domain.AttemptGraded}
	}
	s := NewService(orderedFactory{orderedRepos{assessment: trackedAssessment{assessment: domain.Assessment{ID: assessment}, events: &events}, attempts: attempts, grades: &orderedGradeRepo{}}}, &expiryTx{}, expiryClock{time.Now()}, nil, nil, nil, expiryGate{})
	_, err := s.PublishGrades(context.Background(), authn.Actor{UserID: assessor}, WorkspaceAccess{TenantID: tenant, Role: "instructor"}, assessment, []uuid.UUID{high, low, high}, "reviewed")
	if err != nil || len(attempts.locks) != 2 || attempts.locks[0] != low || attempts.locks[1] != high {
		t.Fatalf("locks=%v err=%v", attempts.locks, err)
	}
	if len(events) != 3 || events[0] != "assessment lock" || events[1] != "attempt lock" || events[2] != "attempt lock" {
		t.Fatalf("lock order=%v", events)
	}
}
