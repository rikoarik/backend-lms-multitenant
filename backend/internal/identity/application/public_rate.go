package application

import (
	"context"
	"time"
)

const PublicRateWindow = time.Minute

const publicRatePruneBatch = 1000

// Keep an extra window so cleanup never races the active window boundary.
func PrunePublicRateBuckets(ctx context.Context, store interface {
	DeleteExpiredPublicBuckets(context.Context, time.Time, int) (int64, error)
}, now time.Time) (bool, error) {
	removed, err := store.DeleteExpiredPublicBuckets(ctx, now.Add(-2*PublicRateWindow), publicRatePruneBatch)
	return removed == publicRatePruneBatch, err
}
