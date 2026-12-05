//go:build integration

package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	identityapp "github.com/dexotic/dexotic-lms/internal/identity/application"
	identitydb "github.com/dexotic/dexotic-lms/internal/identity/infrastructure/postgres"
	"github.com/dexotic/dexotic-lms/internal/shared/clock"
	"github.com/dexotic/dexotic-lms/internal/shared/config"
	testpostgres "github.com/dexotic/dexotic-lms/internal/testutil/postgres"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type apiDeliveryFixture struct {
	token string
	calls int
}

func (d *apiDeliveryFixture) SendVerification(_ context.Context, _ string, token string, _ time.Time) error {
	d.token = token
	d.calls++
	return nil
}

func TestConfiguredEmailAPIRoutesAndRoleIsolation(t *testing.T) {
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
		name := "lms_email_api_" + uuid.NewString()[:8]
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
	writerDSN, writer := makeRole("public.enqueue_email_delivery(uuid,text,bytea,timestamptz)")
	consumerDSN, consumer := makeRole("public.consume_email_challenge(text)")
	limiterDSN, limiter := makeRole("public.charge_identity_attempts(text[],integer[],bigint[])")
	_, issuer := makeRole("public.issue_email_challenge(text,text,timestamptz)")
	_, workerPool := makeRole("public.claim_email_delivery(bigint,integer),public.ack_email_delivery(uuid,uuid),public.fail_email_delivery(uuid,uuid,bigint,integer)")
	if err := identitydb.ValidateEmailAPIRoles(ctx, writer, consumer, limiter); err != nil {
		t.Fatalf("separated roles rejected: %v", err)
	}
	if err := identitydb.ValidateEmailAPIRoles(ctx, writer, writer, limiter); err == nil {
		t.Fatal("reused role accepted")
	}
	if err := identitydb.ValidateEmailAPIRoles(ctx, admin, consumer, limiter); err == nil {
		t.Fatal("privileged role accepted")
	}
	var writerName string
	if err := writer.QueryRow(ctx, "SELECT current_user").Scan(&writerName); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "GRANT EXECUTE ON FUNCTION public.issue_email_challenge(text,text,timestamptz) TO "+pgx.Identifier{writerName}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	if err := identitydb.ValidateEmailAPIRoles(ctx, writer, consumer, limiter); err == nil {
		t.Fatal("issuer privilege accepted on writer")
	}
	if _, err := admin.Exec(ctx, "REVOKE EXECUTE ON FUNCTION public.issue_email_challenge(text,text,timestamptz) FROM "+pgx.Identifier{writerName}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	var issuerName string
	if err := issuer.QueryRow(ctx, "SELECT current_user").Scan(&issuerName); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "ALTER ROLE "+pgx.Identifier{writerName}.Sanitize()+" NOINHERIT"); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "GRANT "+pgx.Identifier{issuerName}.Sanitize()+" TO "+pgx.Identifier{writerName}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	if err := identitydb.ValidateEmailAPIRoles(ctx, writer, consumer, limiter); err == nil {
		t.Fatal("assumable issuer role accepted")
	}
	if _, err := admin.Exec(ctx, "REVOKE "+pgx.Identifier{issuerName}.Sanitize()+" FROM "+pgx.Identifier{writerName}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	keyID := "api_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	queueKey := []byte(strings.Repeat("q", 32))
	limiterKey := []byte(strings.Repeat("l", 32))
	cfg := config.EmailAPI{Enabled: true, WriterDatabaseURL: writerDSN, ConsumerDatabaseURL: consumerDSN, LimiterDatabaseURL: limiterDSN, ActiveKeyID: keyID, QueueKeysJSON: `{"` + keyID + `":"` + base64.StdEncoding.EncodeToString(queueKey) + `"}`, LimiterKeyBase64: base64.StdEncoding.EncodeToString(limiterKey), NetworkMode: "direct", IPv4Prefix: 32, IPv6Prefix: 64, QueueTTL: time.Minute}
	cfg.Ingress = config.EmailAPIPolicy{Limit: 4, Window: time.Minute}
	cfg.RequestEmail = config.EmailAPIPolicy{Limit: 10, Window: time.Minute}
	cfg.RequestNetwork = cfg.RequestEmail
	cfg.ConfirmNetwork = cfg.RequestEmail
	handler, cleanup, err := buildEmailAPI(ctx, dsn, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cleanup)
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DELETE FROM email_delivery_jobs WHERE key_id=$1", keyID); err != nil {
			t.Error(err)
		}
	})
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
	// Use a unique direct-network identity and remove only this test's buckets.
	networkHost := fmt.Sprintf("198.18.%d.%d", user[0], user[1])
	network := networkHost + ":1234"
	bucketHash := func(namespace, subject string) string {
		mac := hmac.New(sha256.New, limiterKey)
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(len(namespace)))
		mac.Write(size[:])
		mac.Write([]byte(namespace))
		mac.Write([]byte(subject))
		return hex.EncodeToString(mac.Sum(nil))
	}
	networkScope := networkHost + "/32"
	toClean := []string{bucketHash("email-verification-ingress", networkScope), bucketHash("email-verification-request-network", networkScope), bucketHash("email-verification-confirm-network", networkScope), bucketHash("email-verification-request-email", email), bucketHash("email-verification-request-email", "unknown@example.test")}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DELETE FROM identity_attempt_buckets WHERE bucket_hash=ANY($1)", toClean); err != nil {
			t.Error(err)
		}
	})
	router := chi.NewRouter()
	mountEmailVerification(router, handler)
	post := func(path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", "203.0.113.44")
		req.RemoteAddr = network
		resp := httptest.NewRecorder()
		router.ServeHTTP(resp, req)
		return resp
	}
	unknown := post("/auth/email-verification/request", `{"email":"unknown@example.test"}`)
	known := post("/auth/email-verification/request", `{"email":"`+email+`"}`)
	if unknown.Code != http.StatusAccepted || known.Code != http.StatusAccepted || unknown.Body.String() != known.Body.String() {
		t.Fatalf("request responses differ %d %d", unknown.Code, known.Code)
	}
	var count int
	if err := admin.QueryRow(ctx, "SELECT count(*) FROM email_delivery_jobs WHERE key_id=$1 AND completed_at IS NULL", keyID).Scan(&count); err != nil || count != 2 {
		t.Fatalf("queued %d %v", count, err)
	}
	cipher, err := identityapp.NewEmailQueueCipher(keyID, map[string][]byte{keyID: queueKey})
	if err != nil {
		t.Fatal(err)
	}
	delivery := &apiDeliveryFixture{}
	challenge, err := identityapp.NewEmailChallengeService(identitydb.NewEmailChallengeStore(issuer, nil), delivery, clock.SystemClock{}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	worker, err := identityapp.NewEmailDeliveryWorker(identitydb.NewEmailDeliveryQueue(nil, workerPool), cipher, challenge, identityapp.EmailDeliveryPolicy{Lease: time.Minute, RetryDelay: time.Second, MaxAttempts: 2})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		worked, err := worker.RunOne(ctx)
		if err != nil || !worked {
			t.Fatalf("worker %v %v", worked, err)
		}
	}
	if delivery.calls != 1 {
		t.Fatal("delivery count incorrect")
	}
	confirm := post("/auth/email-verification/confirm", `{"token":"`+delivery.token+`"}`)
	if confirm.Code != http.StatusNoContent {
		t.Fatalf("confirm status %d", confirm.Code)
	}
	replay := post("/auth/email-verification/confirm", `{"token":"`+delivery.token+`"}`)
	if replay.Code != http.StatusForbidden {
		t.Fatalf("replay status %d", replay.Code)
	}
	blocked := post("/auth/email-verification/request", `{"email":"`+email+`"}`)
	if blocked.Code != http.StatusTooManyRequests {
		t.Fatalf("network limit status %d", blocked.Code)
	}
	var verified bool
	if err := admin.QueryRow(ctx, "SELECT email_verified FROM users WHERE id=$1", user).Scan(&verified); err != nil || !verified {
		t.Fatalf("account not verified: %v", err)
	}
}
