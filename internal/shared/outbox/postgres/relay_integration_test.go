//go:build integration

package postgres

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dexotic/dexotic-lms/internal/shared/outbox"
)

type testPublisher struct {
	calls int
	err   error
	ids   []uuid.UUID
}

func (p *testPublisher) Publish(_ context.Context, event outbox.Event) error {
	p.calls++
	p.ids = append(p.ids, event.EventID)
	return p.err
}

type failFirstAcknowledgment struct {
	*RelayStore
	failed bool
}

func (s *failFirstAcknowledgment) Acknowledge(ctx context.Context, id, token uuid.UUID) (bool, error) {
	if !s.failed {
		s.failed = true
		return false, errors.New("test database failure")
	}
	return s.RelayStore.Acknowledge(ctx, id, token)
}

func TestRelayWithRestrictedWorkerRole(t *testing.T) {
	dsn := os.Getenv("LMS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("LMS_TEST_DATABASE_URL is required")
	}
	ctx := context.Background()
	control, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer control.Close()
	dbName := "lms_relay_" + uuid.NewString()[:8]
	if _, err := control.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{dbName}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := control.Exec(ctx, "DROP DATABASE "+pgx.Identifier{dbName}.Sanitize()); err != nil {
			t.Error(err)
		}
	}()
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	parsed.Path = "/" + dbName
	admin, err := pgxpool.New(ctx, parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source unavailable")
	}
	migrationDir := filepath.Join(filepath.Dir(source), "..", "..", "..", "..", "db", "migrations")
	files, err := os.ReadDir(migrationDir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		if !f.IsDir() && filepath.Ext(f.Name()) == ".sql" {
			names = append(names, f.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		sql, err := os.ReadFile(filepath.Join(migrationDir, name))
		if err != nil {
			t.Fatal(err)
		}
		tx, err := admin.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, string(sql)); err != nil {
			_ = tx.Rollback(ctx)
			t.Fatalf("migration %s: %v", name, err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	roleName := "lms_worker_" + uuid.NewString()[:8]
	role := pgx.Identifier{roleName}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE ROLE "+role+" LOGIN NOSUPERUSER NOBYPASSRLS"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec(ctx, "DROP OWNED BY "+role); err != nil {
			t.Error(err)
		}
		if _, err := admin.Exec(ctx, "DROP ROLE "+role); err != nil {
			t.Error(err)
		}
	}()
	for _, fn := range []string{"public.claim_outbox_event(bigint,integer)", "public.ack_outbox_event(uuid,uuid)", "public.fail_outbox_event(uuid,uuid,integer,bigint,text)"} {
		if _, err := admin.Exec(ctx, "GRANT EXECUTE ON FUNCTION "+fn+" TO "+role); err != nil {
			t.Fatal(err)
		}
	}
	parsed.User = url.User(roleName)
	pool, err := pgxpool.New(ctx, parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, "SELECT * FROM outbox"); err == nil {
		t.Fatal("worker role can read outbox directly")
	}
	store := NewRelayStore(pool)
	insert := func(aggregate string, version int, payload string, offset time.Duration) uuid.UUID {
		t.Helper()
		id := uuid.New()
		at := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC).Add(offset)
		if _, err := admin.Exec(ctx, `INSERT INTO outbox(event_id,event_type,schema_version,aggregate_id,aggregate_version,occurred_at,payload) VALUES ($1,'test.event',1,$2,$3,$4,$5)`, id, aggregate, version, at, payload); err != nil {
			t.Fatal(err)
		}
		return id
	}
	claim := func(max int) *outbox.Claim {
		t.Helper()
		c, err := store.Claim(ctx, time.Second, max)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	firstID := insert("aggregate-a", 1, `{}`, 0)
	secondID := insert("aggregate-a", 2, `{}`, time.Second)
	otherID := insert("aggregate-b", 1, `{}`, 2*time.Second)
	first, other := claim(3), claim(3)
	if first == nil || other == nil || first.Event.EventID != firstID || other.Event.EventID != otherID {
		t.Fatalf("claims=%+v %+v", first, other)
	}
	if ok, err := store.Acknowledge(ctx, firstID, uuid.New()); err != nil || ok {
		t.Fatalf("stale ack=%v error=%v", ok, err)
	}
	if ok, err := store.Acknowledge(ctx, firstID, first.LeaseToken); err != nil || !ok {
		t.Fatalf("ack=%v error=%v", ok, err)
	}
	second := claim(3)
	if second == nil || second.Event.EventID != secondID {
		t.Fatalf("ordered claim=%+v", second)
	}
	for _, c := range []*outbox.Claim{other, second} {
		if ok, err := store.Acknowledge(ctx, c.Event.EventID, c.LeaseToken); err != nil || !ok {
			t.Fatalf("ack=%v error=%v", ok, err)
		}
	}

	failedID := insert("aggregate-c", 1, `{}`, 3*time.Second)
	blockedID := insert("aggregate-c", 2, `{}`, 4*time.Second)
	publisher := &testPublisher{err: errors.New("private provider error")}
	relay, err := outbox.NewRelay(store, publisher, outbox.RelayPolicy{Lease: time.Second, BaseDelay: time.Millisecond, MaxDelay: 2 * time.Millisecond, MaxAttempts: 2})
	if err != nil {
		t.Fatal(err)
	}
	if result, err := relay.RunOne(ctx); !errors.Is(err, outbox.ErrDeliveryFailed) || result.State != outbox.RelayRetry || result.EventID != failedID {
		t.Fatalf("retry=%+v error=%v", result, err)
	}
	if _, err := admin.Exec(ctx, "UPDATE outbox SET next_attempt_at=clock_timestamp()-interval '1 second' WHERE event_id=$1", failedID); err != nil {
		t.Fatal(err)
	}
	if result, err := relay.RunOne(ctx); !errors.Is(err, outbox.ErrDeliveryFailed) || result.State != outbox.RelayDead || result.EventID != failedID {
		t.Fatalf("dead=%+v error=%v", result, err)
	}
	var attempts int
	var code string
	var dead bool
	if err := admin.QueryRow(ctx, "SELECT delivery_attempts,last_error_code,dead_lettered_at IS NOT NULL FROM outbox WHERE event_id=$1", failedID).Scan(&attempts, &code, &dead); err != nil || attempts != 2 || code != "delivery_failed" || !dead {
		t.Fatalf("failed state=%d %q %v error=%v", attempts, code, dead, err)
	}
	if c := claim(3); c != nil {
		t.Fatalf("later aggregate event was not blocked: %+v", c)
	}
	if err := admin.QueryRow(ctx, "SELECT delivery_attempts FROM outbox WHERE event_id=$1", blockedID).Scan(&attempts); err != nil || attempts != 0 {
		t.Fatalf("blocked attempts=%d error=%v", attempts, err)
	}

	crashedID := insert("aggregate-d", 1, `{}`, 5*time.Second)
	old := claim(3)
	if old == nil || old.Event.EventID != crashedID {
		t.Fatalf("first lease=%+v", old)
	}
	if _, err := admin.Exec(ctx, "UPDATE outbox SET lease_until=clock_timestamp()-interval '1 second' WHERE event_id=$1", crashedID); err != nil {
		t.Fatal(err)
	}
	newLease := claim(3)
	if newLease == nil || newLease.Event.EventID != crashedID || newLease.LeaseToken == old.LeaseToken || newLease.Attempt != 2 {
		t.Fatalf("new lease=%+v", newLease)
	}
	if ok, err := store.Acknowledge(ctx, crashedID, old.LeaseToken); err != nil || ok {
		t.Fatalf("old lease ack=%v error=%v", ok, err)
	}
	if ok, err := store.Acknowledge(ctx, crashedID, newLease.LeaseToken); err != nil || !ok {
		t.Fatalf("new lease ack=%v error=%v", ok, err)
	}

	exhaustedID := insert("aggregate-e", 1, `{}`, 6*time.Second)
	lease := claim(1)
	if lease == nil || lease.Event.EventID != exhaustedID {
		t.Fatalf("exhaustion lease=%+v", lease)
	}
	if _, err := admin.Exec(ctx, "UPDATE outbox SET lease_until=clock_timestamp()-interval '1 second' WHERE event_id=$1", exhaustedID); err != nil {
		t.Fatal(err)
	}
	exhausted := claim(1)
	if exhausted == nil || !exhausted.Exhausted || exhausted.Event.EventID != exhaustedID {
		t.Fatalf("exhausted=%+v", exhausted)
	}

	invalidID := insert("aggregate-f", 1, `not-json`, 7*time.Second)
	publisher = &testPublisher{}
	relay, err = outbox.NewRelay(store, publisher, outbox.RelayPolicy{Lease: time.Second, BaseDelay: time.Millisecond, MaxDelay: time.Second, MaxAttempts: 1})
	if err != nil {
		t.Fatal(err)
	}
	if result, err := relay.RunOne(ctx); !errors.Is(err, outbox.ErrInvalidEnvelope) || result.State != outbox.RelayDead || result.EventID != invalidID || publisher.calls != 0 {
		t.Fatalf("invalid=%+v error=%v calls=%d", result, err, publisher.calls)
	}

	concurrentID := insert("aggregate-g", 1, `{}`, 8*time.Second)
	type claimResult struct {
		claim *outbox.Claim
		err   error
	}
	claims := make(chan claimResult, 2)
	for i := 0; i < 2; i++ {
		go func() { c, err := store.Claim(ctx, time.Second, 3); claims <- claimResult{c, err} }()
	}
	resultA, resultB := <-claims, <-claims
	if resultA.err != nil || resultB.err != nil {
		t.Fatalf("concurrent errors=%v %v", resultA.err, resultB.err)
	}
	var winner *outbox.Claim
	for _, result := range []claimResult{resultA, resultB} {
		if result.claim != nil {
			if winner != nil {
				t.Fatal("event claimed twice concurrently")
			}
			winner = result.claim
		}
	}
	if winner == nil || winner.Event.EventID != concurrentID {
		t.Fatalf("winner=%+v", winner)
	}
	if ok, err := store.Acknowledge(ctx, concurrentID, winner.LeaseToken); err != nil || !ok {
		t.Fatalf("concurrent ack=%v error=%v", ok, err)
	}

	duplicateID := insert("aggregate-h", 1, `{}`, 9*time.Second)
	ackStore := &failFirstAcknowledgment{RelayStore: store}
	publisher = &testPublisher{}
	relay, err = outbox.NewRelay(ackStore, publisher, outbox.RelayPolicy{Lease: time.Second, BaseDelay: time.Millisecond, MaxDelay: time.Second, MaxAttempts: 3})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := relay.RunOne(ctx); err == nil {
		t.Fatal("acknowledgment failure hidden")
	}
	if _, err := admin.Exec(ctx, "UPDATE outbox SET lease_until=clock_timestamp()-interval '1 second' WHERE event_id=$1", duplicateID); err != nil {
		t.Fatal(err)
	}
	if result, err := relay.RunOne(ctx); err != nil || result.State != outbox.RelayPublished || publisher.calls != 2 || len(publisher.ids) != 2 || publisher.ids[0] != duplicateID || publisher.ids[1] != duplicateID {
		t.Fatalf("at-least-once result=%+v calls=%d error=%v", result, publisher.calls, err)
	}
}
