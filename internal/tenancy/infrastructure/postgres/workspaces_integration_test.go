//go:build integration

package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"os"
	"testing"

	"github.com/dexotic/dexotic-lms/internal/identity/application/sessionctx"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestWorkspacesAreScopedToActiveMembership(t *testing.T) {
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
	name := "lms_workspace_" + uuid.NewString()[:8]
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
	if _, err := admin.Exec(ctx, "GRANT EXECUTE ON FUNCTION public.list_active_workspaces(uuid,text) TO "+role); err != nil {
		t.Fatal(err)
	}
	actor, other := uuid.New(), uuid.New()
	for _, user := range []uuid.UUID{actor, other} {
		if _, err := admin.Exec(ctx, "INSERT INTO users(id,email,email_verified) VALUES ($1,$2,true)", user, user.String()+"@example.org"); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if _, err := admin.Exec(ctx, "DELETE FROM users WHERE id=$1", user); err != nil {
				t.Error(err)
			}
		})
	}
	token := uuid.NewString() + uuid.NewString()
	digest := sha256.Sum256([]byte(token))
	if _, err := admin.Exec(ctx, "INSERT INTO sessions(user_id,refresh_token_hash,expires_at) VALUES($1,$2,clock_timestamp()+interval '1 hour')", actor, hex.EncodeToString(digest[:])); err != nil {
		t.Fatal(err)
	}
	verified := sessionctx.WithVerifiedToken(ctx, token)
	tenants := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	for _, tenant := range tenants {
		if _, err := admin.Exec(ctx, "INSERT INTO tenants(id,slug,name,preset) VALUES ($1,$2,'Test','highered')", tenant, "test-"+tenant.String()); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if _, err := admin.Exec(ctx, "DELETE FROM tenants WHERE id=$1", tenant); err != nil {
				t.Error(err)
			}
		})
	}
	for _, m := range []struct {
		tenant, user uuid.UUID
		status       string
	}{
		{tenants[0], actor, "active"}, {tenants[1], actor, "revoked"}, {tenants[2], other, "active"},
	} {
		if _, err := admin.Exec(ctx, "INSERT INTO memberships(id,tenant_id,user_id,status) VALUES ($1,$2,$3,$4)", uuid.New(), m.tenant, m.user, m.status); err != nil {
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
	reader := NewWorkspaceReader(client)
	items, err := reader.ListActiveWorkspaces(verified, actor)
	if err != nil || len(items) != 1 || items[0].TenantID != tenants[0] || items[0].Preset != "higher_ed" {
		t.Fatalf("workspaces=%+v err=%v", items, err)
	}
	if _, err := client.Exec(ctx, "SELECT * FROM tenants"); err == nil {
		t.Fatal("direct tenant read allowed")
	}
	if _, err := reader.ListActiveWorkspaces(ctx, actor); err == nil {
		t.Fatal("missing session accepted")
	}
	if _, err := reader.ListActiveWorkspaces(verified, other); err == nil {
		t.Fatal("different actor accepted")
	}
	if _, err := admin.Exec(ctx, "UPDATE sessions SET expires_at=clock_timestamp()-interval '1 second' WHERE user_id=$1", actor); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.ListActiveWorkspaces(verified, actor); err == nil {
		t.Fatal("expired session accepted")
	}
	if _, err := admin.Exec(ctx, "UPDATE sessions SET expires_at=clock_timestamp()+interval '1 hour' WHERE user_id=$1", actor); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "UPDATE sessions SET revoked_at=clock_timestamp() WHERE user_id=$1", actor); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.ListActiveWorkspaces(verified, actor); err == nil {
		t.Fatal("revoked session accepted")
	}
}
