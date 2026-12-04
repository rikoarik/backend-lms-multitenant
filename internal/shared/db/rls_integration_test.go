//go:build integration

package db

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Tests require an isolated migrated database and a role allowed to create roles.
func TestRLSWithoutApplicationPoliciesDeniesAccess(t *testing.T) {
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
	// Transactional DDL ensures the test role, grants and fixtures are removed.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	role := "lms_test_" + uuid.New().String()[:8]
	ident := pgx.Identifier{role}.Sanitize()
	if _, err := tx.Exec(ctx, "CREATE ROLE "+ident+" NOLOGIN NOSUPERUSER NOBYPASSRLS"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "GRANT SELECT, INSERT ON tenants TO "+ident); err != nil {
		t.Fatal(err)
	}
	first, second := uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{first, second} {
		if _, err := tx.Exec(ctx, "INSERT INTO tenants(id,slug,name) VALUES ($1,$2,'RLS test')", id, id.String()); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+ident); err != nil {
		t.Fatal(err)
	}
	for _, tenant := range []string{"", first.String(), second.String()} {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id',$1,true)", tenant); err != nil {
			t.Fatal(err)
		}
		var count int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM tenants").Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("tenant scope %q saw %d rows under deny policy", tenant, count)
		}
	}
	if _, err := tx.Exec(ctx, "INSERT INTO tenants(id,slug,name) VALUES ($1,$2,'RLS denied')", uuid.New(), uuid.NewString()); err == nil {
		t.Fatal("non-owner inserted tenant despite deny policy")
	}
}

func TestOrganizationRLSScope(t *testing.T) {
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
	role := pgx.Identifier{"lms_test_" + uuid.NewString()[:8]}.Sanitize()
	if _, err := tx.Exec(ctx, "CREATE ROLE "+role+" NOLOGIN NOSUPERUSER NOBYPASSRLS"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "GRANT SELECT, INSERT, UPDATE, DELETE ON branches TO "+role); err != nil {
		t.Fatal(err)
	}
	ids := []uuid.UUID{uuid.New(), uuid.New()}
	branches := []uuid.UUID{uuid.New(), uuid.New()}
	for i, id := range ids {
		if _, err := tx.Exec(ctx, "INSERT INTO tenants(id,slug,name) VALUES ($1,$2,'Test')", id, id.String()); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, "INSERT INTO branches(id,tenant_id,code,name) VALUES ($1,$2,'main','Main')", branches[i], id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+role); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		scope string
		count int
	}{
		{"", 0}, {"invalid", 0}, {ids[0].String(), 1}, {ids[1].String(), 1},
	} {
		if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id',$1,true)", tc.scope); err != nil {
			t.Fatal(err)
		}
		var count int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM branches").Scan(&count); err != nil || count != tc.count {
			t.Fatalf("scope %q: count=%d err=%v", tc.scope, count, err)
		}
	}
	if _, err := tx.Exec(ctx, "SELECT set_config('app.tenant_id',$1,true)", ids[0].String()); err != nil {
		t.Fatal(err)
	}
	tag, err := tx.Exec(ctx, "UPDATE branches SET name='wrong' WHERE id=$1", branches[1])
	if err != nil || tag.RowsAffected() != 0 {
		t.Fatalf("cross-tenant update: %v, %v", tag, err)
	}
	savepoint, err := tx.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := savepoint.Exec(ctx, "INSERT INTO branches(id,tenant_id,code,name) VALUES ($1,$2,'bad','Bad')", uuid.New(), ids[1]); err == nil {
		t.Fatal("cross-tenant insert succeeded")
	}
	if err := savepoint.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
}
