package application

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/corporate/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// AssignPath assigns an active path to an employee with a server-owned due date.
func (s *Service) AssignPath(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in AssignmentInput) (*domain.Assignment, error) {
	if !domain.CanAssignCorporate(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "assignments require a supervisor or administrator grant")
	}
	if err := s.ensureCorporate(ctx, actor, access); err != nil {
		return nil, err
	}
	a := &domain.Assignment{
		ID: uuid.New(), TenantID: access.TenantID, PathID: in.PathID, LearnerUserID: in.LearnerUserID,
		GroupID: in.GroupID, DueAt: in.DueAt.UTC(), State: domain.AssignmentAssigned, CreatedAt: s.now(),
	}
	if err := domain.NormalizeAssignment(a); err != nil {
		return nil, validation(err)
	}
	if !a.DueAt.After(s.now()) {
		return nil, apperror.New(apperror.CodeValidation, "dueAt must be in the future")
	}
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		path, err := repos.Paths().Get(ctx, access.TenantID, in.PathID)
		if err != nil {
			return err
		}
		if path.State != domain.StateActive {
			return apperror.New(apperror.CodeConflict, "only an active path can be assigned")
		}
		return repos.Assignments().Create(ctx, a, actor.UserID)
	})
	if err != nil {
		return nil, err
	}
	return a, nil
}

// ExtendAssignment moves the due date of an assigned path and records why.
func (s *Service) ExtendAssignment(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID, in ExtensionInput) (*domain.Assignment, error) {
	if !domain.CanAssignCorporate(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "assignments require a supervisor or administrator grant")
	}
	if err := s.ensureCorporate(ctx, actor, access); err != nil {
		return nil, err
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return nil, apperror.New(apperror.CodeValidation, "an extension reason is required")
	}
	if in.DueAt.IsZero() || !in.DueAt.After(s.now()) {
		return nil, apperror.New(apperror.CodeValidation, "the new due date must be in the future")
	}
	var out *domain.Assignment
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		a, err := repos.Assignments().Get(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		if !domain.CanExtendAssignment(a.State) {
			return apperror.New(apperror.CodeConflict, "only an assigned path can be extended")
		}
		if err := repos.Assignments().Extend(ctx, access.TenantID, id, in.DueAt.UTC(), reason, actor.UserID, s.now()); err != nil {
			return err
		}
		updated, err := repos.Assignments().Get(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		out = updated
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// CompleteAssignment re-derives completion from the learning projection. It is
// the only way an assignment becomes completed; the client never posts a
// completion percentage or a completed flag.
func (s *Service) CompleteAssignment(ctx context.Context, actor authn.Actor, access WorkspaceAccess, id uuid.UUID) (*AssignmentView, error) {
	if !domain.CanAssignCorporate(access.Role) && access.Role != domain.RoleLearner {
		return nil, apperror.New(apperror.CodeDenied, "completion requires an assignment member grant")
	}
	if err := s.ensureCorporate(ctx, actor, access); err != nil {
		return nil, err
	}
	var out AssignmentView
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		a, err := repos.Assignments().Get(ctx, access.TenantID, id)
		if err != nil {
			return err
		}
		if access.Role == domain.RoleLearner && a.LearnerUserID != actor.UserID {
			return apperror.New(apperror.CodeDenied, "a learner may only complete their own assignment")
		}
		if a.State != domain.AssignmentAssigned && a.State != domain.AssignmentCompleted {
			return apperror.New(apperror.CodeConflict, "the assignment is not open for completion")
		}
		path, err := repos.Paths().Get(ctx, access.TenantID, a.PathID)
		if err != nil {
			return err
		}
		courseIDs := make([]uuid.UUID, 0, len(path.Items))
		for _, item := range path.Items {
			if item.CourseID != nil {
				courseIDs = append(courseIDs, *item.CourseID)
			}
		}
		byCourse, err := repos.Completion().ByCourse(ctx, access.TenantID, a.LearnerUserID, courseIDs)
		if err != nil {
			return err
		}
		percent, completed, at := domain.PathCompletion(path.Items, byCourse)
		if !completed {
			return apperror.New(apperror.CodeConflict, "the learning path is not complete yet")
		}
		now := s.now()
		if a.State != domain.AssignmentCompleted {
			if at == nil {
				at = &now
			}
			if err := repos.Assignments().MarkCompleted(ctx, access.TenantID, id, *at); err != nil {
				return err
			}
			a.State = domain.AssignmentCompleted
			a.CompletedAt = at
		}
		out = AssignmentView{
			Assignment: *a, CompletionPercent: percent, Compliance: domain.Compliance(*a, now),
			ValidityExpiresAt: domain.ValidityExpiry(a.CompletedAt, path.ValidityDays),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// Evidence returns competency evidence filtered by learner and competency.
func (s *Service) Evidence(ctx context.Context, actor authn.Actor, access WorkspaceAccess, learnerID, competencyID *uuid.UUID) ([]domain.Evidence, error) {
	if err := s.ensureCorporate(ctx, actor, access); err != nil {
		return nil, err
	}
	if access.Role == domain.RoleLearner && learnerID != nil && *learnerID != actor.UserID {
		return nil, apperror.New(apperror.CodeDenied, "a learner may only read their own evidence")
	}
	if access.Role == domain.RoleLearner && learnerID == nil {
		learnerID = &actor.UserID
	}
	var out []domain.Evidence
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		items, err := s.repos.For(exec).Evidence().List(ctx, access.TenantID, learnerID, competencyID)
		if err != nil {
			return err
		}
		out = items
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// RecordEvidence stores a competency score with an explicit source.
func (s *Service) RecordEvidence(ctx context.Context, actor authn.Actor, access WorkspaceAccess, in EvidenceInput) (*domain.Evidence, error) {
	if !domain.CanAssessCorporate(access.Role) {
		return nil, apperror.New(apperror.CodeDenied, "competency evidence requires an instructor or supervisor grant")
	}
	if err := s.ensureCorporate(ctx, actor, access); err != nil {
		return nil, err
	}
	var out *domain.Evidence
	err := s.tx.Do(ctx, tenantScope(actor.UserID, access.TenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		competency, err := repos.Competencies().Get(ctx, access.TenantID, in.CompetencyID)
		if err != nil {
			return err
		}
		if err := domain.ValidateEvidence(in.Score, competency.ScaleMin, competency.ScaleMax, in.Source); err != nil {
			return validation(err)
		}
		e := &domain.Evidence{
			ID: uuid.New(), TenantID: access.TenantID, CompetencyID: in.CompetencyID,
			LearnerID: in.LearnerID, Score: in.Score, Source: strings.TrimSpace(in.Source),
			Note: strings.TrimSpace(in.Note), AssessedBy: &actor.UserID, CreatedAt: s.now(),
		}
		if err := repos.Evidence().Create(ctx, e); err != nil {
			return err
		}
		out = e
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
