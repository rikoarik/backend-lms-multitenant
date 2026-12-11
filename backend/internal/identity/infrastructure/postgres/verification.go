package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/dexotic/dexotic-lms/backend/internal/identity/application"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

type DeliverySealer interface {
	Seal(id uuid.UUID, message application.IdentityMessage) ([]byte, error)
}

type VerificationStore struct {
	Sealer         DeliverySealer
	ResendInterval time.Duration
}

func (s VerificationStore) Issue(ctx context.Context, exec db.Executor, token application.VerificationToken, raw string, now time.Time) error {
	if s.Sealer == nil || s.ResendInterval <= 0 {
		return apperror.New(apperror.CodeUnavailable, "verification delivery unavailable")
	}
	// The user lock held by the service serializes this count and issuance.
	var recent bool
	err := exec.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM identity_email_verifications WHERE user_id=$1 AND created_at>$2)`, token.UserID, now.Add(-s.ResendInterval)).Scan(&recent)
	if err != nil {
		return mapErr(err, "verification rate limit failed")
	}
	if recent {
		return nil
	}
	payload, err := s.Sealer.Seal(token.ID, application.IdentityMessage{Recipient: token.Email, Token: raw, Purpose: "email_verification"})
	if err != nil {
		return apperror.New(apperror.CodeInternal, "verification encryption failed")
	}
	_, err = exec.Exec(ctx, `INSERT INTO identity_email_verifications(id,user_id,email,token_hash,expires_at,created_at) VALUES ($1,$2,$3,$4,$5,$6)`, token.ID, token.UserID, token.Email, token.Hash, token.ExpiresAt, now)
	if err != nil {
		return mapErr(err, "verification creation failed")
	}
	if err = EnqueueDelivery(ctx, exec, token.ID, payload, token.ExpiresAt, now); err != nil {
		return err
	}
	_, err = exec.Exec(ctx, `INSERT INTO platform_audit(actor_user_id,action,target_type,target_id,created_at) VALUES (NULL,'identity.verification_requested','user',$1,$2)`, token.UserID.String(), now)
	if err != nil {
		return mapErr(err, "verification audit failed")
	}
	return nil
}

func scanVerification(row pgx.Row) (*application.VerificationToken, error) {
	var token application.VerificationToken
	err := row.Scan(&token.ID, &token.UserID, &token.Email, &token.Hash, &token.ExpiresAt, &token.UsedAt)
	if err != nil {
		return nil, mapErr(err, "verification not found")
	}
	return &token, nil
}
func (s VerificationStore) FindByHash(ctx context.Context, exec db.Executor, hash string) (*application.VerificationToken, error) {
	return scanVerification(exec.QueryRow(ctx, `SELECT id,user_id,email,token_hash,expires_at,used_at FROM identity_email_verifications WHERE token_hash=$1`, hash))
}
func (s VerificationStore) LockByID(ctx context.Context, exec db.Executor, id uuid.UUID) (*application.VerificationToken, error) {
	return scanVerification(exec.QueryRow(ctx, `SELECT id,user_id,email,token_hash,expires_at,used_at FROM identity_email_verifications WHERE id=$1 FOR UPDATE`, id))
}
func (s VerificationStore) Confirm(ctx context.Context, exec db.Executor, token application.VerificationToken, now time.Time) error {
	tag, err := exec.Exec(ctx, `UPDATE identity_email_verifications SET used_at=$2 WHERE id=$1 AND used_at IS NULL AND expires_at>$2`, token.ID, now)
	if err != nil {
		return mapErr(err, "verification claim failed")
	}
	if tag.RowsAffected() != 1 {
		return apperror.New(apperror.CodeValidation, "invalid or expired verification token")
	}
	tag, err = exec.Exec(ctx, `UPDATE users SET email_verified=true,updated_at=$3 WHERE id=$1 AND email=$2 AND deleted_at IS NULL`, token.UserID, token.Email, now)
	if err != nil {
		return mapErr(err, "verification update failed")
	}
	if tag.RowsAffected() != 1 {
		return apperror.New(apperror.CodeValidation, "invalid or expired verification token")
	}
	_, err = exec.Exec(ctx, `INSERT INTO platform_audit(actor_user_id,action,target_type,target_id,created_at) VALUES (NULL,'identity.email_verified','user',$1,$2)`, token.UserID.String(), now)
	if err != nil {
		return mapErr(err, "verification audit failed")
	}
	return nil
}
