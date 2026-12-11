package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/identity/application"
	"github.com/dexotic/dexotic-lms/backend/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

type ResetDelivery struct {
	Sealer         DeliverySealer
	ResendInterval time.Duration
}

func (s ResetDelivery) QueueReset(ctx context.Context, exec db.Executor, reset *domain.PasswordReset, email, raw string, now time.Time) (bool, error) {
	if s.Sealer == nil || s.ResendInterval <= 0 {
		return false, apperror.New(apperror.CodeUnavailable, "password recovery delivery unavailable")
	}
	var recent bool
	if err := exec.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM password_resets WHERE user_id=$1 AND created_at>$2)`, reset.UserID, now.Add(-s.ResendInterval)).Scan(&recent); err != nil {
		return false, mapErr(err, "reset rate check failed")
	}
	if recent {
		return false, nil
	}
	payload, err := s.Sealer.Seal(reset.ID, application.IdentityMessage{Recipient: email, Token: raw, Purpose: "password_reset"})
	if err != nil {
		return false, apperror.New(apperror.CodeInternal, "reset encryption failed")
	}
	if err := EnqueueDelivery(ctx, exec, reset.ID, payload, reset.ExpiresAt, now); err != nil {
		return false, err
	}
	if err := identityAudit(ctx, exec, reset.UserID, "identity.password_reset_requested", now); err != nil {
		return false, err
	}
	return true, nil
}
func (s ResetDelivery) AuditResetCompleted(ctx context.Context, exec db.Executor, userID uuid.UUID, now time.Time) error {
	return identityAudit(ctx, exec, userID, "identity.password_reset_completed", now)
}
func identityAudit(ctx context.Context, exec db.Executor, userID uuid.UUID, action string, now time.Time) error {
	_, err := exec.Exec(ctx, `INSERT INTO platform_audit(actor_user_id,action,target_type,target_id,created_at) VALUES (NULL,$1,'user',$2,$3)`, action, userID.String(), now)
	if err != nil {
		return mapErr(err, "identity audit failed")
	}
	return nil
}
