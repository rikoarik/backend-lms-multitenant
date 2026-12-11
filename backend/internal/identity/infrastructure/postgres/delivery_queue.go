package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/identity/application"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// DeliveryQueue uses short, scoped transactions and fenced leases. The payload
// is removed on acceptance or expiry; provider calls happen outside locks.
type DeliveryQueue struct{ tx application.Transactor }

func NewDeliveryQueue(tx application.Transactor) *DeliveryQueue { return &DeliveryQueue{tx: tx} }

func EnqueueDelivery(ctx context.Context, exec db.Executor, id uuid.UUID, payload []byte, expiresAt, now time.Time) error {
	_, err := exec.Exec(ctx, `INSERT INTO identity_delivery_jobs(id,payload,expires_at,available_at,created_at)
		VALUES ($1,$2,$3,$4,$4)`, id, payload, expiresAt, now)
	if err != nil {
		return mapErr(err, "failed to queue identity message")
	}
	return nil
}

func (q *DeliveryQueue) Claim(ctx context.Context, now, leaseUntil time.Time) (*application.DeliveryJob, error) {
	var job *application.DeliveryJob
	err := q.tx.Do(ctx, db.Scope{Platform: true}, func(exec db.Executor) error {
		row := exec.QueryRow(ctx, `WITH candidate AS (
			SELECT id FROM identity_delivery_jobs
			WHERE accepted_at IS NULL AND discarded_at IS NULL AND available_at <= $1
			AND (lease_until IS NULL OR lease_until <= $1)
			ORDER BY available_at,id FOR UPDATE SKIP LOCKED LIMIT 1
		) UPDATE identity_delivery_jobs j SET lease_id=$2,lease_until=$3,attempts=j.attempts+1
		FROM candidate c WHERE j.id=c.id
		RETURNING j.id,j.lease_id,j.payload,j.expires_at,j.attempts`, now, uuid.New(), leaseUntil)
		var result application.DeliveryJob
		if err := row.Scan(&result.ID, &result.LeaseID, &result.Payload, &result.ExpiresAt, &result.Attempts); err != nil {
			mapped := mapErr(err, "no delivery job")
			if ae, ok := apperror.As(mapped); ok && ae.Code == apperror.CodeNotFound {
				return nil
			}
			return mapped
		}
		job = &result
		return nil
	})
	return job, err
}

func (q *DeliveryQueue) finish(ctx context.Context, query string, id, leaseID uuid.UUID, at time.Time) error {
	return q.tx.Do(ctx, db.Scope{Platform: true}, func(exec db.Executor) error {
		tag, err := exec.Exec(ctx, query, id, leaseID, at)
		if err != nil {
			return mapErr(err, "identity delivery update failed")
		}
		if tag.RowsAffected() != 1 {
			return apperror.New(apperror.CodeConflict, "identity delivery lease lost")
		}
		return nil
	})
}
func (q *DeliveryQueue) Ack(ctx context.Context, id, leaseID uuid.UUID, at time.Time) error {
	return q.finish(ctx, `UPDATE identity_delivery_jobs SET accepted_at=$3,payload=NULL,lease_id=NULL,lease_until=NULL
		WHERE id=$1 AND lease_id=$2 AND accepted_at IS NULL AND discarded_at IS NULL`, id, leaseID, at)
}
func (q *DeliveryQueue) Retry(ctx context.Context, id, leaseID uuid.UUID, next time.Time) error {
	return q.finish(ctx, `UPDATE identity_delivery_jobs SET available_at=$3,lease_id=NULL,lease_until=NULL
		WHERE id=$1 AND lease_id=$2 AND accepted_at IS NULL AND discarded_at IS NULL`, id, leaseID, next)
}
func (q *DeliveryQueue) Discard(ctx context.Context, id, leaseID uuid.UUID, at time.Time) error {
	return q.finish(ctx, `UPDATE identity_delivery_jobs SET discarded_at=$3,payload=NULL,lease_id=NULL,lease_until=NULL
		WHERE id=$1 AND lease_id=$2 AND accepted_at IS NULL AND discarded_at IS NULL`, id, leaseID, at)
}
