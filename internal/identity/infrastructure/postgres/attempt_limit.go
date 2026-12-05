package postgres

import (
	"context"
	"time"

	"github.com/dexotic/dexotic-lms/internal/identity/application"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AttemptStore struct{ pool *pgxpool.Pool }

func NewAttemptStore(pool *pgxpool.Pool) *AttemptStore { return &AttemptStore{pool: pool} }
func (s *AttemptStore) Charge(ctx context.Context, buckets []application.AttemptBucket) (bool, time.Duration, error) {
	if s.pool == nil {
		return false, 0, apperror.New(apperror.CodeUnavailable, "attempt limiter unavailable")
	}
	hashes := make([]string, len(buckets))
	limits := make([]int32, len(buckets))
	windows := make([]int64, len(buckets))
	for i, b := range buckets {
		hashes[i] = b.Hash
		limits[i] = b.Limit
		windows[i] = b.WindowMillis
	}
	var allowed bool
	var waitMillis int64
	err := s.pool.QueryRow(ctx, "SELECT allowed,retry_after_ms FROM public.charge_identity_attempts($1,$2,$3)", hashes, limits, windows).Scan(&allowed, &waitMillis)
	return allowed, time.Duration(waitMillis) * time.Millisecond, err
}
