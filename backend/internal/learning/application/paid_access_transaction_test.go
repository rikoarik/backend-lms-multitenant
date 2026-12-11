package application

import (
	"context"
	"errors"
	"testing"

	"github.com/dexotic/dexotic-lms/backend/internal/learning/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
	"github.com/google/uuid"
)

type paidExecutor struct{ db.Executor }
type paidFactory struct {
	exec  db.Executor
	repos Repos
}

func (f *paidFactory) For(exec db.Executor) Repos { f.exec = exec; return f.repos }

type paidRepos struct {
	Repos
	offerings   OfferingRepo
	enrollments EnrollmentRepo
}

func (r paidRepos) Offerings() OfferingRepo     { return r.offerings }
func (r paidRepos) Enrollments() EnrollmentRepo { return r.enrollments }

type paidOffering struct {
	OfferingRepo
	err error
}

func (o paidOffering) GetForUpdate(context.Context, uuid.UUID, uuid.UUID) (*domain.Offering, error) {
	return &domain.Offering{}, o.err
}

type paidEnrollment struct {
	EnrollmentRepo
	err error
}

func (e paidEnrollment) GetByOfferingLearner(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*domain.Enrollment, error) {
	return nil, e.err
}

func TestPaidAccessUsesCallerExecutorAndPropagatesErrors(t *testing.T) {
	for _, revoke := range []bool{false, true} {
		for _, failLock := range []bool{false, true} {
			failure := errors.New("repository failure")
			lockErr, readErr := error(nil), error(nil)
			if failLock {
				lockErr = failure
			} else {
				readErr = failure
			}
			f := &paidFactory{repos: paidRepos{offerings: paidOffering{err: lockErr}, enrollments: paidEnrollment{err: readErr}}}
			// A nil transactor makes any attempt to open a nested transaction fail.
			svc := NewService(f, nil, fixedClock{}, nil, nil, nil)
			exec := &paidExecutor{}
			tenant, offering, learner, order := uuid.New(), uuid.New(), uuid.New(), uuid.New()
			var err error
			if revoke {
				err = svc.RevokePaidAccess(context.Background(), exec, tenant, offering, learner, order, "reason")
			} else {
				err = svc.GrantPaidAccess(context.Background(), exec, nil, tenant, offering, learner, order)
			}
			if f.exec != exec || !errors.Is(err, failure) {
				t.Fatalf("revoke=%v lock=%v executor=%v error=%v", revoke, failLock, f.exec == exec, err)
			}
		}
	}
}
