package application

import (
	"context"
	"errors"
	"testing"
	"time"
)

type pruneStore struct {
	cutoff time.Time
	limit  int
	count  int64
	err    error
}

func (s *pruneStore) DeleteExpiredPublicBuckets(_ context.Context, cutoff time.Time, limit int) (int64, error) {
	s.cutoff, s.limit = cutoff, limit
	return s.count, s.err
}

func TestPrunePublicRateBuckets(t *testing.T) {
	now := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	for _, n := range []int{0, publicRatePruneBatch - 1, publicRatePruneBatch} {
		s := &pruneStore{count: int64(n)}
		more, err := PrunePublicRateBuckets(context.Background(), s, now)
		if err != nil || more != (n == publicRatePruneBatch) {
			t.Fatalf("count %d: more=%v err=%v", n, more, err)
		}
		if !s.cutoff.Equal(now.Add(-2*PublicRateWindow)) || s.limit != publicRatePruneBatch {
			t.Fatalf("unexpected cleanup bounds: %v, %d", s.cutoff, s.limit)
		}
	}
	want := errors.New("cleanup unavailable")
	if _, err := PrunePublicRateBuckets(context.Background(), &pruneStore{err: want}, now); !errors.Is(err, want) {
		t.Fatalf("cleanup error = %v", err)
	}
}
