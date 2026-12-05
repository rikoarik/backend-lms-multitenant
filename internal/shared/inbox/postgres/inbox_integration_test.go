//go:build integration

package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dexotic/dexotic-lms/internal/shared/outbox"
)

func TestInboxAtomicDeduplicationAndTenantScope(t *testing.T) {
	dsn := os.Getenv("LMS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("LMS_TEST_DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	roleName := "lms_inbox_" + uuid.NewString()[:8]
	role := pgx.Identifier{roleName}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE ROLE "+role+" LOGIN NOSUPERUSER NOBYPASSRLS"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec(context.Background(), "DROP OWNED BY "+role); err != nil {
			t.Error(err)
		}
		if _, err := admin.Exec(context.Background(), "DROP ROLE "+role); err != nil {
			t.Error(err)
		}
	}()
	var granted bool
	if err := admin.QueryRow(ctx, "SELECT has_function_privilege($1,'public.register_consumer_event(text,uuid,uuid,text)','EXECUTE')", roleName).Scan(&granted); err != nil || granted {
		t.Fatalf("PUBLIC access=%v error=%v", granted, err)
	}
	for _, fn := range []string{"public.register_consumer_event(text,uuid,uuid,text)", "public.read_consumer_event(text,uuid,uuid)"} {
		if _, err := admin.Exec(ctx, "GRANT EXECUTE ON FUNCTION "+fn+" TO "+role); err != nil {
			t.Fatal(err)
		}
	}
	table := pgx.Identifier{"inbox_test_effect_" + uuid.NewString()[:8]}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE TABLE public."+table+" (event_id uuid PRIMARY KEY, tenant_id uuid NOT NULL)"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec(context.Background(), "DROP TABLE public."+table); err != nil {
			t.Error(err)
		}
	}()
	if _, err := admin.Exec(ctx, "ALTER TABLE public."+table+" ENABLE ROW LEVEL SECURITY"); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "CREATE POLICY tenant_guard ON public."+table+" USING (tenant_id::text=NULLIF(current_setting('app.tenant_id',true),'')) WITH CHECK (tenant_id::text=NULLIF(current_setting('app.tenant_id',true),''))"); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "GRANT SELECT,INSERT ON public."+table+" TO "+role); err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	parsed.User = url.User(roleName)
	pool, err := pgxpool.New(ctx, parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, "SELECT * FROM consumer_inbox"); err == nil {
		t.Fatal("consumer can read inbox table directly")
	}
	consumer := "test-" + uuid.NewString()
	defer admin.Exec(context.Background(), "DELETE FROM consumer_inbox WHERE consumer=$1", consumer)
	tenantA, tenantB := uuid.New(), uuid.New()
	event := outbox.Event{EventID: uuid.New(), EventType: "test.event", SchemaVersion: 1, TenantID: &tenantA, AggregateID: uuid.NewString(), AggregateVer: 1, OccurredAt: time.Now().UTC(), Payload: map[string]any{"number": json.Number("9007199254740993")}}
	type result struct {
		inserted bool
		err      error
	}
	waitForLock := func(pid int) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for {
			var waiting bool
			if err := admin.QueryRow(ctx, "SELECT COALESCE(wait_event_type='Lock',false) FROM pg_stat_activity WHERE pid=$1", pid).Scan(&waiting); err != nil {
				t.Fatal(err)
			}
			if waiting {
				return
			}
			if time.Now().After(deadline) {
				t.Fatal("registration did not wait")
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	// A failed handler must roll back both the inbox record and its effect.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	inserted, err := Register(ctx, tx, consumer, event)
	if err != nil || !inserted {
		t.Fatalf("initial registration=%v error=%v", inserted, err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO public."+table+"(event_id,tenant_id) VALUES ($1,$2)", event.EventID, tenantA); err != nil {
		t.Fatal(err)
	}
	waitingTx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer waitingTx.Rollback(ctx)
	var waitingPID int
	if err := waitingTx.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&waitingPID); err != nil {
		t.Fatal(err)
	}
	waitingResult := make(chan result, 1)
	go func() {
		inserted, err := Register(ctx, waitingTx, consumer, event)
		waitingResult <- result{inserted, err}
	}()
	waitForLock(waitingPID)
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case result := <-waitingResult:
		if result.err != nil || !result.inserted {
			t.Fatalf("retry after rollback=%v error=%v", result.inserted, result.err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("retry after rollback did not resume")
	}
	if err := waitingTx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	var inboxCount, effectCount int
	if err := admin.QueryRow(ctx, "SELECT (SELECT count(*) FROM consumer_inbox WHERE consumer=$1),(SELECT count(*) FROM public."+table+")", consumer).Scan(&inboxCount, &effectCount); err != nil || inboxCount != 0 || effectCount != 0 {
		t.Fatalf("rollback=%d %d error=%v", inboxCount, effectCount, err)
	}

	first, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Rollback(ctx)
	if inserted, err := Register(ctx, first, consumer, event); err != nil || !inserted {
		t.Fatalf("first registration=%v error=%v", inserted, err)
	}
	if _, err := first.Exec(ctx, "INSERT INTO public."+table+"(event_id,tenant_id) VALUES ($1,$2)", event.EventID, tenantA); err != nil {
		t.Fatal(err)
	}
	second, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Rollback(ctx)
	var backendPID int
	if err := second.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&backendPID); err != nil {
		t.Fatal(err)
	}
	results := make(chan result, 1)
	go func() { inserted, err := Register(ctx, second, consumer, event); results <- result{inserted, err} }()
	waitForLock(backendPID)
	if err := first.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case result := <-results:
		if result.err != nil || result.inserted {
			t.Fatalf("duplicate=%v error=%v", result.inserted, result.err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("duplicate registration did not resume")
	}
	if err := second.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := admin.QueryRow(ctx, "SELECT (SELECT count(*) FROM consumer_inbox WHERE consumer=$1),(SELECT count(*) FROM public."+table+")", consumer).Scan(&inboxCount, &effectCount); err != nil || inboxCount != 1 || effectCount != 1 {
		t.Fatalf("inbox=%d effects=%d error=%v", inboxCount, effectCount, err)
	}

	tx, err = pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	changed := event
	changed.Payload = map[string]any{"number": json.Number("9007199254740992")}
	if inserted, err := Register(ctx, tx, consumer, changed); inserted || !errors.Is(err, ErrEventMismatch) {
		t.Fatalf("changed payload=%v error=%v", inserted, err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	tx, err = pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	other := event
	other.TenantID = &tenantB
	if inserted, err := Register(ctx, tx, consumer, other); inserted || !errors.Is(err, ErrEventMismatch) {
		t.Fatalf("cross tenant=%v error=%v", inserted, err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	tx, err = pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id',$1,true)", tenantB.String()); err != nil {
		t.Fatal(err)
	}
	if inserted, err := Register(ctx, tx, consumer, event); inserted || !errors.Is(err, ErrScope) {
		t.Fatalf("wrong transaction scope=%v error=%v", inserted, err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	legacyID := uuid.New()
	if _, err := admin.Exec(ctx, "INSERT INTO consumer_inbox(consumer,event_id) VALUES ($1,$2)", consumer, legacyID); err != nil {
		t.Fatal(err)
	}
	legacy := event
	legacy.EventID = legacyID
	legacy.TenantID = nil
	tx, err = pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if inserted, err := Register(ctx, tx, consumer, legacy); inserted || !errors.Is(err, ErrUnverifiable) {
		t.Fatalf("legacy=%v error=%v", inserted, err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
}
