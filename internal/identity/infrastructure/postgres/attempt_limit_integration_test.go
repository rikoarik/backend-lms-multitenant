//go:build integration

package postgres

import (
	"context"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dexotic/dexotic-lms/internal/identity/application"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type trackedAttemptStore struct {
	store  *AttemptStore
	mu     sync.Mutex
	hashes map[string]bool
}

func (s *trackedAttemptStore) Charge(ctx context.Context, b []application.AttemptBucket) (bool, time.Duration, error) {
	s.mu.Lock()
	for _, item := range b {
		s.hashes[item.Hash] = true
	}
	s.mu.Unlock()
	return s.store.Charge(ctx, b)
}

func TestIdentityAttemptLimitsAreAtomic(t *testing.T) {
	dsn := os.Getenv("LMS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("LMS_TEST_DATABASE_URL required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	name := "lms_limit_" + uuid.NewString()[:8]
	role := pgx.Identifier{name}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE ROLE "+role+" LOGIN NOSUPERUSER NOBYPASSRLS"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP OWNED BY "+role); err != nil {
			t.Error(err)
		}
		if _, err := admin.Exec(context.Background(), "DROP ROLE "+role); err != nil {
			t.Error(err)
		}
	})
	var public bool
	if err := admin.QueryRow(ctx, "SELECT has_function_privilege($1,'public.charge_identity_attempts(text[],integer[],bigint[])','EXECUTE')", name).Scan(&public); err != nil || public {
		t.Fatalf("unexpected public grant: %v %v", public, err)
	}
	if _, err := admin.Exec(ctx, "GRANT EXECUTE ON FUNCTION public.charge_identity_attempts(text[],integer[],bigint[]) TO "+role); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.User(name)
	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := pool.Exec(ctx, "SELECT * FROM public.identity_attempt_buckets"); err == nil {
		t.Fatal("direct bucket read allowed")
	}
	tracked := &trackedAttemptStore{store: NewAttemptStore(pool), hashes: map[string]bool{}}
	t.Cleanup(func() {
		for hash := range tracked.hashes {
			if _, err := admin.Exec(context.Background(), "DELETE FROM identity_attempt_buckets WHERE bucket_hash=$1", hash); err != nil {
				t.Error(err)
			}
		}
	})
	limiter, err := application.NewAttemptLimiter(tracked, []byte(strings.Repeat("a", 32)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := application.NewAttemptLimiter(tracked, []byte("short")); err == nil {
		t.Fatal("short key accepted")
	}
	unique := uuid.NewString()
	rules := []application.AttemptRule{{Namespace: "email", Subject: unique + "@example.test", Limit: 3, Window: time.Minute}, {Namespace: "network", Subject: unique, Limit: 7, Window: time.Minute}}
	type result struct {
		allowed bool
		wait    time.Duration
		err     error
	}
	results := make(chan result, 10)
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			allowed, wait, err := limiter.Charge(ctx, rules)
			results <- result{allowed, wait, err}
		}()
	}
	wg.Wait()
	close(results)
	success := 0
	for r := range results {
		if r.err != nil {
			t.Fatal(r.err)
		}
		if r.allowed {
			success++
			if r.wait != 0 {
				t.Fatal("allowed attempt has retry delay")
			}
		} else if r.wait <= 0 || r.wait > time.Minute {
			t.Fatalf("invalid retry delay %v", r.wait)
		}
	}
	if success != 3 {
		t.Fatalf("concurrent allowed count %d", success)
	}
	if len(tracked.hashes) != 2 {
		t.Fatalf("unexpected bucket count %d", len(tracked.hashes))
	}
	for hash := range tracked.hashes {
		if strings.Contains(hash, unique) || len(hash) != 64 {
			t.Fatal("raw subject in bucket key")
		}
		var attempts int
		if err := admin.QueryRow(ctx, "SELECT attempts FROM identity_attempt_buckets WHERE bucket_hash=$1", hash).Scan(&attempts); err != nil || attempts != 10 {
			t.Fatalf("all buckets must be charged: %d %v", attempts, err)
		}
		if _, err := admin.Exec(ctx, "UPDATE identity_attempt_buckets SET expires_at=clock_timestamp()-interval '1 second' WHERE bucket_hash=$1", hash); err != nil {
			t.Fatal(err)
		}
	}
	if allowed, wait, err := limiter.Charge(ctx, rules); err != nil || !allowed || wait != 0 {
		t.Fatalf("expired windows: %v %v %v", allowed, wait, err)
	}
	if _, _, err := limiter.Charge(ctx, []application.AttemptRule{rules[0], rules[0]}); err == nil {
		t.Fatal("duplicate bucket accepted")
	}
	if _, _, err := limiter.Charge(ctx, []application.AttemptRule{{Namespace: "x", Subject: "y", Limit: 0, Window: time.Minute}}); err == nil {
		t.Fatal("invalid limit accepted")
	}
}
