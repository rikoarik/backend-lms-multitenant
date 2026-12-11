package postgres

import (
	"context"
	"time"

	"github.com/dexotic/dexotic-lms/backend/internal/identity/application"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// PublicRateStore atomically updates a shared, opaque peer bucket.
type PublicRateStore struct{ Tx application.Transactor }

func (s PublicRateStore) Increment(ctx context.Context, subject string, now time.Time, window time.Duration) (int, error) {
	var count int
	err := s.Tx.Do(ctx, db.Scope{Platform: true}, func(exec db.Executor) error {
		return exec.QueryRow(ctx, `INSERT INTO identity_rate_limits(bucket,subject_hash,window_start,count) VALUES ('public_auth',$1,$2,1)
			ON CONFLICT (bucket,subject_hash) DO UPDATE SET
			window_start=CASE WHEN identity_rate_limits.window_start <= $3 THEN $2 ELSE identity_rate_limits.window_start END,
			count=CASE WHEN identity_rate_limits.window_start <= $3 THEN 1 ELSE identity_rate_limits.count+1 END
			RETURNING count`, subject, now, now.Add(-window)).Scan(&count)
	})
	return count, err
}

func (s PublicRateStore) DeleteExpiredPublicBuckets(ctx context.Context, cutoff time.Time, limit int) (int64, error) {
	var removed int64
	err := s.Tx.Do(ctx, db.Scope{Platform: true}, func(exec db.Executor) error {
		tag, err := exec.Exec(ctx, `WITH expired AS (
			SELECT subject_hash FROM identity_rate_limits
			WHERE bucket='public_auth' AND window_start<$1
			ORDER BY window_start,subject_hash LIMIT $2 FOR UPDATE SKIP LOCKED
		) DELETE FROM identity_rate_limits r USING expired e
		WHERE r.bucket='public_auth' AND r.subject_hash=e.subject_hash AND r.window_start<$1`, cutoff, limit)
		if err != nil {
			return mapErr(err, "public rate bucket cleanup failed")
		}
		removed = tag.RowsAffected()
		return nil
	})
	return removed, err
}
