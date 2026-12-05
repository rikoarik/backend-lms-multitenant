//go:build integration

package postgres

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/dexotic/dexotic-lms/internal/identity/application"
	"github.com/dexotic/dexotic-lms/internal/identity/domain"
	"github.com/dexotic/dexotic-lms/internal/identity/infrastructure/passwordauth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type mfaPolicyFixture struct {
	allowed bool
	calls   int
	hook    func()
	user    uuid.UUID
	version int64
}

func (p *mfaPolicyFixture) AuthorizeAuthentication(_ context.Context, user uuid.UUID, version int64, evidence []byte) (bool, error) {
	p.calls++
	p.user = user
	p.version = version
	if p.hook != nil {
		p.hook()
	}
	return p.allowed && string(evidence) == `"test-factor"`, nil
}

func TestPasswordProofRequiresCurrentSnapshotAndMFAPolicy(t *testing.T) {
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
		name := "lms_password_" + uuid.NewString()[:8]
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
	verifierPool := makeRole("public.read_password_authentication_snapshot(text),public.record_authentication_proof(uuid,bigint,text,timestamptz)")
	sessionPool := makeRole("public.issue_proven_session(uuid,uuid,text,text,text,text,timestamptz,timestamptz),public.resolve_active_session(text)")
	if _, err := sessionPool.Exec(ctx, "SELECT * FROM public.read_password_authentication_snapshot('test@example.test')"); err == nil {
		t.Fatal("session role read password snapshot")
	}
	if _, err := verifierPool.Exec(ctx, "SELECT * FROM public.users"); err == nil {
		t.Fatal("verifier role read users table directly")
	}
	passwordHash, err := domain.HashPassword("Example123")
	if err != nil {
		t.Fatal(err)
	}
	user, unverified, external := uuid.New(), uuid.New(), uuid.New()
	email := user.String() + "@example.test"
	if _, err := admin.Exec(ctx, "INSERT INTO users(id,email,email_verified,password_hash) VALUES($1,$2,true,$3),($4,$5,false,$3),($6,$7,true,NULL)", user, email, passwordHash, unverified, unverified.String()+"@example.test", external, external.String()+"@example.test"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DELETE FROM users WHERE id=ANY($1)", []uuid.UUID{user, unverified, external}); err != nil {
			t.Error(err)
		}
	})
	reader := NewPasswordSnapshotReader(verifierPool)
	if _, err := application.NewPasswordAuthenticator(reader, nil); err == nil {
		t.Fatal("missing MFA policy accepted")
	}
	policy := &mfaPolicyFixture{allowed: true}
	passwords, err := application.NewPasswordAuthenticator(reader, policy)
	if err != nil {
		t.Fatal(err)
	}
	verifier := passwordauth.NewVerifier(passwords)
	proofs, err := application.NewAuthenticationProofService(verifier, NewAuthenticationProofStore(verifierPool), testClock{}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	sessions, err := application.NewSessionService(NewSessionRepo(sessionPool), testClock{}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	completion := application.NewSignInCompletion(proofs, sessions)
	evidence := func(address, password string, factor any) []byte {
		t.Helper()
		data, err := json.Marshal(map[string]any{"email": address, "password": password, "factor": factor})
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	for _, address := range []string{"unknown@example.test", unverified.String() + "@example.test", external.String() + "@example.test"} {
		if _, err := completion.Complete(ctx, evidence(address, "Example123", "test-factor")); err == nil {
			t.Fatal("ineligible account authenticated")
		}
	}
	if _, err := completion.Complete(ctx, evidence(email, "incorrect", "test-factor")); err == nil || policy.calls != 0 {
		t.Fatal("invalid password reached MFA policy")
	}
	policy.allowed = false
	if _, err := completion.Complete(ctx, evidence(email, "Example123", "test-factor")); err == nil {
		t.Fatal("denied MFA policy authenticated")
	}
	policy.allowed = true
	if _, err := completion.Complete(ctx, evidence(email, "Example123", "wrong-factor")); err == nil {
		t.Fatal("invalid factor authenticated")
	}
	if _, err := completion.Complete(ctx, []byte(`{"email":"x","password":"x","unknown":true}`)); err == nil {
		t.Fatal("unknown evidence field accepted")
	}
	if _, err := completion.Complete(ctx, []byte(strings.Repeat("a", 4097))); err == nil {
		t.Fatal("oversized evidence accepted")
	}
	credential, err := completion.Complete(ctx, evidence(strings.ToUpper(email), "Example123", "test-factor"))
	if err != nil {
		t.Fatal(err)
	}
	if policy.user != user || policy.version != 0 {
		t.Fatal("wrong MFA identity or version")
	}
	if id, err := sessions.Verify(ctx, credential); err != nil || id != user {
		t.Fatal("issued session invalid")
	}
	changedHash, err := domain.HashPassword("Different123")
	if err != nil {
		t.Fatal(err)
	}
	policy.hook = func() {
		if _, err := admin.Exec(ctx, "UPDATE users SET password_hash=$2 WHERE id=$1", user, changedHash); err != nil {
			t.Fatal(err)
		}
	}
	if credential, err := completion.Complete(ctx, evidence(email, "Example123", "test-factor")); err == nil || credential != "" {
		t.Fatal("credential change race issued session")
	}
	policy.hook = nil
	if _, err := completion.Complete(ctx, evidence(email, "Example123", "test-factor")); err == nil {
		t.Fatal("old password accepted")
	}
	if credential, err := completion.Complete(ctx, evidence(email, "Different123", "test-factor")); err != nil || credential == "" || policy.version != 1 {
		t.Fatal("new password did not use new snapshot")
	}
}
