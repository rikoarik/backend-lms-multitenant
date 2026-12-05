//go:build integration

package postgres_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestProvisioningRequestRLSScopesActor(t *testing.T) {
	ctx, tx := testTransaction(t)
	actorA, actorB := uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{actorA, actorB} {
		if _, err := tx.Exec(ctx, "INSERT INTO users(id,email) VALUES ($1,$2)", id, id.String()+"@example.org"); err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, "INSERT INTO tenant_provisioning_requests(actor_id,key_hash,request_hash) VALUES ($1,$2,$3)", id, strings.Repeat("a", 64), strings.Repeat("b", 64)); err != nil {
			t.Fatal(err)
		}
	}
	role := pgx.Identifier{"lms_req_" + uuid.NewString()[:8]}.Sanitize()
	if _, err := tx.Exec(ctx, "CREATE ROLE "+role+" NOLOGIN NOSUPERUSER NOBYPASSRLS"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "GRANT SELECT,INSERT,UPDATE ON tenant_provisioning_requests TO "+role); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "SET LOCAL ROLE "+role); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM tenant_provisioning_requests").Scan(&count); err != nil || count != 0 {
		t.Fatalf("without actor count=%d error=%v", count, err)
	}
	if _, err := tx.Exec(ctx, "SELECT set_config('app.actor_id',$1,true)", actorA.String()); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM tenant_provisioning_requests").Scan(&count); err != nil || count != 1 {
		t.Fatalf("actor A count=%d error=%v", count, err)
	}
	if _, err := tx.Exec(ctx, "SAVEPOINT deny_other"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO tenant_provisioning_requests(actor_id,key_hash,request_hash) VALUES ($1,$2,$3)", actorB, strings.Repeat("c", 64), strings.Repeat("b", 64)); err == nil {
		t.Fatal("cross-actor insertion accepted")
	}
	if _, err := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT deny_other"); err != nil {
		t.Fatal(err)
	}
	var canExecute bool
	if err := tx.QueryRow(ctx, "SELECT has_function_privilege(current_user,'public.lock_provisioning_replay(uuid,uuid)','EXECUTE')").Scan(&canExecute); err != nil || canExecute {
		t.Fatalf("replay function granted to public: %v %v", canExecute, err)
	}
}
