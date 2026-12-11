package application

import (
	"context"
	"time"

	"github.com/dexotic/dexotic-lms/backend/internal/live/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

func (s *Service) checkParticipation(ctx context.Context, exec db.Executor, actor authn.Actor, session *domain.Session, now time.Time) error {
	if err := checkParticipationWindow(session, now); err != nil {
		return err
	}
	if session.BranchID != nil {
		return apperror.New(apperror.CodeDenied, "branch eligibility is not available for this session")
	}
	if session.OfferingID == nil {
		return apperror.New(apperror.CodeDenied, "this session has no offering with a verified participant list")
	}
	if s.eligibility == nil {
		return apperror.New(apperror.CodeUnavailable, "participation eligibility is not configured")
	}
	err := s.eligibility.CheckUnscopedOfferingEnrollmentInTx(ctx, exec, actor, session.TenantID, *session.OfferingID)
	if notFound(err) {
		return apperror.New(apperror.CodeDenied, "the session offering is unavailable")
	}
	return err
}

func checkParticipationWindow(session *domain.Session, now time.Time) error {
	if !domain.CanJoinState(session.DerivedState(now)) || !now.Before(session.EndAt) {
		return apperror.New(apperror.CodeConflict, "the session is no longer accepting participation consent changes")
	}
	return nil
}

func (s *Service) canGrantParticipation(ctx context.Context, exec db.Executor, actor authn.Actor, session *domain.Session, now time.Time) (bool, error) {
	err := s.checkParticipation(ctx, exec, actor, session, now)
	if err == nil {
		return true, nil
	}
	if typed, ok := apperror.As(err); ok && (typed.Code == apperror.CodeDenied || typed.Code == apperror.CodeConflict || typed.Code == apperror.CodeUnavailable) {
		return false, nil
	}
	return false, err
}
