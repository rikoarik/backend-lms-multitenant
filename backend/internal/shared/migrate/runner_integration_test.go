//go:build integration

package migrate_test

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/dexotic/dexotic-lms/backend/db/migrations"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/migrate"
	"github.com/jackc/pgx/v5"
)

func database(t *testing.T) (*pgx.Conn, context.Context) {
	t.Helper()
	dsn := os.Getenv("BE00_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("BE00_TEST_DATABASE_URL must identify an explicitly disposable empty BE00 test database")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close(context.Background()) })
	var name string
	if err = conn.QueryRow(ctx, "select current_database()").Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "dexotic_be00_20261208_audit_test" || os.Getenv("BE00_ALLOW_SCHEMA_RESET") != name {
		t.Fatal("refusing schema reset without exact disposable database confirmation")
	}
	var dataDir string
	var local bool
	if err = conn.QueryRow(ctx, `SELECT current_setting('data_directory'), inet_server_addr() IS NULL`).Scan(&dataDir, &local); err != nil {
		t.Fatal(err)
	}
	if !local || dataDir != "/Users/macbookm2/Library/Application Support/Postgres/var-18" {
		t.Fatal("refusing reset on an unexpected PostgreSQL instance")
	}
	// Each test uses only schemas it creates, but the runner requires a pristine public schema.
	_, err = conn.Exec(ctx, `
		DROP SCHEMA IF EXISTS dexotic_migration_private CASCADE;
		DROP SCHEMA public CASCADE;
		CREATE SCHEMA public;
		REVOKE CREATE ON SCHEMA public FROM PUBLIC;
		DO $$
		BEGIN
			IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'dexotic_app') THEN
				EXECUTE 'ALTER DEFAULT PRIVILEGES REVOKE ALL ON TABLES FROM dexotic_app';
				EXECUTE 'ALTER DEFAULT PRIVILEGES REVOKE ALL ON SEQUENCES FROM dexotic_app';
			END IF;
		END
		$$
	`)
	if err != nil {
		t.Fatal(err)
	}
	return conn, ctx
}

func manifest(t *testing.T, sql ...string) []migrate.Migration {
	t.Helper()
	fs := fstest.MapFS{}
	for i, body := range sql {
		fs[fmt.Sprintf("%06d_test.sql", i+1)] = &fstest.MapFile{Data: []byte(body)}
	}
	m, err := migrate.Load(fs)
	if err != nil {
		t.Fatal(err)
	}
	return m
}
func scalar(t *testing.T, c *pgx.Conn, ctx context.Context, q string) int {
	t.Helper()
	var n int
	if e := c.QueryRow(ctx, q).Scan(&n); e != nil {
		t.Fatal(e)
	}
	return n
}

// TestCheckedInPrefix verifies that unsupported checked-in SQL is rejected before writes.
// This does not resolve or validate the colliding later migrations.
func TestCheckedInPrefix(t *testing.T) {
	c, ctx := database(t)
	entries, err := fs.ReadDir(migrations.Files, ".")
	if err != nil {
		t.Fatal(err)
	}
	files := fstest.MapFS{}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".sql") || e.Name()[:6] > "000019" {
			continue
		}
		b, err := fs.ReadFile(migrations.Files, e.Name())
		if err != nil {
			t.Fatal(err)
		}
		files[e.Name()] = &fstest.MapFile{Data: b}
	}
	_, err = migrate.Load(files)
	if err == nil {
		t.Fatal("expected conservative parser to reject the checked-in executable SQL")
	}
	t.Logf("checked-in prefix blocked: %v", err)
	if n := scalar(t, c, ctx, `SELECT count(*) FROM pg_namespace WHERE nspname='dexotic_migration_private'`); n != 0 {
		t.Fatal("preflight created ledger")
	}
}

