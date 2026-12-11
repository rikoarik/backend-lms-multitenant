package application

import (
	"context"
	"time"

	"github.com/dexotic/dexotic-lms/internal/live/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
)

// checkParticipationWithAccess implements L3: branch grant first, then the
// existing offering enrollment check when an offering exists.
func (s *Service) checkParticipationWithAccess(
	ctx context.Context, exec db.Executor, actor authn.Actor, access WorkspaceAccess,
	session *domain.Session, now time.Time,
) error {
	if !access.CanAccessBranch(session.BranchID) {
		return apperror.New(apperror.CodeDenied, "branch access denied for this session")
	}
	if err := checkParticipationWindow(session, now); err != nil {
		return err
	}
	if session.OfferingID == nil {
		return apperror.New(apperror.CodeDenied, "this session has no offering with a verified participant list")
	}
	if s.eligibility == nil {
		return apperror.New(apperror.CodeUnavailable, "participation eligibility is not configured")
	}
	err := s.eligibility.CheckOfferingEnrollmentInTx(
		ctx, exec, actor, session.TenantID, *session.OfferingID, access.CanAccessBranch,
	)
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

func (s *Service) canGrantParticipationWithAccess(
	ctx context.Context, exec db.Executor, actor authn.Actor, access WorkspaceAccess,
	session *domain.Session, now time.Time,
) (bool, error) {
	err := s.checkParticipationWithAccess(ctx, exec, actor, access, session, now)
	if err == nil {
		return true, nil
	}
	if typed, ok := apperror.As(err); ok && (typed.Code == apperror.CodeDenied || typed.Code == apperror.CodeConflict || typed.Code == apperror.CodeUnavailable) {
		return false, nil
	}
	return false, err
}
