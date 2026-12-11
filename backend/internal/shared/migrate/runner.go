package migrate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Run serializes migration jobs and applies pending migrations together with their ledger entries.
// The caller owns conn. Migrations should be obtained from Load, not constructed manually.
func Run(ctx context.Context, conn *pgx.Conn, migrations []Migration, runID string) (runErr error) {
	if conn == nil || strings.TrimSpace(runID) == "" {
		return fmt.Errorf("connection and explicit run ID are required")
	}
	if len(migrations) == 0 {
		return fmt.Errorf("empty migration manifest")
	}
	prepared := make([]string, len(migrations))
	for i, m := range migrations {
		match := fileName.FindStringSubmatch(m.Name)
		if match == nil {
			return fmt.Errorf("invalid or unordered migration manifest")
		}
		version, err := strconv.ParseInt(match[1], 10, 64)
		if err != nil || m.Version <= 0 || version != m.Version ||
			sha256.Sum256([]byte(m.SQL)) != m.Hash ||
			i > 0 && m.Version <= migrations[i-1].Version {
			return fmt.Errorf("invalid or unordered migration manifest")
		}
		sql, err := unwrap(m.SQL)
		if err != nil {
			return fmt.Errorf("invalid migration %s: %w", m.Name, err)
		}
		prepared[i] = sql
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin migration transaction: %w", err)
	}
	var originalSearchPath, originalStringMode, originalReplicationRole string
	settingsCaptured := false
	defer func() {
		_ = tx.Rollback(context.Background())
		if settingsCaptured && !conn.IsClosed() {
			_, restoreErr := conn.Exec(context.Background(), `
				SELECT pg_catalog.set_config('search_path', $1, false),
				       pg_catalog.set_config('standard_conforming_strings', $2, false),
				       pg_catalog.set_config('session_replication_role', $3, false)
			`, originalSearchPath, originalStringMode, originalReplicationRole)
			if restoreErr != nil {
				restoreErr = fmt.Errorf("restore connection SQL settings after migration transaction: %w", restoreErr)
				runErr = errors.Join(runErr, restoreErr)
			}
		}
	}()
	if err = tx.QueryRow(ctx, `
		SELECT pg_catalog.current_setting('search_path'),
		       pg_catalog.current_setting('standard_conforming_strings'),
		       pg_catalog.current_setting('session_replication_role')
	`).Scan(&originalSearchPath, &originalStringMode, &originalReplicationRole); err != nil {
		return fmt.Errorf("read original SQL settings: %w", err)
	}
	settingsCaptured = true
	if originalReplicationRole != "origin" {
		return fmt.Errorf("session_replication_role must be origin, got %q", originalReplicationRole)
	}
	if _, err = tx.Exec(ctx, `SET LOCAL standard_conforming_strings = on`); err != nil {
		return fmt.Errorf("set SQL string mode: %w", err)
	}
	if _, err = tx.Exec(ctx, `SET LOCAL search_path = public, pg_temp`); err != nil {
		return fmt.Errorf("set migration search path: %w", err)
	}
	if _, err = tx.Exec(ctx, `SET LOCAL session_replication_role = origin`); err != nil {
		return fmt.Errorf("set migration replication role: %w", err)
	}
	if _, err = tx.Exec(ctx, `SELECT pg_catalog.pg_advisory_xact_lock(738291025, 17041)`); err != nil {
		return fmt.Errorf("migration lock: %w", err)
	}
	var unsafePublicCreate bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS (
	  SELECT 1
	  FROM pg_namespace n
	  WHERE n.nspname = 'public'
	    AND (
	      EXISTS (
	        SELECT 1
	        FROM aclexplode(coalesce(n.nspacl, acldefault('n', n.nspowner))) acl
	        WHERE acl.privilege_type = 'CREATE' AND acl.grantee <> n.nspowner
	      )
	      OR EXISTS (
	        SELECT 1 FROM pg_roles r
	        WHERE r.oid <> n.nspowner
	          AND r.oid <> (SELECT oid FROM pg_roles WHERE rolname = current_user)
	          AND pg_has_role(r.oid, n.nspowner, 'MEMBER')
	      )
	    )
	)`).Scan(&unsafePublicCreate); err != nil {
		return fmt.Errorf("inspect public schema create privileges: %w", err)
	}
	if unsafePublicCreate {
		return fmt.Errorf("public schema has untrusted CREATE grants or owner-role memberships")
	}
	if _, err = tx.Exec(ctx, `SET LOCAL standard_conforming_strings = on`); err != nil {
		return fmt.Errorf("set SQL string mode: %w", err)
	}
	if _, err = tx.Exec(ctx, `SET LOCAL search_path = public, pg_temp`); err != nil {
		return fmt.Errorf("set migration search path: %w", err)
	}
	if _, err = tx.Exec(ctx, `SET LOCAL session_replication_role = origin`); err != nil {
		return fmt.Errorf("set migration replication role: %w", err)
	}
	var legacy bool
	if err = tx.QueryRow(ctx, `
		SELECT to_regclass('public.schema_migrations') IS NOT NULL
		   OR to_regclass('public.dexotic_schema_migrations') IS NOT NULL
	`).Scan(&legacy); err != nil {
		return fmt.Errorf("inspect legacy ledger: %w", err)
	}
	if legacy {
		return fmt.Errorf("legacy migration ledger requires manual review")
	}
	var exists bool
	if err = tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = 'dexotic_migration_private')
	`).Scan(&exists); err != nil {
		return fmt.Errorf("inspect ledger: %w", err)
	}
	var eventTriggers bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_event_trigger)`).Scan(&eventTriggers); err != nil {
		return fmt.Errorf("inspect event triggers: %w", err)
	}
	if eventTriggers {
		return fmt.Errorf("event triggers require manual review")
	}
	if !exists {
		var unsafeDefaults bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_default_acl)`).Scan(&unsafeDefaults); err != nil {
			return fmt.Errorf("inspect database defaults: %w", err)
		}
		if unsafeDefaults {
			return fmt.Errorf("default privileges require manual review")
		}
		var populated bool
		err = tx.QueryRow(ctx, `SELECT EXISTS (
    SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
    WHERE n.nspname !~ '^pg_' AND n.nspname <> 'information_schema' AND c.relkind IN ('r', 'p', 'v', 'm', 'S', 'f')
    UNION ALL
    SELECT 1 FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
    WHERE n.nspname !~ '^pg_' AND n.nspname <> 'information_schema'
    UNION ALL
    SELECT 1 FROM pg_type t JOIN pg_namespace n ON n.oid = t.typnamespace
    WHERE n.nspname !~ '^pg_' AND n.nspname <> 'information_schema'
    UNION ALL
    SELECT 1 FROM pg_collation c JOIN pg_namespace n ON n.oid = c.collnamespace
    WHERE n.nspname !~ '^pg_' AND n.nspname <> 'information_schema'
    UNION ALL
    SELECT 1 FROM pg_conversion c JOIN pg_namespace n ON n.oid = c.connamespace
    WHERE n.nspname !~ '^pg_' AND n.nspname <> 'information_schema'
    UNION ALL
    SELECT 1 FROM pg_operator o JOIN pg_namespace n ON n.oid = o.oprnamespace
    WHERE n.nspname !~ '^pg_' AND n.nspname <> 'information_schema'
    UNION ALL SELECT 1 FROM pg_extension WHERE extname <> 'plpgsql'
    UNION ALL SELECT 1 FROM pg_namespace WHERE nspname !~ '^pg_' AND nspname NOT IN ('information_schema','public')
  )`).Scan(&populated)
		if err != nil {
			return fmt.Errorf("inspect existing schema: %w", err)
		}
		if populated {
			return fmt.Errorf("existing schema without migration ledger; manual review required")
		}
		_, err = tx.Exec(ctx, `
			CREATE SCHEMA dexotic_migration_private;
			REVOKE ALL ON SCHEMA dexotic_migration_private FROM PUBLIC;
			CREATE TABLE dexotic_migration_private.schema_migrations (
				version bigint PRIMARY KEY,
				name text NOT NULL UNIQUE,
				sha256 text NOT NULL,
				duration_ms bigint NOT NULL CHECK (duration_ms >= 0),
				run_id text NOT NULL CHECK (run_id <> ''),
				applied_at timestamptz NOT NULL DEFAULT clock_timestamp()
			);
			REVOKE ALL ON TABLE dexotic_migration_private.schema_migrations FROM PUBLIC
		`)
		if err != nil {
			return fmt.Errorf("create ledger: %w", err)
		}
	}
	var trusted bool
	err = tx.QueryRow(ctx, `SELECT EXISTS (
 SELECT 1 FROM pg_namespace n JOIN pg_class c ON c.relnamespace=n.oid
 WHERE n.nspname = 'dexotic_migration_private' AND c.relname = 'schema_migrations'
 AND c.relkind = 'r' AND c.relpersistence = 'p'
 AND n.nspowner=(SELECT oid FROM pg_roles WHERE rolname=current_user) AND c.relowner=n.nspowner
 AND NOT EXISTS (SELECT 1 FROM aclexplode(coalesce(n.nspacl, acldefault('n',n.nspowner))) a WHERE a.grantee<>n.nspowner)
 AND NOT EXISTS (SELECT 1 FROM aclexplode(coalesce(c.relacl, acldefault('r',c.relowner))) a WHERE a.grantee<>c.relowner)
 AND NOT EXISTS (
   SELECT 1 FROM pg_attribute a CROSS JOIN LATERAL aclexplode(a.attacl) acl
   WHERE a.attrelid = c.oid AND acl.grantee <> c.relowner
 )
 AND NOT EXISTS (SELECT 1 FROM pg_trigger t WHERE t.tgrelid=c.oid AND NOT t.tgisinternal)
 AND NOT EXISTS (SELECT 1 FROM pg_rewrite rw WHERE rw.ev_class=c.oid)
  AND NOT EXISTS (SELECT 1 FROM pg_inherits i WHERE i.inhrelid=c.oid OR i.inhparent=c.oid)
  AND NOT c.relrowsecurity AND NOT c.relforcerowsecurity
 AND NOT EXISTS (SELECT 1 FROM pg_roles r WHERE r.oid<>n.nspowner AND pg_has_role(r.oid,n.nspowner,'MEMBER'))
 )`).Scan(&trusted)
	if err != nil {
		return fmt.Errorf("inspect ledger security: %w", err)
	}
	if !trusted {
		return fmt.Errorf("migration ledger ownership or privileges are unsafe")
	}
	rows, err := tx.Query(ctx, `
		SELECT version, name, sha256, duration_ms, run_id
		FROM dexotic_migration_private.schema_migrations
		ORDER BY version
	`)
	if err != nil {
		return fmt.Errorf("read migration ledger: %w", err)
	}
	count := 0
	for rows.Next() {
		var version, duration int64
		var name, hash, id string
		if err = rows.Scan(&version, &name, &hash, &duration, &id); err != nil {
			rows.Close()
			return fmt.Errorf("read ledger row: %w", err)
		}
		if count >= len(migrations) ||
			migrations[count].Version != version || migrations[count].Name != name ||
			hex.EncodeToString(migrations[count].Hash[:]) != hash || duration < 0 || strings.TrimSpace(id) == "" {
			rows.Close()
			return fmt.Errorf("unknown or altered migration history at version %d", version)
		}
		count++
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return fmt.Errorf("read ledger: %w", err)
	}
	if exists && count == 0 {
		return fmt.Errorf("empty existing migration ledger requires manual review")
	}
	for i, m := range migrations[count:] {
		if _, err = tx.Exec(ctx, `SET LOCAL standard_conforming_strings = on`); err != nil {
			return fmt.Errorf("set SQL string mode: %w", err)
		}
		if _, err = tx.Exec(ctx, `SET LOCAL search_path = public, pg_temp`); err != nil {
			return fmt.Errorf("set migration search path: %w", err)
		}
		if _, err = tx.Exec(ctx, `SET LOCAL session_replication_role = origin`); err != nil {
			return fmt.Errorf("set migration replication role: %w", err)
		}
		start := time.Now()
		if _, err = tx.Exec(ctx, prepared[count+i]); err != nil {
			return fmt.Errorf("apply %s: %w", m.Name, err)
		}
		if _, err = tx.Exec(ctx, `SET LOCAL session_replication_role = origin`); err != nil {
			return fmt.Errorf("restore migration replication role after %s: %w", m.Name, err)
		}
		duration := time.Since(start).Milliseconds()
		if _, err = tx.Exec(ctx, `
			INSERT INTO dexotic_migration_private.schema_migrations (version, name, sha256, duration_ms, run_id)
			VALUES ($1, $2, $3, $4, $5)
		`, m.Version, m.Name, hex.EncodeToString(m.Hash[:]), duration, runID); err != nil {
			return fmt.Errorf("record %s: %w", m.Name, err)
		}
	}
	var restoredSearchPath, restoredStringMode string
	if err = tx.QueryRow(ctx, `
		SELECT pg_catalog.set_config('search_path', $1, false),
		       pg_catalog.set_config('standard_conforming_strings', $2, false)
	`, originalSearchPath, originalStringMode).Scan(&restoredSearchPath, &restoredStringMode); err != nil {
		return fmt.Errorf("restore original SQL settings: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit migrations: %w", err)
	}
	return nil
}
