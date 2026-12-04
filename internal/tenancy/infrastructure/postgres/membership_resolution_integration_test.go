//go:build integration

package postgres

import (
	"context"
	"net/url"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestResolveActiveMembershipNonOwner(t *testing.T) {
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
	name := "lms_scope_" + uuid.NewString()[:8]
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
	actor, tenant, other := uuid.New(), uuid.New(), uuid.New()
	slug := "test-" + tenant.String()
	if _, err := admin.Exec(ctx, "INSERT INTO users(id,email) VALUES ($1,$2)", actor, actor.String()+"@example.org"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(ctx, "DELETE FROM users WHERE id=$1", actor); err != nil {
			t.Error(err)
		}
	})
	for _, id := range []uuid.UUID{tenant, other} {
		if _, err := admin.Exec(ctx, "INSERT INTO tenants(id,slug,name) VALUES ($1,$2,'Test')", id, "test-"+id.String()); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if _, err := admin.Exec(ctx, "DELETE FROM tenants WHERE id=$1", id); err != nil {
				t.Error(err)
			}
		})
	}
	membership := uuid.New()
	if _, err := admin.Exec(ctx, "INSERT INTO memberships(id,tenant_id,user_id) VALUES ($1,$2,$3)", membership, tenant, actor); err != nil {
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
	t.Cleanup(client.Close)
	reader := NewActiveMembershipReader(client)
	if _, _, err := reader.ResolveActiveMembership(ctx, actor, slug); err == nil {
		t.Fatal("function is public")
	}
	if _, err := admin.Exec(ctx, "GRANT EXECUTE ON FUNCTION public.resolve_active_membership(uuid,text) TO "+role); err != nil {
		t.Fatal(err)
	}
	got, _, err := reader.ResolveActiveMembership(ctx, actor, slug)
	if err != nil || got != tenant {
		t.Fatalf("tenant=%v err=%v", got, err)
	}
	if _, _, err := reader.ResolveActiveMembership(ctx, actor, "test-"+other.String()); err == nil {
		t.Fatal("other tenant resolved")
	}
	if _, err := admin.Exec(ctx, "UPDATE memberships SET status='revoked' WHERE id=$1", membership); err != nil {
		t.Fatal(err)
	}
	if _, _, err := reader.ResolveActiveMembership(ctx, actor, slug); err == nil {
		t.Fatal("revoked membership accepted")
	}
	if _, err := client.Exec(ctx, "SELECT * FROM memberships"); err == nil {
		t.Fatal("direct membership read allowed")
	}
}
