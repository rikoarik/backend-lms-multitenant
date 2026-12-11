package application

import (
	"context"
	"testing"
	"time"

	"github.com/dexotic/dexotic-lms/backend/internal/assessment/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
	"github.com/google/uuid"
)

type assignmentAccessAssignmentRepo struct {
	row domain.Assignment
}

func (r *assignmentAccessAssignmentRepo) Create(_ context.Context, _ *domain.Assignment) error {
	return nil
}

func (r *assignmentAccessAssignmentRepo) Update(_ context.Context, _ *domain.Assignment) error {
	return nil
}

func (r *assignmentAccessAssignmentRepo) Get(_ context.Context, _, id uuid.UUID) (*domain.Assignment, error) {
	if r.row.ID != id {
		return nil, apperror.New(apperror.CodeNotFound, "assignment not found")
	}
	found := r.row
	return &found, nil
}

func (r *assignmentAccessAssignmentRepo) List(
	_ context.Context, _ uuid.UUID, _ *uuid.UUID,
) ([]domain.Assignment, error) {
	return []domain.Assignment{r.row}, nil
}

type assignmentAccessSubmissionRepo struct {
	row *domain.Submission
}

func (r *assignmentAccessSubmissionRepo) Upsert(_ context.Context, s *domain.Submission) error {
	copied := *s
	r.row = &copied
	return nil
}

func (r *assignmentAccessSubmissionRepo) Update(_ context.Context, s *domain.Submission) error {
	copied := *s
	r.row = &copied
	return nil
}

func (r *assignmentAccessSubmissionRepo) Get(_ context.Context, _, _, _ uuid.UUID) (*domain.Submission, error) {
	if r.row == nil {
		return nil, apperror.New(apperror.CodeNotFound, "submission not found")
	}
	copied := *r.row
	return &copied, nil
}

func (r *assignmentAccessSubmissionRepo) GetByID(_ context.Context, _, _ uuid.UUID) (*domain.Submission, error) {
	return r.Get(context.Background(), uuid.Nil, uuid.Nil, uuid.Nil)
}

func (r *assignmentAccessSubmissionRepo) ListForAssignment(
	_ context.Context, _, _ uuid.UUID,
) ([]domain.Submission, error) {
	if r.row == nil {
		return nil, nil
	}
	return []domain.Submission{*r.row}, nil
}

func (r *assignmentAccessSubmissionRepo) CountForAssignment(_ context.Context, _, _ uuid.UUID) (int, int, error) {
	return 0, 0, nil
}

type assignmentAccessRepos struct {
	Repos
	assignments *assignmentAccessAssignmentRepo
	submissions *assignmentAccessSubmissionRepo
}

func (r assignmentAccessRepos) Assignments() AssignmentRepo { return r.assignments }
func (r assignmentAccessRepos) Submissions() SubmissionRepo { return r.submissions }

type assignmentAccessFactory struct{ repos assignmentAccessRepos }

func (f assignmentAccessFactory) For(db.Executor) Repos { return f.repos }

type assignmentAccessEnrollment struct {
	enrolled bool
}

func (g assignmentAccessEnrollment) ActiveCourseOffering(
	_ context.Context, _ authn.Actor, _ WorkspaceAccess, _, _ uuid.UUID,
) (uuid.UUID, bool, error) {
	if !g.enrolled {
		return uuid.Nil, false, nil
	}
	return uuid.New(), true, nil
}

func (assignmentAccessEnrollment) CheckActiveOfferingInTx(
	_ context.Context, _ db.Executor, _ authn.Actor, _ WorkspaceAccess, _, _ uuid.UUID,
) error {
	return nil
}

func TestLearnerAssignmentGate(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name        string
		status      domain.AssignmentStatus
		enrolled    bool
		nilGate     bool
		readCode    apperror.Code // "" means success
		saveCode    apperror.Code // "" means success
		missing     bool
		wantSubText string
	}{
		{name: "draft hidden", status: domain.AssignmentDraft, enrolled: true,
			readCode: apperror.CodeNotFound, saveCode: apperror.CodeNotFound},
		{name: "unknown hidden", status: domain.AssignmentStatus("unknown"), enrolled: true,
			readCode: apperror.CodeNotFound, saveCode: apperror.CodeNotFound},
		{name: "missing", status: domain.AssignmentOpen, enrolled: true,
			readCode: apperror.CodeNotFound, saveCode: apperror.CodeNotFound, missing: true},
		{name: "closed readable not writable", status: domain.AssignmentClosed, enrolled: true,
			saveCode: apperror.CodeConflict},
		{name: "open unenrolled", status: domain.AssignmentOpen, enrolled: false,
			readCode: apperror.CodeDenied, saveCode: apperror.CodeDenied},
		{name: "open enrolled", status: domain.AssignmentOpen, enrolled: true,
			wantSubText: "learner work"},
		{name: "open nil enrollment gate", status: domain.AssignmentOpen, enrolled: true, nilGate: true,
			readCode: apperror.CodeUnavailable, saveCode: apperror.CodeUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tenant, learner, id, courseID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
			assignment := domain.Assignment{
				ID: id, TenantID: tenant, CourseID: courseID, Status: tc.status,
			}
			repos := assignmentAccessRepos{
				assignments: &assignmentAccessAssignmentRepo{row: assignment},
				submissions: &assignmentAccessSubmissionRepo{},
			}
			var enrollment EnrollmentGate
			if !tc.nilGate {
				enrollment = assignmentAccessEnrollment{enrolled: tc.enrolled}
			}
			s := NewService(
				assignmentAccessFactory{repos}, &expiryTx{},
				expiryClock{now}, nil, nil, enrollment, expiryGate{},
			)
			actor, access := authn.Actor{UserID: learner}, WorkspaceAccess{TenantID: tenant}
			requestID := id
			if tc.missing {
				requestID = uuid.New()
			}

			view, err := s.GetLearnerAssignment(context.Background(), actor, access, requestID)
			if tc.readCode == "" {
				if err != nil {
					t.Fatalf("read: unexpected error %v", err)
				}
				if view.Assignment.ID != id {
					t.Fatalf("read: assignment=%v want %v", view.Assignment.ID, id)
				}
			} else if typed, ok := apperror.As(err); !ok || typed.Code != tc.readCode {
				t.Fatalf("read: err=%v want code %s", err, tc.readCode)
			}

			view, err = s.SaveLearnerSubmission(
				context.Background(), actor, access, requestID, "learner work")
			if tc.saveCode == "" {
				if err != nil {
					t.Fatalf("save: unexpected error %v", err)
				}
				if view.Submission == nil || view.Submission.TextContent != tc.wantSubText {
					t.Fatalf("save: submission=%+v want text %q", view.Submission, tc.wantSubText)
				}
				if view.Submission.State != domain.SubmissionSubmitted {
					t.Fatalf("save: state=%s want submitted", view.Submission.State)
				}
			} else if typed, ok := apperror.As(err); !ok || typed.Code != tc.saveCode {
				t.Fatalf("save: err=%v want code %s", err, tc.saveCode)
			}
		})
	}
}
