//go:build integration

package postgres

import (
	"context"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/dexotic/dexotic-lms/internal/identity/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestSessionProjectionNonOwner(t *testing.T) {
	dsn := os.Getenv("LMS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("LMS_TEST_DATABASE_URL is required")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	name := "lms_session_" + uuid.NewString()[:8]
	role := pgx.Identifier{name}.Sanitize()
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
	user, session, hash := uuid.New(), uuid.New(), uuid.NewString()
	if _, err := admin.Exec(ctx, "INSERT INTO users(id,email,email_verified) VALUES ($1,$2,true)", user, user.String()+"@example.org"); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(ctx, "DELETE FROM users WHERE id=$1", user)
	if _, err := admin.Exec(ctx, "INSERT INTO sessions(id,user_id,refresh_token_hash,expires_at) VALUES ($1,$2,$3,clock_timestamp()+interval '1 hour')", session, user, hash); err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	parsed.User = url.User(name)
	client, err := pgxpool.New(ctx, parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	repo := NewSessionRepo(client)
	if _, err := repo.ResolveActiveUser(ctx, hash, time.Now()); err == nil {
		t.Fatal("projection was executable by PUBLIC")
	}
	if _, err := admin.Exec(ctx, "GRANT EXECUTE ON FUNCTION public.resolve_active_session(text) TO "+role); err != nil {
		t.Fatal(err)
	}
	if got, err := repo.ResolveActiveUser(ctx, hash, time.Now()); err != nil || got != user {
		t.Fatalf("resolved=%s error=%v", got, err)
	}
	for _, table := range []string{"users", "sessions"} {
		if _, err := client.Exec(ctx, "SELECT * FROM "+table); err == nil {
			t.Fatalf("role can read %s directly", table)
		}
	}
	if _, err := admin.Exec(ctx, "UPDATE sessions SET revoked_at=clock_timestamp() WHERE id=$1", session); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ResolveActiveUser(ctx, hash, time.Now()); err == nil {
		t.Fatal("revoked session accepted")
	}
	proof := uuid.NewString()
	if _, err := admin.Exec(ctx, "INSERT INTO authentication_proofs(proof_hash,user_id,expires_at) VALUES ($1,$2,clock_timestamp()+interval '1 hour')", proof, user); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	issued := &domain.Session{ID: uuid.New(), UserID: user, RefreshTokenHash: uuid.NewString(), CreatedAt: now, ExpiresAt: now.Add(time.Hour)}
	if err := repo.CreateAuthorized(ctx, issued, proof); err == nil {
		t.Fatal("session issuance was public")
	}
	if _, err := admin.Exec(ctx, "GRANT EXECUTE ON FUNCTION public.issue_proven_session(uuid,uuid,text,text,text,text,timestamptz,timestamptz), public.revoke_owned_session(uuid,text) TO "+role); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateAuthorized(ctx, issued, proof); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateAuthorized(ctx, issued, proof); err == nil {
		t.Fatal("proof reused")
	}
	if err := repo.RevokeOwned(ctx, uuid.New(), issued.RefreshTokenHash, now); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ResolveActiveUser(ctx, issued.RefreshTokenHash, now); err != nil {
		t.Fatalf("wrong actor revoked session: %v", err)
	}
	if err := repo.RevokeOwned(ctx, user, issued.RefreshTokenHash, now); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ResolveActiveUser(ctx, issued.RefreshTokenHash, now); err == nil {
		t.Fatal("revoked session accepted")
	}
	if _, err := client.Exec(ctx, "SELECT * FROM authentication_proofs"); err == nil {
		t.Fatal("proof table was readable")
	}
}
