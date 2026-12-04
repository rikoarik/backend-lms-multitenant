//go:build integration

package db

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestOrganizationReferencesStayWithinTenantAndBranch(t *testing.T) {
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
	tenants := []uuid.UUID{uuid.New(), uuid.New()}
	branches := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	departments := []uuid.UUID{uuid.New(), uuid.New()}
	for _, tenant := range tenants {
		if _, err := tx.Exec(ctx, "INSERT INTO tenants(id,slug,name) VALUES ($1,$2,'Test')", tenant, tenant.String()); err != nil {
			t.Fatal(err)
		}
	}
	for i, branch := range branches {
		tenant := tenants[0]
		if i == 2 {
			tenant = tenants[1]
		}
		if _, err := tx.Exec(ctx, "INSERT INTO branches(id,tenant_id,code,name) VALUES ($1,$2,$3,'Branch')", branch, tenant, branch.String()); err != nil {
			t.Fatal(err)
		}
	}
	for i, dept := range departments {
		if _, err := tx.Exec(ctx, "INSERT INTO departments(id,tenant_id,branch_id,name) VALUES ($1,$2,$3,$4)", dept, tenants[0], branches[i], dept.String()); err != nil {
			t.Fatal(err)
		}
	}
	tests := []struct {
		name, query string
		args        []any
	}{
		{"department other tenant branch", "INSERT INTO departments(id,tenant_id,branch_id,name) VALUES ($1,$2,$3,'Bad')", []any{uuid.New(), tenants[0], branches[2]}},
		{"group other tenant branch", "INSERT INTO groups(id,tenant_id,branch_id,name) VALUES ($1,$2,$3,'Bad')", []any{uuid.New(), tenants[0], branches[2]}},
		{"group other branch department", "INSERT INTO groups(id,tenant_id,branch_id,department_id,name) VALUES ($1,$2,$3,$4,'Bad')", []any{uuid.New(), tenants[0], branches[0], departments[1]}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			savepoint, err := tx.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer savepoint.Rollback(ctx)
			if _, err := savepoint.Exec(ctx, tc.query, tc.args...); err == nil {
				t.Fatal("cross-scope reference accepted")
			}
		})
	}
	group := uuid.New()
	if _, err := tx.Exec(ctx, "INSERT INTO groups(id,tenant_id,branch_id,department_id,name) VALUES ($1,$2,$3,$4,'Good')", group, tenants[0], branches[0], departments[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "DELETE FROM departments WHERE id=$1", departments[0]); err != nil {
		t.Fatal(err)
	}
	var isNull bool
	if err := tx.QueryRow(ctx, "SELECT department_id IS NULL FROM groups WHERE id=$1", group).Scan(&isNull); err != nil || !isNull {
		t.Fatalf("department null=%v err=%v", isNull, err)
	}
}
