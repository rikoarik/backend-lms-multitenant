//go:build integration

package postgres_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestBranchRetryRecordsFollowMembershipScope(t *testing.T) {
	ctx, tx := testTransaction(t)
	tenantA, tenantB, user, outsider := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, tenant := range []uuid.UUID{tenantA, tenantB} {
		if _, err := tx.Exec(ctx, "INSERT INTO tenants(id,slug,name) VALUES ($1,$2,'Tenant')", tenant, tenant.String()); err != nil {
			t.Fatal(err)
		}
	}
	for _, actor := range []uuid.UUID{user, outsider} {
		if _, err := tx.Exec(ctx, "INSERT INTO users(id,email) VALUES ($1,$2)", actor, actor.String()+"@example.org"); err != nil {
			t.Fatal(err)
		}
	}
	for _, tenant := range []uuid.UUID{tenantA, tenantB} {
		if _, err := tx.Exec(ctx, "INSERT INTO memberships(id,tenant_id,user_id) VALUES ($1,$2,$3)", uuid.New(), tenant, user); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, "INSERT INTO branch_creation_requests(tenant_id,actor_id,key_hash,request_hash) VALUES ($1,$2,$3,$4)", tenant, user, strings.Repeat("a", 64), strings.Repeat("b", 64)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tx.Exec(ctx, "SAVEPOINT outsider"); err != nil {
		t.Fatal(err)
	}
	_, err := tx.Exec(ctx, "INSERT INTO branch_creation_requests(tenant_id,actor_id,key_hash,request_hash) VALUES ($1,$2,$3,$4)", tenantA, outsider, strings.Repeat("a", 64), strings.Repeat("b", 64))
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23503" || pgErr.ConstraintName != "branch_creation_requests_membership_fk" {
		t.Fatalf("outsider record error: %v", err)
	}
	if _, err := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT outsider"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "DELETE FROM memberships WHERE tenant_id=$1 AND user_id=$2", tenantA, user); err != nil {
		t.Fatal(err)
	}
	var aCount, bCount, userCount int
	if err := tx.QueryRow(ctx, "SELECT (SELECT count(*) FROM branch_creation_requests WHERE tenant_id=$1 AND actor_id=$3),(SELECT count(*) FROM branch_creation_requests WHERE tenant_id=$2 AND actor_id=$3),(SELECT count(*) FROM users WHERE id=$3)", tenantA, tenantB, user).Scan(&aCount, &bCount, &userCount); err != nil {
		t.Fatal(err)
	}
	if aCount != 0 || bCount != 1 || userCount != 1 {
		t.Fatalf("records after removal A=%d B=%d user=%d", aCount, bCount, userCount)
	}
}
