package application

import (
	"context"
	"errors"
	"testing"

	"github.com/dexotic/dexotic-lms/backend/internal/learning/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
	"github.com/google/uuid"
)

type verifiedPaidIdentity struct {
	email string
	err   error
	exec  db.Executor
}

func (d *verifiedPaidIdentity) VerifiedEmail(_ context.Context, exec db.Executor, _, _ uuid.UUID) (string, error) {
	d.exec = exec
	return d.email, d.err
}

type identityPaidEnrollments struct {
	EnrollmentRepo
	byEmail  *domain.Enrollment
	emailErr error
	created  *domain.Enrollment
	updated  *domain.Enrollment
}

func (r *identityPaidEnrollments) GetByOfferingLearner(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*domain.Enrollment, error) {
	return nil, apperror.New(apperror.CodeNotFound, "not found")
}
func (r *identityPaidEnrollments) GetByOfferingEmail(context.Context, uuid.UUID, uuid.UUID, string) (*domain.Enrollment, error) {
	if r.emailErr != nil {
		return nil, r.emailErr
	}
	if r.byEmail == nil {
		return nil, apperror.New(apperror.CodeNotFound, "not found")
	}
	return r.byEmail, nil
}
func (r *identityPaidEnrollments) Create(_ context.Context, e *domain.Enrollment) error {
	r.created = e
	return nil
}
func (r *identityPaidEnrollments) Update(_ context.Context, e *domain.Enrollment) error {
	r.updated = e
	return nil
}

func TestPaidGrantRequiresVerifiedIdentityAndUsesEmail(t *testing.T) {
	tenant, offering, learner, order := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	failure := errors.New("identity unavailable")
	other := uuid.New()
	for _, tc := range []struct {
		name, email string
		identityErr error
		existing    *domain.Enrollment
		wantError   bool
		wantUpdate  bool
	}{
		{name: "verified", email: " Learner@Example.com "},
		{name: "missing email", wantError: true},
		{name: "unverified or unavailable", identityErr: failure, wantError: true},
		{name: "conflicting owner", email: "learner@example.com", existing: &domain.Enrollment{LearnerUserID: &other}, wantError: true},
		{name: "existing invitation", email: "learner@example.com", existing: &domain.Enrollment{LearnerEmail: "learner@example.com", State: domain.EnrollmentInvited}, wantUpdate: true},
		{name: "unlinked active enrollment", email: "learner@example.com", existing: &domain.Enrollment{LearnerEmail: "learner@example.com", State: domain.EnrollmentEnrolled}, wantUpdate: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := &identityPaidEnrollments{byEmail: tc.existing}
			factory := &paidFactory{repos: paidRepos{offerings: paidOffering{}, enrollments: rows}}
			svc := NewService(factory, nil, fixedClock{}, nil, nil, nil)
			identities := &verifiedPaidIdentity{email: tc.email, err: tc.identityErr}
			exec := &paidExecutor{}
			err := svc.GrantPaidAccess(context.Background(), exec, identities, tenant, offering, learner, order)
			if (err != nil) != tc.wantError {
				t.Fatalf("error=%v", err)
			}
			if factory.exec != exec || identities.exec != exec {
				t.Fatal("transaction executor not propagated")
			}
			if tc.wantError {
				if rows.created != nil || rows.updated != nil {
					t.Fatal("unexpected write")
				}
				return
			}
			e := rows.created
			if tc.wantUpdate {
				e = rows.updated
			}
			if e == nil || e.LearnerEmail != "learner@example.com" || e.LearnerUserID == nil || *e.LearnerUserID != learner || e.State != domain.EnrollmentEnrolled {
				t.Fatalf("enrollment=%+v", e)
			}
		})
	}
}
