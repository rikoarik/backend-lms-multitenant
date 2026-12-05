//go:build integration

package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/dexotic/dexotic-lms/internal/identity/application/sessionctx"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPendingInvitationsRequireVerifiedRecipient(t *testing.T) {
	dsn := os.Getenv("LMS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("LMS_TEST_DATABASE_URL is required")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	name := "lms_invites_" + uuid.NewString()[:8]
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
	if _, err := admin.Exec(ctx, "GRANT EXECUTE ON FUNCTION public.list_pending_invitations(uuid,text) TO "+role); err != nil {
		t.Fatal(err)
	}
	actor, other, tenant := uuid.New(), uuid.New(), uuid.New()
	email := actor.String() + "@example.org"
	if _, err := admin.Exec(ctx, "INSERT INTO users(id,email,email_verified) VALUES ($1,$2,true),($3,$4,true)", actor, email, other, other.String()+"@example.org"); err != nil {
		t.Fatal(err)
	}
	token := uuid.NewString() + uuid.NewString()
	digest := sha256.Sum256([]byte(token))
	if _, err := admin.Exec(ctx, "INSERT INTO sessions(user_id,refresh_token_hash,expires_at) VALUES($1,$2,clock_timestamp()+interval '1 hour')", actor, hex.EncodeToString(digest[:])); err != nil {
		t.Fatal(err)
	}
	verified := sessionctx.WithVerifiedToken(ctx, token)
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, "DELETE FROM users WHERE id=$1 OR id=$2", actor, other); err != nil {
			t.Error(err)
		}
	})
	if _, err := admin.Exec(ctx, "INSERT INTO tenants(id,slug,name) VALUES ($1,$2,'Test')", tenant, "test-"+tenant.String()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, "DELETE FROM tenants WHERE id=$1", tenant); err != nil {
			t.Error(err)
		}
	})
	pending, expired, accepted := uuid.New(), uuid.New(), uuid.New()
	for _, inv := range []struct {
		id             uuid.UUID
		email, expires string
		accepted       bool
	}{
		{pending, strings.ToUpper(email), "1 hour", false},
		{expired, email, "-1 hour", false},
		{accepted, email, "1 hour", true},
		{uuid.New(), other.String() + "@example.org", "1 hour", false},
	} {
		if _, err := admin.Exec(ctx, `INSERT INTO invitations(id,tenant_id,email,role,token_hash,expires_at,accepted_at)
			VALUES ($1,$2,$3,'learner',$4,clock_timestamp()+$5::interval,CASE WHEN $6 THEN clock_timestamp() ELSE NULL END)`,
			inv.id, tenant, inv.email, uuid.NewString(), inv.expires, inv.accepted); err != nil {
			t.Fatal(err)
		}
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
	t.Cleanup(client.Close)
	reader := NewPendingInvitationReader(client)
	items, err := reader.ListPending(verified, actor)
	if err != nil || len(items) != 1 || items[0].ID != pending {
		t.Fatalf("items=%+v err=%v", items, err)
	}
	if _, err := reader.ListPending(ctx, actor); err == nil {
		t.Fatal("missing session accepted")
	}
	if _, err := reader.ListPending(verified, other); err == nil {
		t.Fatal("different actor accepted")
	}
	if _, err := admin.Exec(ctx, "UPDATE users SET email_verified=false WHERE id=$1", actor); err != nil {
		t.Fatal(err)
	}
	items, err = reader.ListPending(verified, actor)
	if err == nil || len(items) != 0 {
		t.Fatalf("unverified items=%+v err=%v", items, err)
	}
	if _, err := client.Exec(ctx, "SELECT * FROM invitations"); err == nil {
		t.Fatal("direct invitation read allowed")
	}
}
