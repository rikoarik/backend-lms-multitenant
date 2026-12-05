//go:build integration

package postgres

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	testpostgres "github.com/dexotic/dexotic-lms/internal/testutil/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAuthenticationVersionUpgrade(t *testing.T) {
	dsn := testpostgres.IsolatedDatabaseThrough(t, 39)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	name := "lms_auth_upgrade_" + uuid.NewString()[:8]
	role := pgx.Identifier{name}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE ROLE "+role+" NOSUPERUSER NOBYPASSRLS"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DROP OWNED BY "+role); err != nil {
			t.Error(err)
		}
		if _, err := admin.Exec(context.Background(), "DROP ROLE "+role); err != nil {
			t.Error(err)
		}
	})
	if _, err := admin.Exec(ctx, "GRANT EXECUTE ON FUNCTION public.record_authentication_proof(uuid,text,timestamptz),public.issue_proven_session(uuid,uuid,text,text,text,text,timestamptz,timestamptz) TO "+role); err != nil {
		t.Fatal(err)
	}
	user := uuid.New()
	if _, err := admin.Exec(ctx, "INSERT INTO users(id,email,email_verified) VALUES($1,$2,true)", user, user.String()+"@example.test"); err != nil {
		t.Fatal(err)
	}
	proof := strings.Repeat("a", 64)
	if _, err := admin.Exec(ctx, "INSERT INTO authentication_proofs(proof_hash,user_id,expires_at) VALUES($1,$2,clock_timestamp()+interval '1 hour')", proof, user); err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "db", "migrations", "000040_authentication_version.sql"))
	if err != nil {
		t.Fatal(err)
	}
	// An unexpected SQL dependency must stop the upgrade without partial changes.
	if _, err := admin.Exec(ctx, `CREATE FUNCTION public.test_old_proof_dependency() RETURNS boolean LANGUAGE sql BEGIN ATOMIC RETURN public.record_authentication_proof(NULL::uuid,NULL::text,NULL::timestamptz); END`); err != nil {
		t.Fatal(err)
	}
	tx, err := admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, string(migration)); err == nil {
		tx.Rollback(ctx)
		t.Fatal("dependent function was silently dropped")
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	var hasColumn bool
	if err := admin.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema='public' AND table_name='users' AND column_name='authentication_version')").Scan(&hasColumn); err != nil || hasColumn {
		t.Fatal("failed migration left partial schema")
	}
	if _, err := admin.Exec(ctx, "DROP FUNCTION public.test_old_proof_dependency()"); err != nil {
		t.Fatal(err)
	}
	tx, err = admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, string(migration)); err != nil {
		tx.Rollback(ctx)
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var oldGone, proofConsumed, sessionGrant, newGrant bool
	err = admin.QueryRow(ctx, `SELECT to_regprocedure('public.record_authentication_proof(uuid,text,timestamptz)') IS NULL,
      (SELECT consumed_at IS NOT NULL FROM authentication_proofs WHERE proof_hash=$2),
      has_function_privilege($1,'public.issue_proven_session(uuid,uuid,text,text,text,text,timestamptz,timestamptz)','EXECUTE'),
      has_function_privilege($1,'public.record_authentication_proof(uuid,bigint,text,timestamptz)','EXECUTE')`, name, proof).Scan(&oldGone, &proofConsumed, &sessionGrant, &newGrant)
	if err != nil || !oldGone || !proofConsumed || !sessionGrant || newGrant {
		t.Fatalf("unsafe upgrade state: %v %v %v %v %v", oldGone, proofConsumed, sessionGrant, newGrant, err)
	}
}
