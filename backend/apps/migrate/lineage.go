package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"

	"github.com/dexotic/dexotic-lms/backend/db/canonical"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/database"
)

const versionTable = "dexotic_be00.goose_db_version"

type hashStore struct {
	database.StoreExtender
	entries []canonical.Entry
}

var _ database.StoreExtender = hashStore{}

func (s hashStore) Insert(ctx context.Context, db database.DBTxConn, req database.InsertRequest) error {
	tx, ok := db.(*sql.Tx)
	if !ok || req.Version < 0 || req.Version > int64(len(s.entries)) {
		return errors.New("canonical ledger write requires a Goose migration transaction and known identity")
	}
	if err := s.StoreExtender.Insert(ctx, tx, req); err != nil {
		return err
	}
	if req.Version == 0 {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO dexotic_be00.migration_hashes (version_id, sha256) VALUES ($1, $2)`,
		req.Version, s.entries[req.Version-1].SHA256)
	return err
}

func apply(ctx context.Context, db *sql.DB, entries []canonical.Entry, files fs.FS, to int64) (int, error) {
	base, err := database.NewStore(database.DialectPostgres, versionTable)
	if err != nil {
		return 0, err
	}
	store, ok := base.(database.StoreExtender)
	if !ok {
		return 0, errors.New("Goose PostgreSQL store does not support qualified table discovery")
	}
	hashes := hashStore{StoreExtender: store, entries: entries}
	provider, err := goose.NewProvider(goose.DialectCustom, db, files,
		goose.WithStore(hashes), goose.WithDisableGlobalRegistry(true))
	if err != nil {
		return 0, err
	}
	before, err := verifyLineage(ctx, db, entries)
	if err != nil {
		return 0, err
	}
	if before > to {
		return 0, errors.New("requested canonical version precedes the applied prefix; downgrades are not supported")
	}
	if before < 0 {
		if err := initializeLineage(ctx, db, hashes); err != nil {
			return 0, err
		}
		before = 0
	}
	if before == to {
		return 0, nil
	}
	results, err := provider.UpTo(ctx, to)
	if err != nil {
		return 0, fmt.Errorf("apply canonical migrations (inspect the committed prefix before retrying): %w", err)
	}
	after, err := verifyLineage(ctx, db, entries)
	if err != nil {
		return 0, err
	}
	if after != to || int64(len(results)) != to-before {
		return 0, errors.New("Goose result did not match the requested canonical prefix")
	}
	return len(results), nil
}

func initializeLineage(ctx context.Context, db *sql.DB, store hashStore) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	const create = `CREATE SCHEMA dexotic_be00 AUTHORIZATION dexotic_migrator;
		REVOKE ALL ON SCHEMA dexotic_be00 FROM PUBLIC;
		CREATE TABLE dexotic_be00.migration_hashes (
			version_id bigint PRIMARY KEY CHECK (version_id > 0),
			sha256 text NOT NULL CHECK (sha256 ~ '^[a-f0-9]{64}$')
		)`
	if _, err := tx.ExecContext(ctx, create); err != nil {
		return err
	}
	if err := store.CreateVersionTable(ctx, tx); err != nil {
		return err
	}
	if err := store.Insert(ctx, tx, database.InsertRequest{Version: 0}); err != nil {
		return err
	}
	if err := verifyLedgerObjects(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// A fresh target is -1; an initialized lineage without applied schema migrations is 0.
func verifyLineage(ctx context.Context, db *sql.DB, entries []canonical.Entry) (int64, error) {
	if err := verifyRuntimeBoundary(ctx, db); err != nil {
		return 0, err
	}
	const schemaState = `SELECT to_regnamespace('dexotic_be00') IS NOT NULL,
		EXISTS (SELECT 1 FROM pg_namespace WHERE nspname NOT IN
			('pg_catalog', 'information_schema', 'public', 'dexotic_be00', 'pg_toast')
			AND nspname NOT LIKE 'pg_temp_%' AND nspname NOT LIKE 'pg_toast_temp_%'),
		to_regclass('public.schema_migrations') IS NOT NULL OR to_regclass('public.goose_db_version') IS NOT NULL`
	var initialized, foreignSchema, legacy bool
	if err := db.QueryRowContext(ctx, schemaState).Scan(&initialized, &foreignSchema, &legacy); err != nil {
		return 0, err
	}
	if foreignSchema || legacy {
		return 0, errors.New("refusing legacy or untracked migration history")
	}
	if !initialized {
		const empty = `SELECT NOT EXISTS (
			SELECT 1 FROM pg_depend WHERE refclassid = 'pg_namespace'::regclass
			AND refobjid = 'public'::regnamespace)
			AND NOT EXISTS (SELECT 1 FROM pg_extension WHERE extname <> 'plpgsql')
			AND NOT EXISTS (SELECT 1 FROM pg_event_trigger)`
		var clean bool
		if err := db.QueryRowContext(ctx, empty).Scan(&clean); err != nil {
			return 0, err
		}
		if !clean {
			return 0, errors.New("refusing an existing schema without canonical migration history")
		}
		return -1, nil
	}
	if err := verifyLedgerObjects(ctx, db); err != nil {
		return 0, err
	}
	return verifyPrefix(ctx, db, entries)
}

func verifyRuntimeBoundary(ctx context.Context, db *sql.DB) error {
	const secure = `SELECT NOT EXISTS (SELECT 1 FROM pg_catalog.pg_event_trigger)
		AND EXISTS (SELECT 1 FROM pg_catalog.pg_namespace n WHERE n.nspname = 'public'
			AND (n.nspowner = 'dexotic_migrator'::regrole OR (n.nspowner = 'pg_database_owner'::regrole
				AND EXISTS (SELECT 1 FROM pg_catalog.pg_database WHERE datname = current_database()
					AND datdba = 'dexotic_migrator'::regrole)))
			AND NOT EXISTS (SELECT 1 FROM pg_catalog.aclexplode(n.nspacl) a
				WHERE a.privilege_type = 'CREATE' AND a.grantee <> n.nspowner)
			AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_auth_members m WHERE m.roleid = n.nspowner))
		AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_roles r WHERE r.rolname = 'dexotic_app'
			AND (r.rolsuper OR r.rolbypassrls OR r.rolcanlogin OR r.rolinherit OR r.rolcreaterole
				OR r.rolcreatedb OR r.rolreplication
				OR EXISTS (SELECT 1 FROM pg_catalog.pg_auth_members m WHERE m.member = r.oid)))`
	var ok bool
	if err := db.QueryRowContext(ctx, secure).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return errors.New("unsafe public schema, event trigger or application runtime role in disposable database")
	}
	return nil
}

func verifyLedgerObjects(ctx context.Context, db database.DBTxConn) error {
	const secure = `SELECT count(*) = 3 AND coalesce(bool_and(
		c.relkind = (CASE WHEN c.relname = 'goose_db_version_id_seq' THEN 'S' ELSE 'r' END)::"char"
		AND c.relpersistence = 'p' AND NOT c.relrowsecurity
		AND c.relowner = 'dexotic_migrator'::regrole AND n.nspowner = c.relowner
		AND NOT EXISTS (SELECT 1 FROM pg_auth_members m WHERE m.roleid = n.nspowner)
		AND NOT EXISTS (SELECT 1 FROM aclexplode(n.nspacl) a WHERE a.grantee <> n.nspowner)
		AND NOT EXISTS (SELECT 1 FROM aclexplode(c.relacl) a WHERE a.grantee <> c.relowner)
		AND NOT EXISTS (SELECT 1 FROM pg_attribute col CROSS JOIN LATERAL aclexplode(col.attacl) a
			WHERE col.attrelid = c.oid AND a.grantee <> c.relowner)
		AND NOT EXISTS (SELECT 1 FROM pg_trigger t WHERE t.tgrelid = c.oid)
		AND NOT EXISTS (SELECT 1 FROM pg_rewrite r WHERE r.ev_class = c.oid)
		AND NOT EXISTS (SELECT 1 FROM pg_inherits i WHERE c.oid IN (i.inhrelid, i.inhparent))
	), false) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
	WHERE n.nspname = 'dexotic_be00'
	AND c.relname IN ('goose_db_version', 'migration_hashes', 'goose_db_version_id_seq')`
	var ok bool
	if err := db.QueryRowContext(ctx, secure).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return errors.New("canonical migration ledger is missing or not private and durable")
	}
	return nil
}

func verifyPrefix(ctx context.Context, db *sql.DB, entries []canonical.Entry) (int64, error) {
	const history = `SELECT coalesce(g.version_id, h.version_id), coalesce(g.is_applied, false),
		coalesce(h.sha256, '') FROM dexotic_be00.goose_db_version g
		FULL JOIN dexotic_be00.migration_hashes h USING (version_id) ORDER BY g.id NULLS LAST`
	rows, err := db.QueryContext(ctx, history)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var next int64
	for rows.Next() {
		var version int64
		var applied bool
		var hash string
		if err := rows.Scan(&version, &applied, &hash); err != nil {
			return 0, err
		}
		if !applied || version != next || version > int64(len(entries)) ||
			(version == 0 && hash != "") || (version > 0 && hash != entries[version-1].SHA256) {
			return 0, fmt.Errorf("unexpected canonical migration history at prefix position %d", next)
		}
		next++
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if next == 0 {
		return 0, errors.New("canonical lineage is missing its initial Goose record")
	}
	return next - 1, nil
}
