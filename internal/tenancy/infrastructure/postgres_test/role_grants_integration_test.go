//go:build integration

package postgres_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestRoleGrantUniquenessForTenantAndBranches(t *testing.T) {
	ctx, tx := testTransaction(t)
	tenant, user, member, role, branchA, branchB := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	if _, err := tx.Exec(ctx, "INSERT INTO tenants(id,slug,name) VALUES ($1,$2,'Tenant')", tenant, tenant.String()); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO users(id,email) VALUES ($1,$2)", user, user.String()+"@example.org"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO memberships(id,tenant_id,user_id) VALUES ($1,$2,$3)", member, tenant, user); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO roles(id,tenant_id,key,name) VALUES ($1,$2,'test','Test')", role, tenant); err != nil {
		t.Fatal(err)
	}
	for _, branch := range []uuid.UUID{branchA, branchB} {
		if _, err := tx.Exec(ctx, "INSERT INTO branches(id,tenant_id,code,name) VALUES ($1,$2,$3,'Branch')", branch, tenant, branch.String()); err != nil {
			t.Fatal(err)
		}
	}
	insert := func(branch any) error {
		_, err := tx.Exec(ctx, "INSERT INTO role_grants(id,tenant_id,membership_id,role_id,branch_id) VALUES ($1,$2,$3,$4,$5)", uuid.New(), tenant, member, role, branch)
		return err
	}
	for _, branch := range []any{nil, branchA, branchB} {
		if err := insert(branch); err != nil {
			t.Fatalf("distinct scope rejected: %v", err)
		}
	}
	for _, tc := range []struct {
		branch     any
		constraint string
	}{
		{nil, "role_grants_global_unique"},
		{branchA, "role_grants_tenant_id_membership_id_role_id_branch_id_key"},
	} {
		if _, err := tx.Exec(ctx, "SAVEPOINT duplicate_grant"); err != nil {
			t.Fatal(err)
		}
		err := insert(tc.branch)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23505" || pgErr.ConstraintName != tc.constraint {
			t.Fatalf("duplicate constraint=%q: %v", tc.constraint, err)
		}
		if _, err := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT duplicate_grant"); err != nil {
			t.Fatal(err)
		}
	}
}
