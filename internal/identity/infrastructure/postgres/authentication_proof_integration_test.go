//go:build integration

package postgres

import (
	"context"
	"errors"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dexotic/dexotic-lms/internal/identity/application"
	"github.com/dexotic/dexotic-lms/internal/identity/domain"
)

type verifiedAdapter struct{ userID uuid.UUID }

func (v verifiedAdapter) VerifyAuthentication(_ context.Context, evidence []byte) (uuid.UUID, error) {
	if string(evidence) != "verified-test-evidence" {
		return uuid.Nil, errors.New("invalid evidence")
	}
	return v.userID, nil
}

func TestProofIssuerAndSessionUseSeparateRoles(t *testing.T) {
	dsn := os.Getenv("LMS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("LMS_TEST_DATABASE_URL is required")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	createRole := func(prefix string) (*pgxpool.Pool, string) {
		t.Helper()
		name := prefix + uuid.NewString()[:8]
		role := pgx.Identifier{name}.Sanitize()
		if _, err := admin.Exec(ctx, "CREATE ROLE "+role+" LOGIN NOSUPERUSER NOBYPASSRLS"); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if _, err := admin.Exec(ctx, "DROP OWNED BY "+role); err != nil {
				t.Error(err)
			}
			if _, err := admin.Exec(ctx, "DROP ROLE "+role); err != nil {
				t.Error(err)
			}
		})
		parsed, err := url.Parse(dsn)
		if err != nil {
			t.Fatal(err)
		}
		parsed.User = url.User(name)
		pool, err := pgxpool.New(ctx, parsed.String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		return pool, role
	}
	t.Cleanup(admin.Close)
	idp, idpRole := createRole("lms_idp_")
	api, apiRole := createRole("lms_api_")
	if _, err := admin.Exec(ctx, "GRANT EXECUTE ON FUNCTION public.record_authentication_proof(uuid,text,timestamptz) TO "+idpRole); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "GRANT EXECUTE ON FUNCTION public.issue_proven_session(uuid,uuid,text,text,text,text,timestamptz,timestamptz), public.resolve_active_session(text) TO "+apiRole); err != nil {
		t.Fatal(err)
	}
	userID := uuid.New()
	if _, err := admin.Exec(ctx, "INSERT INTO users(id,email,email_verified) VALUES ($1,$2,true)", userID, userID.String()+"@example.org"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, "DELETE FROM users WHERE id=$1", userID); err != nil {
			t.Error(err)
		}
	})
	proofs := NewAuthenticationProofStore(idp)
	proofService, err := application.NewAuthenticationProofService(verifiedAdapter{userID}, proofs, testClock{}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := proofService.Complete(ctx, []byte("invalid")); err == nil {
		t.Fatal("invalid provider evidence accepted")
	}
	id, proof, err := proofService.Complete(ctx, []byte("verified-test-evidence"))
	if err != nil || id != userID || proof == "" {
		t.Fatalf("proof failed: %s %v", id, err)
	}
	if err := NewAuthenticationProofStore(api).RecordProof(ctx, userID, uuid.NewString(), time.Now().Add(time.Minute)); err == nil {
		t.Fatal("API role could create proof")
	}
	sessions, err := application.NewSessionService(NewSessionRepo(api), testClock{}, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	otherUser := uuid.New()
	if _, err := admin.Exec(ctx, "INSERT INTO users(id,email,email_verified) VALUES ($1,$2,true)", otherUser, otherUser.String()+"@example.org"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, "DELETE FROM users WHERE id=$1", otherUser); err != nil {
			t.Error(err)
		}
	})
	if token, err := sessions.IssueFromProof(ctx, otherUser, proof); err == nil || token != "" {
		t.Fatal("proof accepted for another user")
	}
	token, err := sessions.Issue(ctx, &domain.User{ID: userID, EmailVerified: true}, proof)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sessions.Issue(ctx, &domain.User{ID: userID, EmailVerified: true}, proof); err == nil {
		t.Fatal("proof reused")
	}
	if got, err := sessions.Verify(ctx, token); err != nil || got != userID {
		t.Fatalf("session=%s err=%v", got, err)
	}
	completion := application.NewSignInCompletion(proofService, sessions)
	credential, err := completion.Complete(ctx, []byte("verified-test-evidence"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := sessions.Verify(ctx, credential); err != nil || got != userID {
		t.Fatalf("completed sign-in user=%s error=%v", got, err)
	}
	if _, err := completion.Complete(ctx, []byte("invalid")); err == nil {
		t.Fatal("invalid evidence completed sign-in")
	}
	if _, err := admin.Exec(ctx, "UPDATE users SET email_verified=false WHERE id=$1", userID); err != nil {
		t.Fatal(err)
	}
	if credential, err := completion.Complete(ctx, []byte("verified-test-evidence")); err == nil || credential != "" {
		t.Fatal("unverified user received a session")
	}
	if err := NewSessionRepo(idp).CreateAuthorized(ctx, &domain.Session{ID: uuid.New(), UserID: userID, RefreshTokenHash: uuid.NewString(), CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)}, uuid.NewString()); err == nil {
		t.Fatal("identity role could issue session")
	}
}