func TestRunnerFreshUpgradeAndTamper(t *testing.T) {
	c, ctx := database(t)
	a := `BEGIN; CREATE TABLE example (id integer PRIMARY KEY, label text); INSERT INTO example VALUES (1,'preserved'); COMMIT;`
	b := `BEGIN; ALTER TABLE example ADD COLUMN active boolean NOT NULL DEFAULT true; COMMIT;`
	first := manifest(t, a)
	if e := migrate.Run(ctx, c, first, "fresh"); e != nil {
		t.Fatal(e)
	}
	next := manifest(t, a, b)
	if e := migrate.Run(ctx, c, next, "upgrade"); e != nil {
		t.Fatal(e)
	}
	if e := migrate.Run(ctx, c, next, "rerun"); e != nil {
		t.Fatal(e)
	}
	if n := scalar(t, c, ctx, `SELECT count(*) FROM example WHERE id=1 AND label='preserved' AND active`); n != 1 {
		t.Fatalf("data lost: %d", n)
	}
	if n := scalar(t, c, ctx, `SELECT count(*) FROM dexotic_migration_private.schema_migrations`); n != 2 {
		t.Fatalf("ledger rows: %d", n)
	}
	changed := manifest(t, strings.Replace(a, "preserved", "different", 1), b, `CREATE TABLE should_not_exist(id int);`)
	if e := migrate.Run(ctx, c, changed, "tamper"); e == nil {
		t.Fatal("checksum drift accepted")
	}
	if n := scalar(t, c, ctx, `SELECT count(*) FROM pg_class WHERE oid=to_regclass('public.should_not_exist')`); n != 0 {
		t.Fatal("pending migration ran despite checksum drift")
	}
}

func TestRunnerAtomicFailureAndRecovery(t *testing.T) {
	c, ctx := database(t)
	failed := manifest(t, `BEGIN; CREATE TABLE atomic_first(id int); COMMIT;`, `BEGIN; CREATE TABLE atomic_second(id int); SELECT 1/0; COMMIT;`)
	if e := migrate.Run(ctx, c, failed, "fail"); e == nil {
		t.Fatal("expected failure")
	}
	if n := scalar(t, c, ctx, `SELECT count(*) FROM pg_class WHERE oid IN (to_regclass('public.atomic_first'),to_regclass('public.atomic_second'),to_regclass('dexotic_migration_private.schema_migrations'))`); n != 0 {
		t.Fatal("failed batch leaked changes")
	}
	good := manifest(t, `BEGIN; CREATE TABLE atomic_first(id int); COMMIT;`, `BEGIN; CREATE TABLE atomic_second(id int); COMMIT;`)
	if e := migrate.Run(ctx, c, good, "recovery"); e != nil {
		t.Fatal(e)
	}
	if n := scalar(t, c, ctx, `SELECT count(*) FROM dexotic_migration_private.schema_migrations`); n != 2 {
		t.Fatalf("ledger rows: %d", n)
	}
}

