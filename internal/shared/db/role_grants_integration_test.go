//go:build integration

package db

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestRoleGrantsEnforceTenantBoundaries(t *testing.T) {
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
	members := []uuid.UUID{uuid.New(), uuid.New()}
	roles := []uuid.UUID{uuid.New(), uuid.New()}
	branches := []uuid.UUID{uuid.New(), uuid.New()}
	user := uuid.New()
	if _, err := tx.Exec(ctx, "INSERT INTO users(id,email) VALUES ($1,$2)", user, user.String()+"@example.org"); err != nil {
		t.Fatal(err)
	}
	for i, id := range tenants {
		for _, stmt := range []struct {
			query string
			args  []any
		}{
			{"INSERT INTO tenants(id,slug,name) VALUES ($1,$2,'Test')", []any{id, id.String()}},
			{"INSERT INTO memberships(id,tenant_id,user_id) VALUES ($1,$2,$3)", []any{members[i], id, user}},
			{"INSERT INTO roles(id,tenant_id,key,name) VALUES ($1,$2,'member','Member')", []any{roles[i], id}},
			{"INSERT INTO branches(id,tenant_id,code,name) VALUES ($1,$2,'main','Main')", []any{branches[i], id}},
		} {
			if _, err := tx.Exec(ctx, stmt.query, stmt.args...); err != nil {
				t.Fatal(err)
			}
		}
	}
	insert := "INSERT INTO role_grants(id,tenant_id,membership_id,role_id,branch_id) VALUES ($1,$2,$3,$4,$5)"
	for _, tc := range []struct {
		name                 string
		member, role, branch uuid.UUID
	}{
		{"membership", members[1], roles[0], branches[0]},
		{"role", members[0], roles[1], branches[0]},
		{"branch", members[0], roles[0], branches[1]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			savepoint, err := tx.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer savepoint.Rollback(ctx)
			if _, err := savepoint.Exec(ctx, insert, uuid.New(), tenants[0], tc.member, tc.role, tc.branch); err == nil {
				t.Fatal("cross-tenant role grant was accepted")
			}
		})
	}
	if _, err := tx.Exec(ctx, insert, uuid.New(), tenants[0], members[0], roles[0], branches[0]); err != nil {
		t.Fatal(err)
	}
	savepoint, err := tx.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := savepoint.Exec(ctx, "DELETE FROM branches WHERE id=$1", branches[0]); err == nil {
		t.Fatal("branch deletion would remove the scope of an existing grant")
	}
	if err := savepoint.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
}
