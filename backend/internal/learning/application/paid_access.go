package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/learning/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// GrantPaidAccess turns a verified commerce payment into an active enrollment.
// Commerce owns the order and payment; learning owns the enrollment row, so the
// grant runs here rather than in the commerce module. It is idempotent: a
// repeated grant for an already-enrolled learner is a no-op.
//
// The caller supplies its tenant-scoped transaction; this operation never opens
// another one. Order ID is not yet persisted; learning never reads commerce
// tables. Capacity is not re-checked here. Checkout does not currently reserve
// seats, so paid-capacity enforcement remains unresolved.
func (s *Service) GrantPaidAccess(ctx context.Context, exec db.Executor, identities PaidIdentityDirectory, tenantID, offeringID, learnerID, orderID uuid.UUID) error {
	_ = orderID
	now := s.now()
	repos := s.repos.For(exec)
	if _, err := repos.Offerings().GetForUpdate(ctx, tenantID, offeringID); err != nil {
		return err
	}
	existing, err := repos.Enrollments().GetByOfferingLearner(ctx, tenantID, offeringID, learnerID)
	if err != nil {
		if e, ok := apperror.As(err); !ok || e.Code != apperror.CodeNotFound {
			return err
		}
		if identities == nil {
			return apperror.New(apperror.CodeUnavailable, "verified learner identity is unavailable")
		}
		email, err := identities.VerifiedEmail(ctx, exec, tenantID, learnerID)
		if err != nil {
			return err
		}
		email, err = domain.NormalizeEmail(email)
		if err != nil {
			return apperror.New(apperror.CodeUnavailable, "verified learner email is unavailable")
		}
		existing, err = repos.Enrollments().GetByOfferingEmail(ctx, tenantID, offeringID, email)
		if err != nil {
			if e, ok := apperror.As(err); !ok || e.Code != apperror.CodeNotFound {
				return err
			}
			id := learnerID
			return repos.Enrollments().Create(ctx, &domain.Enrollment{
				ID: uuid.New(), TenantID: tenantID, OfferingID: offeringID,
				LearnerUserID: &id, LearnerEmail: email, State: domain.EnrollmentEnrolled,
				EnrolledAt: &now, CreatedAt: now, UpdatedAt: now,
			})
		}
		if existing == nil || (existing.LearnerUserID != nil && *existing.LearnerUserID != learnerID) {
			return apperror.New(apperror.CodeConflict, "enrollment belongs to a different account")
		}
	}
	if existing.State == domain.EnrollmentEnrolled && existing.LearnerUserID != nil {
		return nil
	}
	id := learnerID
	existing.LearnerUserID = &id
	existing.State = domain.EnrollmentEnrolled
	existing.EnrolledAt = &now
	existing.EndedAt = nil
	existing.WaitlistPosition = nil
	existing.UpdatedAt = now
	return repos.Enrollments().Update(ctx, existing)
}

// RevokePaidAccess removes access after a full refund. A learner who was never
// enrolled is a no-op so a retried refund webhook cannot fail on timing.
func (s *Service) RevokePaidAccess(ctx context.Context, exec db.Executor, tenantID, offeringID, learnerID, orderID uuid.UUID, reason string) error {
	_ = orderID
	_ = reason
	now := s.now()
	repos := s.repos.For(exec)
	// Coordinate paid access changes with enrollment and assessment checks.
	if _, err := repos.Offerings().GetForUpdate(ctx, tenantID, offeringID); err != nil {
		return err
	}
	existing, err := repos.Enrollments().GetByOfferingLearner(ctx, tenantID, offeringID, learnerID)
	if err != nil {
		if e, ok := apperror.As(err); ok && e.Code == apperror.CodeNotFound {
			return nil
		}
		return err
	}
	if existing.State == domain.EnrollmentRevoked {
		return nil
	}
	existing.State = domain.EnrollmentRevoked
	existing.EndedAt = &now
	existing.UpdatedAt = now
	return repos.Enrollments().Update(ctx, existing)
}