func TestRunnerResetsReplicaSessionRoleBetweenMigrations(t *testing.T) {
	c, ctx := database(t)
	baselineSQL := `CREATE TABLE replica_role_probe (id integer PRIMARY KEY);`
	baseline := manifest(t, baselineSQL)
	if err := migrate.Run(ctx, c, baseline, "replica-role-baseline"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Exec(ctx, `
		CREATE TABLE replica_role_audit (id integer NOT NULL);
		CREATE FUNCTION public.be00_disable_triggers() RETURNS text LANGUAGE sql
		AS 'SELECT set_config(''session_replication_role'', ''replica'', false)';
		CREATE FUNCTION public.be00_audit_replica_role() RETURNS trigger LANGUAGE plpgsql
		AS 'BEGIN INSERT INTO replica_role_audit VALUES (NEW.id); RETURN NEW; END';
		CREATE TRIGGER replica_role_audit_trigger AFTER INSERT ON replica_role_probe
		FOR EACH ROW EXECUTE FUNCTION public.be00_audit_replica_role()
	`); err != nil {
		t.Fatal(err)
	}
	pending := manifest(t,
		baselineSQL,
		`SELECT public.be00_disable_triggers();`,
		`INSERT INTO replica_role_probe VALUES (7);`,
	)
	if err := migrate.Run(ctx, c, pending, "replica-role-reset"); err != nil {
		t.Fatal(err)
	}
	if n := scalar(t, c, ctx, `SELECT count(*) FROM replica_role_audit WHERE id=7`); n != 1 {
		t.Fatal("migration retained session_replication_role=replica; trigger did not fire")
	}
	var role string
	if err := c.QueryRow(ctx, `SELECT current_setting('session_replication_role')`).Scan(&role); err != nil {
		t.Fatal(err)
	}
	if role != "origin" {
		t.Fatalf("session_replication_role leaked after Run: got %q, want origin", role)
	}
	failing := manifest(t, baselineSQL, `SELECT public.be00_disable_triggers(); SELECT 1/0;`)
	if err := migrate.Run(ctx, c, failing, "replica-role-reset-failure"); err == nil {
		t.Fatal("expected migration failure after changing session_replication_role")
	}
	if err := c.QueryRow(ctx, `SELECT current_setting('session_replication_role')`).Scan(&role); err != nil {
		t.Fatal(err)
	}
	if role != "origin" {
		t.Fatalf("session_replication_role leaked after failed Run: got %q, want origin", role)
	}
}

func TestRunnerRejectsReplicaSessionRole(t *testing.T) {
	c, ctx := database(t)
	if _, err := c.Exec(ctx, `SET session_replication_role = replica`); err != nil {
		t.Skipf("test role cannot set session_replication_role: %v", err)
	}
	m := manifest(t, `CREATE TABLE should_not_run_with_replica_role (id integer PRIMARY KEY);`)
	if err := migrate.Run(ctx, c, m, "replica-session-role"); err == nil || !strings.Contains(err.Error(), "session_replication_role") {
		t.Fatalf("expected fail-closed session_replication_role refusal, got %v", err)
	}
	if n := scalar(t, c, ctx, `SELECT count(*) FROM pg_class WHERE oid=to_regclass('public.should_not_run_with_replica_role')`); n != 0 {
		t.Fatal("migration ran with session_replication_role=replica")
	}
	var restoredRole string
	if err := c.QueryRow(ctx, `SELECT current_setting('session_replication_role')`).Scan(&restoredRole); err != nil {
		t.Fatal(err)
	}
	if restoredRole != "replica" {
		t.Fatalf("session_replication_role leaked across refusal: got %q, want replica", restoredRole)
	}
	if _, err := c.Exec(ctx, `SET session_replication_role = origin`); err != nil {
		t.Fatal(err)
	}
}

func TestRunnerRejectsUnloggedMigrationLedger(t *testing.T) {
	c, ctx := database(t)
	baseline := manifest(t, `CREATE TABLE unlogged_ledger_baseline (id integer PRIMARY KEY);`)
	if err := migrate.Run(ctx, c, baseline, "unlogged-ledger-baseline"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Exec(ctx, `ALTER TABLE dexotic_migration_private.schema_migrations SET UNLOGGED`); err != nil {
		t.Fatal(err)
	}
	pending := manifest(t,
		`CREATE TABLE unlogged_ledger_baseline (id integer PRIMARY KEY);`,
		`CREATE TABLE should_not_run_with_unlogged_ledger (id integer PRIMARY KEY);`,
	)
	if err := migrate.Run(ctx, c, pending, "unlogged-ledger-pending"); err == nil || !strings.Contains(err.Error(), "ledger") {
		t.Fatalf("expected fail-closed unlogged ledger refusal, got %v", err)
	}
	if n := scalar(t, c, ctx, `SELECT count(*) FROM pg_class WHERE oid=to_regclass('public.should_not_run_with_unlogged_ledger')`); n != 0 {
		t.Fatal("migration ran with an unlogged migration ledger")
	}
}

func TestRunnerRejectsLedgerInheritance(t *testing.T) {
	c, ctx := database(t)
	baseline := manifest(t, `CREATE TABLE ledger_inheritance_baseline (id integer PRIMARY KEY);`)
	if err := migrate.Run(ctx, c, baseline, "ledger-inheritance-baseline"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Exec(ctx, `CREATE TABLE dexotic_migration_private.forged_migrations (LIKE dexotic_migration_private.schema_migrations INCLUDING DEFAULTS) INHERITS (dexotic_migration_private.schema_migrations)`); err != nil {
		t.Fatal(err)
	}
	pending := manifest(t,
		`CREATE TABLE ledger_inheritance_baseline (id integer PRIMARY KEY);`,
		`CREATE TABLE should_not_be_skipped_by_forged_ledger (id integer PRIMARY KEY);`,
	)
	if _, err := c.Exec(ctx, `INSERT INTO dexotic_migration_private.forged_migrations (version,name,sha256,duration_ms,run_id) VALUES ($1,$2,$3,0,'forged')`, pending[1].Version, pending[1].Name, fmt.Sprintf("%x", pending[1].Hash)); err != nil {
		t.Fatal(err)
	}
	if err := migrate.Run(ctx, c, pending, "ledger-inheritance-pending"); err == nil || !strings.Contains(err.Error(), "ledger") {
		t.Fatalf("expected fail-closed ledger inheritance rejection, got %v", err)
	}
	if n := scalar(t, c, ctx, `SELECT count(*) FROM pg_class WHERE oid=to_regclass('public.should_not_be_skipped_by_forged_ledger')`); n != 0 {
		t.Fatal("migration was skipped based on an inherited forged ledger row")
	}
}

func TestRunnerRejectsLedgerRewriteRule(t *testing.T) {
	c, ctx := database(t)
	first := manifest(t, `CREATE TABLE ledger_rule_baseline (id integer PRIMARY KEY);`)
	if err := migrate.Run(ctx, c, first, "ledger-rule-baseline"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Exec(ctx, `CREATE RULE suppress_migration_ledger_writes AS ON INSERT TO dexotic_migration_private.schema_migrations DO INSTEAD NOTHING`); err != nil {
		t.Fatal(err)
	}
	manifestWithPending := manifest(t,
		`CREATE TABLE ledger_rule_baseline (id integer PRIMARY KEY);`,
		`CREATE TABLE should_not_run_with_untrusted_ledger (id integer PRIMARY KEY);`,
	)
	if err := migrate.Run(ctx, c, manifestWithPending, "ledger-rule-pending"); err == nil || !strings.Contains(err.Error(), "ledger") {
		t.Fatalf("expected fail-closed ledger rewrite-rule rejection, got %v", err)
	}
	if n := scalar(t, c, ctx, `SELECT count(*) FROM pg_class WHERE oid=to_regclass('public.should_not_run_with_untrusted_ledger')`); n != 0 {
		t.Fatal("migration ran despite untrusted ledger rewrite rule")
	}
	if n := scalar(t, c, ctx, `SELECT count(*) FROM dexotic_migration_private.schema_migrations`); n != 1 {
		t.Fatalf("ledger rows = %d, want unchanged baseline row", n)
	}
}

func TestRunnerRejectsUntrustedPublicCreateGrant(t *testing.T) {
	c, ctx := database(t)
	if _, err := c.Exec(ctx, `GRANT CREATE ON SCHEMA public TO PUBLIC`); err != nil {
		t.Fatal(err)
	}
	m := manifest(t, `CREATE TABLE should_not_run (id integer PRIMARY KEY);`)
	if err := migrate.Run(ctx, c, m, "unsafe-public-acl"); err == nil || !strings.Contains(err.Error(), "public schema has untrusted CREATE grants") {
		t.Fatalf("expected fail-closed public schema ACL rejection, got %v", err)
	}
	if n := scalar(t, c, ctx, `SELECT count(*) FROM pg_class WHERE oid=to_regclass('public.should_not_run')`); n != 0 {
		t.Fatal("migration ran despite untrusted public CREATE grant")
	}
}

func TestRunnerRejectsPublicOwnerRoleMembership(t *testing.T) {
	c, ctx := database(t)
	var currentUser string
	if err := c.QueryRow(ctx, `SELECT current_user`).Scan(&currentUser); err != nil {
		t.Fatal(err)
	}
	role := fmt.Sprintf("be00_acl_owner_%d", os.Getpid())
	member := fmt.Sprintf("be00_acl_member_%d", os.Getpid())
	quotedRole := pgx.Identifier{role}.Sanitize()
	quotedMember := pgx.Identifier{member}.Sanitize()
	quotedUser := pgx.Identifier{currentUser}.Sanitize()
	if _, err := c.Exec(ctx, `CREATE ROLE `+quotedRole+` NOLOGIN`); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Exec(ctx, `CREATE ROLE `+quotedMember+` NOLOGIN`); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = c.Exec(context.Background(), `ALTER SCHEMA public OWNER TO `+quotedUser)
		_, _ = c.Exec(context.Background(), `REVOKE `+quotedRole+` FROM `+quotedUser)
		_, _ = c.Exec(context.Background(), `REVOKE `+quotedRole+` FROM `+quotedMember)
		_, _ = c.Exec(context.Background(), `DROP ROLE `+quotedMember)
		_, _ = c.Exec(context.Background(), `DROP ROLE `+quotedRole)
	}()
	if _, err := c.Exec(ctx, `GRANT `+quotedRole+` TO `+quotedUser); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Exec(ctx, `GRANT `+quotedRole+` TO `+quotedMember); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Exec(ctx, `ALTER SCHEMA public OWNER TO `+quotedRole); err != nil {
		t.Fatal(err)
	}
	m := manifest(t, `CREATE TABLE owner_membership_should_not_run (id integer PRIMARY KEY);`)
	if err := migrate.Run(ctx, c, m, "unsafe-public-owner-membership"); err == nil || !strings.Contains(err.Error(), "owner-role memberships") {
		t.Fatalf("expected fail-closed public owner membership rejection, got %v", err)
	}
	if n := scalar(t, c, ctx, `SELECT count(*) FROM pg_class WHERE oid=to_regclass('public.owner_membership_should_not_run')`); n != 0 {
		t.Fatal("migration ran despite untrusted owner-role membership")
	}
}

func TestRunnerResetsAndRestoresSearchPath(t *testing.T) {
	c, ctx := database(t)
	baselineSQL := `CREATE TABLE runner_baseline (id integer PRIMARY KEY);`
	baseline := manifest(t, baselineSQL)
	if err := migrate.Run(ctx, c, baseline, "search-path-baseline"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Exec(ctx, `CREATE FUNCTION public.be00_set_search_path() RETURNS text LANGUAGE sql AS 'SELECT set_config(''search_path'', ''pg_temp'', false) || set_config(''standard_conforming_strings'', ''off'', false)'`); err != nil {
		t.Fatal(err)
	}
	var originalSearchPath, originalStringMode string
	if err := c.QueryRow(ctx, `SELECT current_setting('search_path'), current_setting('standard_conforming_strings')`).Scan(&originalSearchPath, &originalStringMode); err != nil {
		t.Fatal(err)
	}

	m := manifest(t,
		baselineSQL,
		`SELECT public.be00_set_search_path();`,
		`CREATE TABLE search_path_reset_probe (id integer PRIMARY KEY);`,
	)
	if err := migrate.Run(ctx, c, m, "search-path-reset"); err != nil {
		t.Fatal(err)
	}
	if n := scalar(t, c, ctx, `SELECT count(*) FROM pg_class WHERE oid=to_regclass('public.search_path_reset_probe')`); n != 1 {
		t.Fatal("runner did not restore the migration search_path before the next migration")
	}
	var restoredSearchPath, restoredStringMode string
	if err := c.QueryRow(ctx, `SELECT current_setting('search_path'), current_setting('standard_conforming_strings')`).Scan(&restoredSearchPath, &restoredStringMode); err != nil {
		t.Fatal(err)
	}
	if restoredSearchPath != originalSearchPath {
		t.Fatalf("session search_path leaked across Run: got %q, want %q", restoredSearchPath, originalSearchPath)
	}
	if restoredStringMode != originalStringMode {
		t.Fatalf("session standard_conforming_strings leaked across Run: got %q, want %q", restoredStringMode, originalStringMode)
	}

	failed := manifest(t,
		baselineSQL,
		`SELECT public.be00_set_search_path();`,
		`SELECT 1/0;`,
	)
	if err := migrate.Run(ctx, c, failed, "search-path-reset-failure"); err == nil {
		t.Fatal("expected migration failure")
	}
	if err := c.QueryRow(ctx, `SELECT current_setting('search_path'), current_setting('standard_conforming_strings')`).Scan(&restoredSearchPath, &restoredStringMode); err != nil {
		t.Fatal(err)
	}
	if restoredSearchPath != originalSearchPath || restoredStringMode != originalStringMode {
		t.Fatalf("session SQL settings leaked after failed Run: got (%q, %q), want (%q, %q)", restoredSearchPath, restoredStringMode, originalSearchPath, originalStringMode)
	}
}

func TestRunnerRollbackDoesNotUndoSequenceSideEffects(t *testing.T) {
	c, ctx := database(t)
	createSequence := `CREATE SEQUENCE existing_side_effect_seq START 1;`
	setup := manifest(t, createSequence)
	if err := migrate.Run(ctx, c, setup, "sequence-setup"); err != nil {
		t.Fatal(err)
	}

	attempt := manifest(t, createSequence, `SELECT nextval('existing_side_effect_seq');`, `SELECT 1/0;`)
	if err := migrate.Run(ctx, c, attempt, "sequence-side-effect"); err == nil {
		t.Fatal("expected later statement failure")
	} else {
		t.Logf("runner error after sequence attempt: %v", err)
	}

	var lastValue int64
	var isCalled bool
	if err := c.QueryRow(ctx, `SELECT last_value, is_called FROM existing_side_effect_seq`).Scan(&lastValue, &isCalled); err != nil {
		t.Fatal(err)
	}
	if lastValue != 1 || !isCalled {
		t.Fatalf("expected nextval side effect to survive transaction rollback; last_value=%d is_called=%t", lastValue, isCalled)
	}
}

func TestRunnerRefusesUntrackedAndLegacy(t *testing.T) {
	c, ctx := database(t)
	m := manifest(t, `CREATE TABLE must_not_exist(id int);`)
	if _, e := c.Exec(ctx, `CREATE TABLE existing_business_data(id int)`); e != nil {
		t.Fatal(e)
	}
	if e := migrate.Run(ctx, c, m, "untracked"); e == nil {
		t.Fatal("untracked schema accepted")
	}
	if n := scalar(t, c, ctx, `SELECT count(*) FROM pg_class WHERE oid=to_regclass('public.must_not_exist')`); n != 0 {
		t.Fatal("migration ran on untracked schema")
	}
}

func TestRunnerConcurrentRunsSerialize(t *testing.T) {
	c, ctx := database(t)
	firstConn, err := pgx.Connect(ctx, os.Getenv("BE00_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer firstConn.Close(ctx)
	secondConn, err := pgx.Connect(ctx, os.Getenv("BE00_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer secondConn.Close(ctx)

	m := manifest(t, `SELECT pg_catalog.pg_sleep(0.2); CREATE TABLE concurrent_runner_probe (id integer PRIMARY KEY);`)
	start := make(chan struct{})
	errs := make(chan error, 2)
	for i, conn := range []*pgx.Conn{firstConn, secondConn} {
		go func(conn *pgx.Conn, runID string) {
			<-start
			errs <- migrate.Run(ctx, conn, m, runID)
		}(conn, fmt.Sprintf("concurrent-%d", i))
	}
	close(start)
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	if n := scalar(t, c, ctx, `SELECT count(*) FROM dexotic_migration_private.schema_migrations WHERE version=1`); n != 1 {
		t.Fatalf("concurrent runs produced %d ledger rows, want 1", n)
	}
	if n := scalar(t, c, ctx, `SELECT count(*) FROM pg_class WHERE oid=to_regclass('public.concurrent_runner_probe')`); n != 1 {
		t.Fatalf("concurrent migration object count = %d, want 1", n)
	}
}

func TestRunnerLockCancellation(t *testing.T) {
	c, ctx := database(t)
	tx, e := c.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(738291025,17041)`); e != nil {
		t.Fatal(e)
	}
	other, e := pgx.Connect(ctx, os.Getenv("BE00_TEST_DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	defer other.Close(ctx)
	timed, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
	defer cancel()
	if e = migrate.Run(timed, other, manifest(t, `CREATE TABLE locked_out(id int);`), "lock"); e == nil {
		t.Fatal("lock did not block")
	}
	if n := scalar(t, c, ctx, `SELECT count(*) FROM pg_class WHERE oid=to_regclass('public.locked_out')`); n != 0 {
		t.Fatal("ran without lock")
	}
}
