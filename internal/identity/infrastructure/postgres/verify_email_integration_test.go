//go:build integration

package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	identityapp "github.com/dexotic/dexotic-lms/internal/identity/application"
)

type emailVerifierFixture struct{ verified identityapp.VerifiedEmail }

func (v emailVerifierFixture) VerifyEmail(context.Context, []byte) (identityapp.VerifiedEmail, error) {
	return v.verified, nil
}

func TestEmailConfirmationAtomicAndRestricted(t *testing.T) {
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
	name := "lms_email_" + uuid.NewString()[:8]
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
	if err := admin.QueryRow(ctx, "SELECT has_function_privilege($1,'public.confirm_verified_email(uuid,text,text)','EXECUTE')", name).Scan(&public); err != nil || public {
		t.Fatalf("unexpected public privilege: %v %v", public, err)
	}
	if _, err := admin.Exec(ctx, "GRANT EXECUTE ON FUNCTION public.confirm_verified_email(uuid,text,text) TO "+role); err != nil {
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
	if _, err := pool.Exec(ctx, "SELECT * FROM public.email_verification_receipts"); err == nil {
		t.Fatal("receipt table directly readable")
	}
	actor, other, deleted := uuid.New(), uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{actor, other, deleted} {
		if _, err := admin.Exec(ctx, "INSERT INTO users(id,email) VALUES($1,$2)", id, id.String()+"@example.test"); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DELETE FROM users WHERE id=ANY($1)", []uuid.UUID{actor, other, deleted}); err != nil {
			t.Error(err)
		}
	})
	if _, err := admin.Exec(ctx, "UPDATE users SET deleted_at=clock_timestamp() WHERE id=$1", deleted); err != nil {
		t.Fatal(err)
	}
	hash := func(value string) string { sum := sha256.Sum256([]byte(value)); return hex.EncodeToString(sum[:]) }
	store := NewEmailVerificationStore(pool)
	receipt := hash(uuid.NewString())
	email := actor.String() + "@example.test"
	if ok, err := store.ConfirmEmail(ctx, actor, "wrong@example.test", receipt); err != nil || ok {
		t.Fatalf("wrong email: %v %v", ok, err)
	}
	if ok, err := store.ConfirmEmail(ctx, deleted, deleted.String()+"@example.test", receipt); err != nil || ok {
		t.Fatalf("deleted user: %v %v", ok, err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var confirmed bool
	if err := tx.QueryRow(ctx, "SELECT public.confirm_verified_email($1,$2,$3)", actor, email, receipt).Scan(&confirmed); err != nil || !confirmed {
		t.Fatalf("transaction confirmation: %v %v", confirmed, err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	var verified bool
	if err := admin.QueryRow(ctx, "SELECT email_verified FROM users WHERE id=$1", actor).Scan(&verified); err != nil || verified {
		t.Fatalf("rollback verification: %v %v", verified, err)
	}
	var count int
	if err := admin.QueryRow(ctx, "SELECT count(*) FROM email_verification_receipts WHERE user_id=$1", actor).Scan(&count); err != nil || count != 0 {
		t.Fatalf("rollback receipt: %d %v", count, err)
	}
	type result struct {
		ok  bool
		err error
	}
	results := make(chan result, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ok, err := store.ConfirmEmail(ctx, actor, email, receipt)
			results <- result{ok, err}
		}()
	}
	wg.Wait()
	close(results)
	success := 0
	for r := range results {
		if r.err != nil {
			t.Fatal(r.err)
		}
		if r.ok {
			success++
		}
	}
	if success != 1 {
		t.Fatalf("concurrent successes: %d", success)
	}
	if ok, err := store.ConfirmEmail(ctx, other, other.String()+"@example.test", receipt); err != nil || ok {
		t.Fatalf("cross-user replay: %v %v", ok, err)
	}
	if err := admin.QueryRow(ctx, "SELECT email_verified FROM users WHERE id=$1", other).Scan(&verified); err != nil || verified {
		t.Fatalf("other user changed: %v %v", verified, err)
	}
	service := identityapp.NewEmailVerificationService(emailVerifierFixture{verified: identityapp.VerifiedEmail{UserID: other, Email: other.String() + "@example.test", ReceiptKey: []byte("verified-test-assertion")}}, store)
	if err := service.Confirm(ctx, []byte("test-evidence")); err != nil {
		t.Fatal(err)
	}
	if err := service.Confirm(ctx, []byte("test-evidence")); err == nil {
		t.Fatal("verification assertion reused")
	}
	if err := admin.QueryRow(ctx, "SELECT email_verified FROM users WHERE id=$1", other).Scan(&verified); err != nil || !verified {
		t.Fatalf("service verification: %v %v", verified, err)
	}
}
