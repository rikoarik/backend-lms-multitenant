package application

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/assessment/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

type rulesLockRepo struct {
	AssessmentRepo
	row     domain.Assessment
	locks   int
	updates int
}

func (r *rulesLockRepo) GetForUpdate(_ context.Context, tenant, id uuid.UUID) (*domain.Assessment, error) {
	if tenant != r.row.TenantID || id != r.row.ID {
		return nil, apperror.New(apperror.CodeNotFound, "assessment not found")
	}
	r.locks++
	a := r.row
	return &a, nil
}

func (r *rulesLockRepo) Update(_ context.Context, a *domain.Assessment) error {
	r.updates++
	r.row = *a
	return nil
}

type rulesLockQuestions struct{ QuestionRepo }

func (rulesLockQuestions) ListByPool(context.Context, uuid.UUID, uuid.UUID) ([]domain.Question, error) {
	return []domain.Question{{Status: domain.QuestionApproved, Points: 5}}, nil
}

type rulesLockRepos struct {
	Repos
	assessment *rulesLockRepo
}

func (r rulesLockRepos) Assessments() AssessmentRepo { return r.assessment }
func (r rulesLockRepos) Questions() QuestionRepo     { return rulesLockQuestions{} }

type rulesLockFactory struct{ repos rulesLockRepos }

func (f rulesLockFactory) For(db.Executor) Repos { return f.repos }

func TestAssessmentRulesAndPublishUseSharedLock(t *testing.T) {
	for _, publishFirst := range []bool{true, false} {
		name := "save then publish"
		if publishFirst {
			name = "publish then save"
		}
		t.Run(name, func(t *testing.T) {
			tenant, id, course, pool := uuid.New(), uuid.New(), uuid.New(), uuid.New()
			r := &rulesLockRepo{row: domain.Assessment{ID: id, TenantID: tenant, CourseID: course, PoolID: &pool, Title: "Original", Status: domain.AssessmentDraft, AttemptsAllowed: 1, TimeLimitMinutes: 30, QuestionCount: 1, PassScore: 70}}
			s := NewService(rulesLockFactory{rulesLockRepos{assessment: r}}, &expiryTx{}, nil, nil, nil, nil, expiryGate{})
			actor := authn.Actor{UserID: uuid.New()}
			access := WorkspaceAccess{TenantID: tenant, Role: "instructor"}
			input := AssessmentInput{CourseID: course, PoolID: &pool, Title: "Updated", AttemptsAllowed: 1, TimeLimitMinutes: 30, QuestionCount: 1, PassScore: 70}
			publish := func() error {
				_, err := s.PublishAssessment(context.Background(), actor, access, id, "ready", true)
				return err
			}
			save := func() error {
				_, err := s.SaveAssessmentRules(context.Background(), actor, access, id, input)
				return err
			}
			if publishFirst {
				if err := publish(); err != nil {
					t.Fatal(err)
				}
				err := save()
				typed, ok := apperror.As(err)
				if !ok || typed.Code != apperror.CodeConflict {
					t.Fatalf("save after publish: %v", err)
				}
				if r.row.Title != "Original" || r.updates != 1 {
					t.Fatalf("published rules changed: %+v, updates=%d", r.row, r.updates)
				}
			} else {
				if err := save(); err != nil {
					t.Fatal(err)
				}
				if err := publish(); err != nil {
					t.Fatal(err)
				}
				if r.row.Title != "Updated" || r.updates != 2 {
					t.Fatalf("published rules missing edit: %+v, updates=%d", r.row, r.updates)
				}
			}
			if r.locks != 2 || r.row.Status != domain.AssessmentPublished || r.row.PublishedAt == nil {
				t.Fatalf("locks=%d assessment=%+v", r.locks, r.row)
			}
		})
	}
}
