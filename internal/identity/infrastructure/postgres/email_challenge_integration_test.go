//go:build integration

package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	identityapp "github.com/dexotic/dexotic-lms/internal/identity/application"
	identityhttp "github.com/dexotic/dexotic-lms/internal/identity/transport/http"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type challengeDelivery struct {
	email, token string
	calls        int
	err          error
}

func (d *challengeDelivery) SendVerification(_ context.Context, email, token string, _ time.Time) error {
	d.email = email
	d.token = token
	d.calls++
	return d.err
}

type challengeClock struct{}

func (challengeClock) Now() time.Time { return time.Now() }

type verificationNetworkFixture struct{}

func (verificationNetworkFixture) ResolveNetwork(*http.Request) (string, error) {
	return "trusted-test-network", nil
}

type verificationObserverFixture struct{ failures int }

func (o *verificationObserverFixture) VerificationRequestFailed(context.Context) { o.failures++ }
func (o *verificationObserverFixture) RegistrationFailed(context.Context)        { o.failures++ }

func TestEmailChallengeLifecycle(t *testing.T) {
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
	makeRole := func(fn string) *pgxpool.Pool {
		t.Helper()
		name := "lms_challenge_" + uuid.NewString()[:8]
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
		if _, err := admin.Exec(ctx, "GRANT EXECUTE ON FUNCTION "+fn+" TO "+role); err != nil {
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
	issuer := makeRole("public.issue_email_challenge(text,text,timestamptz)")
	consumer := makeRole("public.consume_email_challenge(text)")
	limiterPool := makeRole("public.charge_identity_attempts(text[],integer[],bigint[])")
	queueWriter := makeRole("public.enqueue_email_delivery(uuid,text,bytea,timestamptz)")
	queueWorker := makeRole("public.claim_email_delivery(bigint,integer),public.ack_email_delivery(uuid,uuid),public.fail_email_delivery(uuid,uuid,bigint,integer)")
	if _, err := consumer.Exec(ctx, "SELECT public.issue_email_challenge(NULL,NULL,NULL)"); err == nil {
		t.Fatal("consumer can issue tokens")
	}
	if _, err := issuer.Exec(ctx, "SELECT public.consume_email_challenge(NULL)"); err == nil {
		t.Fatal("issuer can consume tokens")
	}
	if _, err := consumer.Exec(ctx, "SELECT * FROM public.email_verification_challenges"); err == nil {
		t.Fatal("challenge table directly readable")
	}
	// The application uses the two roles separately even though they implement
	// one use-case port, so token issuance privileges never reach the consumer.
	store := NewEmailChallengeStore(issuer, consumer)
	actor, other, changed, httpActor := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{actor, other, changed, httpActor} {
		if _, err := admin.Exec(ctx, "INSERT INTO users(id,email) VALUES($1,$2)", id, id.String()+"@example.test"); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DELETE FROM users WHERE id=ANY($1)", []uuid.UUID{actor, other, changed, httpActor}); err != nil {
			t.Error(err)
		}
	})
	delivery := &challengeDelivery{}
	service, err := identityapp.NewEmailChallengeService(store, delivery, challengeClock{}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Request(ctx, "unknown@example.test"); err != nil || delivery.calls != 0 {
		t.Fatalf("unknown user: %v", err)
	}
	if err := service.Request(ctx, strings.ToUpper(actor.String()+"@example.test")); err != nil || delivery.calls != 1 {
		t.Fatalf("request: %v", err)
	}
	if delivery.email != actor.String()+"@example.test" {
		t.Fatal("wrong recipient")
	}
	hash := sha256.Sum256([]byte(delivery.token))
	var stored string
	if err := admin.QueryRow(ctx, "SELECT challenge_hash FROM email_verification_challenges WHERE user_id=$1", actor).Scan(&stored); err != nil || stored != hex.EncodeToString(hash[:]) || stored == delivery.token {
		t.Fatal("token not stored as digest")
	}
	if err := service.Confirm(ctx, "bad-token"); err == nil {
		t.Fatal("malformed token accepted")
	}
	// A database rollback must revert both token consumption and account update.
	tx, err := consumer.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var ok bool
	if err := tx.QueryRow(ctx, "SELECT public.consume_email_challenge($1)", stored).Scan(&ok); err != nil || !ok {
		t.Fatalf("consume in tx: %v %v", ok, err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	var verified bool
	if err := admin.QueryRow(ctx, "SELECT email_verified FROM users WHERE id=$1", actor).Scan(&verified); err != nil || verified {
		t.Fatalf("rollback: %v %v", verified, err)
	}
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); results <- service.Confirm(ctx, delivery.token) }()
	}
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		}
	}
	if success != 1 {
		t.Fatalf("concurrent confirmations: %d", success)
	}
	if err := service.Confirm(ctx, delivery.token); err == nil {
		t.Fatal("replay accepted")
	}
	if err := admin.QueryRow(ctx, "SELECT email_verified FROM users WHERE id=$1", actor).Scan(&verified); err != nil || !verified {
		t.Fatalf("verified: %v %v", verified, err)
	}
	if err := service.Request(ctx, actor.String()+"@example.test"); err != nil || delivery.calls != 1 {
		t.Fatal("verified account received another challenge")
	}
	if err := service.Request(ctx, changed.String()+"@example.test"); err != nil {
		t.Fatal(err)
	}
	oldToken := delivery.token
	if _, err := admin.Exec(ctx, "UPDATE users SET email=$2 WHERE id=$1", changed, changed.String()+"-new@example.test"); err != nil {
		t.Fatal(err)
	}
	if err := service.Confirm(ctx, oldToken); err == nil {
		t.Fatal("changed email accepted")
	}
	if _, err := admin.Exec(ctx, "UPDATE users SET email=$2 WHERE id=$1", changed, changed.String()+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if err := service.Confirm(ctx, oldToken); err == nil {
		t.Fatal("old token accepted after email changed back")
	}
	if err := service.Request(ctx, other.String()+"@example.test"); err != nil {
		t.Fatal(err)
	}
	expired := delivery.token
	expiredHash := sha256.Sum256([]byte(expired))
	if _, err := admin.Exec(ctx, "UPDATE email_verification_challenges SET expires_at=clock_timestamp()-interval '1 second' WHERE challenge_hash=$1", hex.EncodeToString(expiredHash[:])); err != nil {
		t.Fatal(err)
	}
	if err := service.Confirm(ctx, expired); err == nil {
		t.Fatal("expired token accepted")
	}
	delivery.err = errors.New("delivery failure")
	if err := service.Request(ctx, other.String()+"@example.test"); !errors.Is(err, delivery.err) {
		t.Fatal("delivery failure hidden")
	}
	delivery.err = nil
	tracked := &trackedAttemptStore{store: NewAttemptStore(limiterPool), hashes: map[string]bool{}}
	t.Cleanup(func() {
		for hash := range tracked.hashes {
			if _, err := admin.Exec(context.Background(), "DELETE FROM identity_attempt_buckets WHERE bucket_hash=$1", hash); err != nil {
				t.Error(err)
			}
		}
	})
	limiter, err := identityapp.NewAttemptLimiter(tracked, []byte(strings.Repeat("b", 32)))
	if err != nil {
		t.Fatal(err)
	}
	policy := identityapp.AttemptPolicy{Limit: 10, Window: time.Minute}
	keyID := "http_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DELETE FROM email_delivery_jobs WHERE key_id=$1", keyID); err != nil {
			t.Error(err)
		}
	})
	cipher, err := identityapp.NewEmailQueueCipher(keyID, map[string][]byte{keyID: []byte(strings.Repeat("k", 32))})
	if err != nil {
		t.Fatal(err)
	}
	queue := NewEmailDeliveryQueue(queueWriter, queueWorker)
	queued, err := identityapp.NewQueuedEmailChallenges(queue, cipher, challengeClock{}, time.Minute, service)
	if err != nil {
		t.Fatal(err)
	}
	worker, err := identityapp.NewEmailDeliveryWorker(queue, cipher, service, identityapp.EmailDeliveryPolicy{Lease: time.Minute, RetryDelay: time.Second, MaxAttempts: 2})
	if err != nil {
		t.Fatal(err)
	}
	guard, err := identityapp.NewGuardedEmailChallenges(queued, limiter, identityapp.EmailChallengePolicies{RequestEmail: policy, RequestNetwork: policy, ConfirmNetwork: policy})
	if err != nil {
		t.Fatal(err)
	}
	observer := &verificationObserverFixture{}
	handler, err := identityhttp.NewEmailVerificationHandler(guard, limiter, verificationNetworkFixture{}, observer, policy)
	if err != nil {
		t.Fatal(err)
	}
	post := func(fn http.HandlerFunc, body string) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, "/test", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		fn(response, request)
		return response
	}
	deliveriesBefore := delivery.calls
	unknown := post(handler.Request, `{"email":"notfound@example.test"}`)
	requested := post(handler.Request, `{"email":"`+httpActor.String()+`@example.test"}`)
	if unknown.Code != http.StatusAccepted || requested.Code != http.StatusAccepted || unknown.Body.String() != requested.Body.String() {
		t.Fatalf("request responses differ: %d %d", unknown.Code, requested.Code)
	}
	if delivery.calls != deliveriesBefore {
		t.Fatal("HTTP request delivered synchronously")
	}
	for i := 0; i < 2; i++ {
		worked, err := worker.RunOne(ctx)
		if err != nil || !worked {
			t.Fatalf("worker: %v %v", worked, err)
		}
	}
	if delivery.calls != deliveriesBefore+1 {
		t.Fatal("worker did not send exactly one known-account message")
	}
	confirmed := post(handler.Confirm, `{"token":"`+delivery.token+`"}`)
	if confirmed.Code != http.StatusNoContent || confirmed.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("confirmation status %d", confirmed.Code)
	}
	replay := post(handler.Confirm, `{"token":"`+delivery.token+`"}`)
	if replay.Code != http.StatusForbidden {
		t.Fatalf("replayed status %d", replay.Code)
	}
	if err := admin.QueryRow(ctx, "SELECT email_verified FROM users WHERE id=$1", httpActor).Scan(&verified); err != nil || !verified {
		t.Fatalf("HTTP verification: %v %v", verified, err)
	}
}
