//go:build integration

package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	identityapp "github.com/dexotic/dexotic-lms/internal/identity/application"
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
	actor, other, changed := uuid.New(), uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{actor, other, changed} {
		if _, err := admin.Exec(ctx, "INSERT INTO users(id,email) VALUES($1,$2)", id, id.String()+"@example.test"); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DELETE FROM users WHERE id=ANY($1)", []uuid.UUID{actor, other, changed}); err != nil {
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
}
