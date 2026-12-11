package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dexotic/dexotic-lms/backend/internal/assessment/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
	"github.com/google/uuid"
)

type expiryRepo struct {
	AttemptRepo
	row       domain.Attempt
	updateErr error
	updates   int
}

func (r *expiryRepo) GetForUpdate(context.Context, uuid.UUID, uuid.UUID) (*domain.Attempt, error) {
	a := r.row
	return &a, nil
}
func (r *expiryRepo) Update(_ context.Context, a *domain.Attempt) error {
	r.updates++
	if r.updateErr != nil {
		return r.updateErr
	}
	r.row = *a
	return nil
}

type expiryRepos struct {
	Repos
	attempts *expiryRepo
}

func (r expiryRepos) Attempts() AttemptRepo { return r.attempts }

type expiryFactory struct{ repos expiryRepos }

func (f expiryFactory) For(db.Executor) Repos { return f.repos }

type expiryTx struct{ committed bool }

func (x *expiryTx) Do(_ context.Context, _ db.Scope, fn func(db.Executor) error) error {
	err := fn(nil)
	x.committed = err == nil
	return err
}

type expiryClock struct{ now time.Time }

func (c expiryClock) Now() time.Time { return c.now }

type expiryGate struct{}

func (expiryGate) LearningEnabled(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return true, nil
}

func TestExpiredAttemptCommitsBeforeConflict(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	for _, mode := range []string{"save", "submit"} {
		t.Run(mode, func(t *testing.T) {
			learner, tenant, id := uuid.New(), uuid.New(), uuid.New()
			deadline := now.Add(-time.Second)
			r := &expiryRepo{row: domain.Attempt{ID: id, LearnerUserID: learner, State: domain.AttemptInProgress, DeadlineAt: &deadline}}
			tx := &expiryTx{}
			s := NewService(expiryFactory{expiryRepos{attempts: r}}, tx, expiryClock{now}, nil, nil, nil, expiryGate{})
			actor, access := authn.Actor{UserID: learner}, WorkspaceAccess{TenantID: tenant}
			var err error
			if mode == "save" {
				_, err = s.SaveAttempt(context.Background(), actor, access, id, AttemptSaveInput{})
			} else {
				_, err = s.SubmitAttempt(context.Background(), actor, access, id, AttemptSaveInput{})
			}
			typed, ok := apperror.As(err)
			if !ok || typed.Code != apperror.CodeConflict || !tx.committed || r.row.State != domain.AttemptExpired {
				t.Fatalf("err=%v committed=%v state=%s", err, tx.committed, r.row.State)
			}
			broken := errors.New("update failed")
			r.row.State, r.updateErr, tx.committed = domain.AttemptInProgress, broken, false
			if mode == "save" {
				_, err = s.SaveAttempt(context.Background(), actor, access, id, AttemptSaveInput{})
			} else {
				_, err = s.SubmitAttempt(context.Background(), actor, access, id, AttemptSaveInput{})
			}
			if !errors.Is(err, broken) || tx.committed {
				t.Fatalf("write error hidden: %v, committed=%v", err, tx.committed)
			}
		})
	}
}
