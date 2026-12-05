//go:build integration

package main

import (
	"context"
	"encoding/base64"
	"net/url"
	"strings"
	"testing"
	"time"

	identityapp "github.com/dexotic/dexotic-lms/internal/identity/application"
	identitydb "github.com/dexotic/dexotic-lms/internal/identity/infrastructure/postgres"
	"github.com/dexotic/dexotic-lms/internal/shared/clock"
	"github.com/dexotic/dexotic-lms/internal/shared/config"
	testpostgres "github.com/dexotic/dexotic-lms/internal/testutil/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type unusedConfirmation struct{}

func (unusedConfirmation) Request(context.Context, string) error { return nil }
func (unusedConfirmation) Confirm(context.Context, string) error { return nil }

type unusedDelivery struct{}

func (unusedDelivery) SendVerification(context.Context, string, string, time.Time) error { return nil }

func TestWorkerStartsWithSeparatedRolesAndProcessesQueue(t *testing.T) {
	dsn := testpostgres.IsolatedDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	makeRole := func(functions string) (string, *pgxpool.Pool) {
		t.Helper()
		name := "lms_worker_" + uuid.NewString()[:8]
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
		roleDSN := u.String()
		pool, err := pgxpool.New(ctx, roleDSN)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		return roleDSN, pool
	}
	queueDSN, queuePool := makeRole("public.claim_email_delivery(bigint,integer),public.ack_email_delivery(uuid,uuid),public.fail_email_delivery(uuid,uuid,bigint,integer)")
	issuerDSN, issuerPool := makeRole("public.issue_email_challenge(text,text,timestamptz)")
	_, writerPool := makeRole("public.enqueue_email_delivery(uuid,text,bytea,timestamptz)")
	_, consumerPool := makeRole("public.consume_email_challenge(text)")
	if err := identitydb.ValidateEmailWorkerRoles(ctx, queuePool, issuerPool); err != nil {
		t.Fatalf("restricted roles rejected: %v", err)
	}
	if err := identitydb.ValidateEmailWorkerRoles(ctx, admin, issuerPool); err == nil {
		t.Fatal("privileged queue role accepted")
	}
	if err := identitydb.ValidateEmailWorkerRoles(ctx, queuePool, queuePool); err == nil {
		t.Fatal("same role accepted")
	}
	var queueName string
	if err := queuePool.QueryRow(ctx, "SELECT current_user").Scan(&queueName); err != nil {
		t.Fatal(err)
	}
	var issuerName string
	if err := issuerPool.QueryRow(ctx, "SELECT current_user").Scan(&issuerName); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "ALTER ROLE "+pgx.Identifier{queueName}.Sanitize()+" NOINHERIT"); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "GRANT "+pgx.Identifier{issuerName}.Sanitize()+" TO "+pgx.Identifier{queueName}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	if err := identitydb.ValidateEmailWorkerRoles(ctx, queuePool, issuerPool); err == nil {
		t.Fatal("assumable issuer role accepted")
	}
	if _, err := admin.Exec(ctx, "REVOKE "+pgx.Identifier{issuerName}.Sanitize()+" FROM "+pgx.Identifier{queueName}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "GRANT EXECUTE ON FUNCTION public.enqueue_email_delivery(uuid,text,bytea,timestamptz) TO "+pgx.Identifier{issuerName}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	if err := identitydb.ValidateEmailWorkerRoles(ctx, queuePool, issuerPool); err == nil {
		t.Fatal("combined issuer/writer role accepted")
	}
	if _, err := admin.Exec(ctx, "REVOKE EXECUTE ON FUNCTION public.enqueue_email_delivery(uuid,text,bytea,timestamptz) FROM "+pgx.Identifier{issuerName}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "GRANT SELECT ON public.users TO "+pgx.Identifier{issuerName}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	if err := identitydb.ValidateEmailWorkerRoles(ctx, queuePool, issuerPool); err == nil {
		t.Fatal("direct identity access accepted")
	}
	if _, err := admin.Exec(ctx, "REVOKE SELECT ON public.users FROM "+pgx.Identifier{issuerName}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	keyID := "worker_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	key := []byte(strings.Repeat("z", 32))
	keyJSON := `{"` + keyID + `":"` + base64.StdEncoding.EncodeToString(key) + `"}`
	cfg := config.EmailWorker{Enabled: true, QueueDatabaseURL: queueDSN, IssuerDatabaseURL: issuerDSN, ActiveKeyID: keyID, QueueKeysJSON: keyJSON, SMTPAddress: "127.0.0.1:465", SMTPFrom: "sender@example.test", SMTPMode: "implicit", SMTPSubject: "Verify", SMTPPreamble: "Code:", SMTPTimeout: time.Second, ChallengeTTL: time.Minute, Lease: 10 * time.Second, RetryDelay: time.Second, MaxAttempts: 2, PollInterval: time.Second}
	worker, cleanup, err := buildEmailWorker(ctx, cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DELETE FROM email_delivery_jobs WHERE key_id=$1", keyID); err != nil {
			t.Error(err)
		}
	})
	cipher, err := identityapp.NewEmailQueueCipher(keyID, map[string][]byte{keyID: key})
	if err != nil {
		t.Fatal(err)
	}
	requester, err := identityapp.NewQueuedEmailChallenges(identitydb.NewEmailDeliveryQueue(writerPool, nil), cipher, clock.SystemClock{}, time.Minute, unusedConfirmation{})
	if err != nil {
		t.Fatal(err)
	}
	if err := requester.Request(ctx, uuid.NewString()+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if worked, err := worker.RunOne(ctx); err != nil || !worked {
		t.Fatalf("worker did not process unknown account: %v %v", worked, err)
	}
	var count int
	if err := admin.QueryRow(ctx, "SELECT count(*) FROM email_delivery_jobs WHERE key_id=$1 AND completed_at IS NOT NULL AND ciphertext IS NULL", keyID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("queue result: %d %v", count, err)
	}
	address, roots, messages := localSMTP(t)
	cfg.SMTPAddress = address
	workerWithSMTP, cleanupSMTP, err := buildEmailWorker(ctx, cfg, roots)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanupSMTP)
	user := uuid.New()
	email := user.String() + "@example.test"
	if _, err := admin.Exec(ctx, "INSERT INTO users(id,email) VALUES($1,$2)", user, email); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DELETE FROM users WHERE id=$1", user); err != nil {
			t.Error(err)
		}
	})
	if err := requester.Request(ctx, email); err != nil {
		t.Fatal(err)
	}
	if worked, err := workerWithSMTP.RunOne(ctx); err != nil || !worked {
		t.Fatalf("worker delivery failed: %v %v", worked, err)
	}
	var message string
	select {
	case message = <-messages:
	case <-time.After(time.Second):
		t.Fatal("local SMTP did not receive message")
	}
	if !strings.Contains(message, "To: "+email+"\r\n") {
		t.Fatal("SMTP recipient mismatch")
	}
	var token string
	for _, line := range strings.Split(message, "\r\n") {
		if decoded, err := base64.RawURLEncoding.DecodeString(line); err == nil && len(decoded) == 32 {
			token = line
		}
	}
	if token == "" {
		t.Fatal("verification token absent")
	}
	confirmation, err := identityapp.NewEmailChallengeService(identitydb.NewEmailChallengeStore(nil, consumerPool), unusedDelivery{}, clock.SystemClock{}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if err := confirmation.Confirm(ctx, token); err != nil {
		t.Fatal("sent token was not accepted")
	}
	var verified bool
	if err := admin.QueryRow(ctx, "SELECT email_verified FROM users WHERE id=$1", user).Scan(&verified); err != nil || !verified {
		t.Fatalf("email not verified: %v", err)
	}
}
