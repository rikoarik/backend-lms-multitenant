//go:build integration

package postgres

import (
	"context"
	"errors"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	identityapp "github.com/dexotic/dexotic-lms/internal/identity/application"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type deliveryProcessorFixture struct {
	emails []string
	err    error
}

func (p *deliveryProcessorFixture) Request(_ context.Context, email string) error {
	p.emails = append(p.emails, email)
	return p.err
}
func (p *deliveryProcessorFixture) Confirm(context.Context, string) error { return nil }

func TestEncryptedEmailQueueAndWorker(t *testing.T) {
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
	makeRole := func(functions string) *pgxpool.Pool {
		t.Helper()
		name := "lms_queue_" + uuid.NewString()[:8]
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
		if _, err := admin.Exec(ctx, "GRANT EXECUTE ON FUNCTION "+functions+" TO "+role); err != nil {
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
		return pool
	}
	writer := makeRole("public.enqueue_email_delivery(uuid,text,bytea,timestamptz)")
	workerPool := makeRole("public.claim_email_delivery(bigint,integer),public.ack_email_delivery(uuid,uuid),public.fail_email_delivery(uuid,uuid,bigint,integer)")
	if _, err := writer.Exec(ctx, "SELECT * FROM public.claim_email_delivery(1000,1)"); err == nil {
		t.Fatal("writer can read jobs")
	}
	if _, err := workerPool.Exec(ctx, "SELECT public.enqueue_email_delivery(NULL,NULL,NULL,NULL)"); err == nil {
		t.Fatal("worker can enqueue")
	}
	if _, err := workerPool.Exec(ctx, "SELECT * FROM public.email_delivery_jobs"); err == nil {
		t.Fatal("worker can read queue table")
	}
	keyID := "key_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	nextKey := "next_" + uuid.NewString()[:8]
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DELETE FROM email_delivery_jobs WHERE key_id=ANY($1)", []string{keyID, nextKey}); err != nil {
			t.Error(err)
		}
	})
	cipher, err := identityapp.NewEmailQueueCipher(keyID, map[string][]byte{keyID: []byte(strings.Repeat("a", 32))})
	if err != nil {
		t.Fatal(err)
	}
	rotated, err := identityapp.NewEmailQueueCipher(nextKey, map[string][]byte{keyID: []byte(strings.Repeat("a", 32)), nextKey: []byte(strings.Repeat("b", 32))})
	if err != nil {
		t.Fatal(err)
	}
	queue := NewEmailDeliveryQueue(writer, workerPool)
	processor := &deliveryProcessorFixture{}
	requests, err := identityapp.NewQueuedEmailChallenges(queue, cipher, challengeClock{}, time.Minute, processor)
	if err != nil {
		t.Fatal(err)
	}
	worker, err := identityapp.NewEmailDeliveryWorker(queue, rotated, processor, identityapp.EmailDeliveryPolicy{Lease: time.Minute, RetryDelay: time.Second, MaxAttempts: 1})
	if err != nil {
		t.Fatal(err)
	}
	addresses := []string{uuid.NewString() + "@example.test", uuid.NewString() + "@example.test"}
	for _, address := range addresses {
		if err := requests.Request(ctx, address); err != nil {
			t.Fatal(err)
		}
	}
	if len(processor.emails) != 0 {
		t.Fatal("delivery ran synchronously")
	}
	rows, err := admin.Query(ctx, "SELECT ciphertext FROM email_delivery_jobs WHERE key_id=$1", keyID)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for rows.Next() {
		var payload []byte
		if err := rows.Scan(&payload); err != nil {
			t.Fatal(err)
		}
		for _, address := range addresses {
			if strings.Contains(string(payload), address) {
				t.Fatal("plaintext email in queue")
			}
		}
		count++
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	if count != 2 {
		t.Fatalf("queued jobs %d", count)
	}
	for range addresses {
		worked, err := worker.RunOne(ctx)
		if err != nil || !worked {
			t.Fatalf("run job: %v %v", worked, err)
		}
	}
	if len(processor.emails) != 2 {
		t.Fatalf("processed jobs %d", len(processor.emails))
	}
	if err := admin.QueryRow(ctx, "SELECT count(*) FROM email_delivery_jobs WHERE key_id=$1 AND completed_at IS NOT NULL AND ciphertext IS NULL", keyID).Scan(&count); err != nil || count != 2 {
		t.Fatalf("scrubbed jobs %d %v", count, err)
	}
	if err := requests.Request(ctx, uuid.NewString()+"@example.test"); err != nil {
		t.Fatal(err)
	}
	first, err := queue.Claim(ctx, time.Minute, 2)
	if err != nil || first == nil {
		t.Fatalf("claim: %v", err)
	}
	if _, err := admin.Exec(ctx, "UPDATE email_delivery_jobs SET lease_until=clock_timestamp()-interval '1 second' WHERE id=$1", first.ID); err != nil {
		t.Fatal(err)
	}
	second, err := queue.Claim(ctx, time.Minute, 2)
	if err != nil || second == nil || second.ID != first.ID || second.Lease == first.Lease {
		t.Fatalf("reclaim: %v", err)
	}
	if ok, err := queue.Acknowledge(ctx, first.ID, first.Lease); err != nil || ok {
		t.Fatalf("stale lease: %v %v", ok, err)
	}
	if ok, err := queue.Acknowledge(ctx, second.ID, second.Lease); err != nil || !ok {
		t.Fatalf("current lease: %v %v", ok, err)
	}
	if err := requests.Request(ctx, uuid.NewString()+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "UPDATE email_delivery_jobs SET ciphertext=set_byte(ciphertext,0,(get_byte(ciphertext,0)+1)%256) WHERE key_id=$1 AND completed_at IS NULL AND failed_at IS NULL", keyID); err != nil {
		t.Fatal(err)
	}
	if worked, err := worker.RunOne(ctx); !worked || err == nil {
		t.Fatal("tampered ciphertext accepted")
	}
	if err := admin.QueryRow(ctx, "SELECT count(*) FROM email_delivery_jobs WHERE key_id=$1 AND failed_at IS NOT NULL AND ciphertext IS NULL", keyID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("failed job not scrubbed: %d %v", count, err)
	}
	if err := requests.Request(ctx, uuid.NewString()+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "UPDATE email_delivery_jobs SET expires_at=clock_timestamp()-interval '1 second' WHERE key_id=$1 AND completed_at IS NULL AND failed_at IS NULL", keyID); err != nil {
		t.Fatal(err)
	}
	if worked, err := worker.RunOne(ctx); err == nil || !worked {
		t.Fatalf("expired job: %v %v", worked, err)
	}
	if len(processor.emails) != 2 {
		t.Fatal("invalid or expired email delivered")
	}
	retryWorker, err := identityapp.NewEmailDeliveryWorker(queue, rotated, processor, identityapp.EmailDeliveryPolicy{Lease: time.Minute, RetryDelay: time.Second, MaxAttempts: 2})
	if err != nil {
		t.Fatal(err)
	}
	if err := requests.Request(ctx, uuid.NewString()+"@example.test"); err != nil {
		t.Fatal(err)
	}
	processor.err = errors.New("sensitive delivery failure")
	if worked, err := retryWorker.RunOne(ctx); !worked || err == nil || strings.Contains(err.Error(), "sensitive") {
		t.Fatal("failed delivery not safely retried")
	}
	if _, err := admin.Exec(ctx, "UPDATE email_delivery_jobs SET available_at=clock_timestamp()-interval '1 second' WHERE key_id=$1 AND completed_at IS NULL AND failed_at IS NULL", keyID); err != nil {
		t.Fatal(err)
	}
	processor.err = nil
	if worked, err := retryWorker.RunOne(ctx); !worked || err != nil {
		t.Fatalf("retry failed: %v %v", worked, err)
	}
	if err := admin.QueryRow(ctx, "SELECT count(*) FROM email_delivery_jobs WHERE key_id=$1 AND attempts=2 AND completed_at IS NOT NULL AND ciphertext IS NULL", keyID).Scan(&count); err != nil || count != 2 {
		t.Fatalf("retry record: %d %v", count, err)
	}
}
