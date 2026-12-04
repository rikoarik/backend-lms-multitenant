//go:build integration

package db

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestGroupMembershipTenantScope(t *testing.T) {
	dsn := os.Getenv("LMS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("LMS_TEST_DATABASE_URL is required")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	tenantA, tenantB, branch, group, user := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, tenant := range []uuid.UUID{tenantA, tenantB} {
		if _, err := tx.Exec(ctx, "INSERT INTO tenants(id,slug,name) VALUES ($1,$2,'Test')", tenant, tenant.String()); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec(ctx, "INSERT INTO users(id,email) VALUES ($1,$2)", user, user.String()+"@example.org"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO branches(id,tenant_id,code,name) VALUES ($1,$2,'main','Main')", branch, tenantA); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO groups(id,tenant_id,branch_id,name) VALUES ($1,$2,$3,'Group')", group, tenantA, branch); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO memberships(id,tenant_id,user_id) VALUES ($1,$2,$3)", uuid.New(), tenantB, user); err != nil {
		t.Fatal(err)
	}
	for _, suppliedTenant := range []uuid.UUID{tenantA, tenantB} {
		savepoint, err := tx.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := savepoint.Exec(ctx, "INSERT INTO group_members(tenant_id,group_id,user_id) VALUES ($1,$2,$3)", suppliedTenant, group, user); err == nil {
			t.Fatal("user without matching tenant membership was accepted")
		}
		if err := savepoint.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec(ctx, "INSERT INTO memberships(id,tenant_id,user_id) VALUES ($1,$2,$3)", uuid.New(), tenantA, user); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO group_members(tenant_id,group_id,user_id) VALUES ($1,$2,$3)", tenantA, group, user); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "DELETE FROM memberships WHERE tenant_id=$1 AND user_id=$2", tenantA, user); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM group_members WHERE group_id=$1 AND user_id=$2", group, user).Scan(&count); err != nil || count != 0 {
		t.Fatalf("group membership after tenant membership removal: count=%d error=%v", count, err)
	}
}
