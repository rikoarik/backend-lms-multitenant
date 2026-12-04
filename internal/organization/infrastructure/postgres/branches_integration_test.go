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

	orgapp "github.com/dexotic/dexotic-lms/internal/organization/application"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
	"github.com/dexotic/dexotic-lms/internal/shared/tenantctx"
)

func TestBranchAuthorizationRespectsGrantScopeAndRevocation(t *testing.T) {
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
	roleName := "lms_auth_" + uuid.NewString()[:8]
	role := pgx.Identifier{roleName}.Sanitize()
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
	if _, err := admin.Exec(ctx, "GRANT SELECT ON branches,memberships,role_grants,role_permissions,permissions TO "+role); err != nil {
		t.Fatal(err)
	}
	tenant, user, membership, tenantRole, branchA, branchB, grant := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	if _, err := admin.Exec(ctx, "INSERT INTO tenants(id,slug,name) VALUES ($1,$2,'Test')", tenant, tenant.String()); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(ctx, "DELETE FROM tenants WHERE id=$1", tenant)
	if _, err := admin.Exec(ctx, "INSERT INTO users(id,email) VALUES ($1,$2)", user, user.String()+"@example.org"); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(ctx, "DELETE FROM users WHERE id=$1", user)
	if _, err := admin.Exec(ctx, "INSERT INTO memberships(id,tenant_id,user_id) VALUES ($1,$2,$3)", membership, tenant, user); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "INSERT INTO roles(id,tenant_id,key,name) VALUES ($1,$2,'reader','Reader')", tenantRole, tenant); err != nil {
		t.Fatal(err)
	}
	for _, branch := range []uuid.UUID{branchA, branchB} {
		if _, err := admin.Exec(ctx, "INSERT INTO branches(id,tenant_id,code,name) VALUES ($1,$2,$3,'Branch')", branch, tenant, branch.String()); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := admin.Exec(ctx, "INSERT INTO role_grants(id,tenant_id,membership_id,role_id,branch_id) VALUES ($1,$2,$3,$4,$5)", grant, tenant, membership, tenantRole, branchA); err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	parsed.User = url.User(roleName)
	pool, err := db.Connect(ctx, parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	reader := NewBranchReader(pool)
	read := func(want ...uuid.UUID) {
		t.Helper()
		branches, err := reader.ListAuthorized(ctx, user, tenant, 100, nil)
		if err != nil {
			t.Fatal(err)
		}
		got := make(map[uuid.UUID]bool)
		for _, branch := range branches {
			got[branch.ID] = true
		}
		if len(got) != len(want) {
			t.Fatalf("allowed=%v want=%v", branches, want)
		}
		for _, id := range want {
			if !got[id] {
				t.Fatalf("missing allowed branch %s", id)
			}
		}
	}
	read()
	if _, err := admin.Exec(ctx, "INSERT INTO role_permissions(tenant_id,role_id,permission_id) SELECT $1,$2,id FROM permissions WHERE key='org:read'", tenant, tenantRole); err != nil {
		t.Fatal(err)
	}
	read(branchA)
	if _, err := admin.Exec(ctx, "UPDATE role_grants SET branch_id=NULL WHERE id=$1", grant); err != nil {
		t.Fatal(err)
	}
	read(branchA, branchB)
	scoped := tenantctx.WithScope(ctx, tenantctx.Scope{ActorUserID: user, TenantID: tenant})
	service := orgapp.NewBranchService(reader)
	first, err := service.List(scoped, 1, "")
	if err != nil || len(first.Items) != 1 || first.NextCursor == "" {
		t.Fatalf("first page=%+v err=%v", first, err)
	}
	if _, err := admin.Exec(ctx, "DELETE FROM branches WHERE id=$1", first.Items[0].ID); err != nil {
		t.Fatal(err)
	}
	second, err := service.List(scoped, 1, first.NextCursor)
	if err != nil || len(second.Items) != 1 || second.NextCursor != "" || first.Items[0].ID == second.Items[0].ID {
		t.Fatalf("second page=%+v err=%v", second, err)
	}
	if _, err := admin.Exec(ctx, "UPDATE memberships SET status='revoked' WHERE id=$1", membership); err != nil {
		t.Fatal(err)
	}
	read()
}
