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

type enrollmentDirectory struct {
	guard *scopeGuard
	ref   *UserRef
	err   error
}

func (d enrollmentDirectory) LookupByEmail(context.Context, uuid.UUID, string) (*UserRef, error) {
	d.guard.enter("enrollment directory lookup")
	defer d.guard.leave()
	return d.ref, d.err
}
func (enrollmentDirectory) LookupByID(context.Context, uuid.UUID, uuid.UUID) (*UserRef, error) {
	return nil, nil
}
func (enrollmentDirectory) LookupByIDs(context.Context, uuid.UUID, []uuid.UUID) (map[uuid.UUID]UserRef, error) {
	return nil, nil
}

type enrollmentIdentityRepo struct {
	EnrollmentRepo
	current *domain.Enrollment
	updated bool
}

func (r *enrollmentIdentityRepo) CountByState(context.Context, uuid.UUID, uuid.UUID, domain.EnrollmentState) (int, error) {
	return 0, nil
}
func (r *enrollmentIdentityRepo) GetByOfferingEmail(context.Context, uuid.UUID, uuid.UUID, string) (*domain.Enrollment, error) {
	return r.current, nil
}
func (r *enrollmentIdentityRepo) Update(_ context.Context, e *domain.Enrollment) error {
	r.updated = true
	r.current = e
	return nil
}

type enrollmentIdentityRepos struct {
	stubRepos
	enrollmentsRepo *enrollmentIdentityRepo
}

func (r enrollmentIdentityRepos) Enrollments() EnrollmentRepo { return r.enrollmentsRepo }

type enrollmentIdentityFactory struct{ repos enrollmentIdentityRepos }

func (f enrollmentIdentityFactory) For(db.Executor) Repos { return f.repos }

func TestEnrollmentIdentityLookupAndOwnership(t *testing.T) {
	ctx := context.Background()
	actor, access := ownerAccess()
	offeringID := uuid.New()
	linkedID := uuid.New()
	for _, tc := range []struct {
		name       string
		email      string
		ref        *UserRef
		lookupErr  error
		wantCode   apperror.Code
		wantTx     int
		wantUpdate bool
	}{
		{name: "directory failure is returned", email: "learner@example.test", lookupErr: errors.New("directory offline"), wantTx: 0},
		{name: "another account cannot replace a link", email: "learner@example.test", ref: &UserRef{ID: uuid.New()}, wantCode: apperror.CodeConflict, wantTx: 1},
		{name: "matching member can be revoked", email: "learner@example.test", ref: &UserRef{ID: linkedID}, wantTx: 1, wantUpdate: true},
		{name: "self cannot take over linked account", email: actor.Email, wantCode: apperror.CodeConflict, wantTx: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			guard := &scopeGuard{t: t}
			tx := &countingTransactor{guard: guard}
			row := &enrollmentIdentityRepo{current: &domain.Enrollment{LearnerUserID: &linkedID, State: domain.EnrollmentInvited}}
			repos := enrollmentIdentityRepos{stubRepos: stubRepos{offerings: []domain.Offering{{ID: offeringID}}}, enrollmentsRepo: row}
			svc := NewService(enrollmentIdentityFactory{repos: repos}, tx, fixedClock{}, enrollmentDirectory{guard: guard, ref: tc.ref, err: tc.lookupErr}, nil, openGate{})
			_, err := svc.ApplyEnrollment(ctx, actor, access, offeringID, tc.email, domain.ActionRevoke, "")
			if tc.lookupErr != nil && !errors.Is(err, tc.lookupErr) {
				t.Fatalf("expected lookup error, got %v", err)
			}
			if tc.wantCode != "" {
				if e, ok := apperror.As(err); !ok || e.Code != tc.wantCode {
					t.Fatalf("expected %s, got %v", tc.wantCode, err)
				}
			} else if tc.lookupErr == nil && err != nil {
				t.Fatal(err)
			}
			if tx.calls != tc.wantTx || row.updated != tc.wantUpdate {
				t.Fatalf("transactions=%d updated=%v", tx.calls, row.updated)
			}
		})
	}
}
