package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/dexotic/dexotic-lms/internal/identity/application"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type EmailDeliveryQueue struct{ writer, worker *pgxpool.Pool }

func NewEmailDeliveryQueue(writer, worker *pgxpool.Pool) *EmailDeliveryQueue {
	return &EmailDeliveryQueue{writer, worker}
}
func (q *EmailDeliveryQueue) Enqueue(ctx context.Context, id uuid.UUID, keyID string, ciphertext []byte, expires time.Time) error {
	if q.writer == nil {
		return apperror.New(apperror.CodeUnavailable, "email queue unavailable")
	}
	var ok bool
	if err := q.writer.QueryRow(ctx, "SELECT public.enqueue_email_delivery($1,$2,$3,$4)", id, keyID, ciphertext, expires).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return apperror.New(apperror.CodeUnavailable, "email queue unavailable")
	}
	return nil
}
func (q *EmailDeliveryQueue) Claim(ctx context.Context, lease time.Duration, max int) (*application.EmailDeliveryJob, error) {
	if q.worker == nil {
		return nil, apperror.New(apperror.CodeUnavailable, "email worker unavailable")
	}
	var job application.EmailDeliveryJob
	var id *uuid.UUID
	var token *uuid.UUID
	var until *time.Time
	err := q.worker.QueryRow(ctx, "SELECT job_id,key_id,ciphertext,lease_token,attempt,exhausted,expires_at,lease_until FROM public.claim_email_delivery($1,$2)", lease.Milliseconds(), max).Scan(&id, &job.KeyID, &job.Ciphertext, &token, &job.Attempt, &job.Exhausted, &job.ExpiresAt, &until)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if id == nil {
		return nil, errors.New("invalid email job")
	}
	job.ID = *id
	if token != nil {
		job.Lease = *token
	}
	if until != nil {
		job.LeaseUntil = *until
	}
	return &job, nil
}
func (q *EmailDeliveryQueue) Acknowledge(ctx context.Context, id, lease uuid.UUID) (bool, error) {
	if q.worker == nil {
		return false, apperror.New(apperror.CodeUnavailable, "email worker unavailable")
	}
	var ok bool
	err := q.worker.QueryRow(ctx, "SELECT public.ack_email_delivery($1,$2)", id, lease).Scan(&ok)
	return ok, err
}
func (q *EmailDeliveryQueue) Fail(ctx context.Context, id, lease uuid.UUID, delay time.Duration, max int) (bool, error) {
	if q.worker == nil {
		return false, apperror.New(apperror.CodeUnavailable, "email worker unavailable")
	}
	var ok bool
	err := q.worker.QueryRow(ctx, "SELECT public.fail_email_delivery($1,$2,$3,$4)", id, lease, delay.Milliseconds(), max).Scan(&ok)
	return ok, err
}
