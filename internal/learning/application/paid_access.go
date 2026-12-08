package application

import (
	"context"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/internal/learning/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
)

// GrantPaidAccess turns a verified commerce payment into an active enrollment.
// Commerce owns the order and payment; learning owns the enrollment row, so the
// grant runs here rather than in the commerce module. It is idempotent: a
// repeated grant for an already-enrolled learner is a no-op.
//
// Order id is accepted for audit correlation only; learning never reads commerce
// tables. Capacity is not re-checked because the seat was already paid for and
// checkout is responsible for that check before taking money.
func (s *Service) GrantPaidAccess(ctx context.Context, tenantID, offeringID, learnerID, orderID uuid.UUID) error {
	_ = orderID
	now := s.now()
	return s.tx.Do(ctx, tenantScope(learnerID, tenantID), func(exec db.Executor) error {
		repos := s.repos.For(exec)
		if _, err := repos.Offerings().GetForUpdate(ctx, tenantID, offeringID); err != nil {
			return err
		}
		existing, err := repos.Enrollments().GetByOfferingLearner(ctx, tenantID, offeringID, learnerID)
		if err != nil {
			if e, ok := apperror.As(err); !ok || e.Code != apperror.CodeNotFound {
				return err
			}
			id := learnerID
			return repos.Enrollments().Create(ctx, &domain.Enrollment{
				ID: uuid.New(), TenantID: tenantID, OfferingID: offeringID,
				LearnerUserID: &id, State: domain.EnrollmentEnrolled,
				EnrolledAt: &now, CreatedAt: now, UpdatedAt: now,
			})
		}
		if existing.State == domain.EnrollmentEnrolled {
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
	})
}

// RevokePaidAccess removes access after a full refund. A learner who was never
// enrolled is a no-op so a retried refund webhook cannot fail on timing.
func (s *Service) RevokePaidAccess(ctx context.Context, tenantID, offeringID, learnerID, orderID uuid.UUID, reason string) error {
	_ = orderID
	_ = reason
	now := s.now()
	return s.tx.Do(ctx, tenantScope(learnerID, tenantID), func(exec db.Executor) error {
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
	})
}
