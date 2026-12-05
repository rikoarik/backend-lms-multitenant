//go:build integration

package migrate

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestMigrationHistoryAndConcurrency(t *testing.T) {
	dsn := os.Getenv("LMS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("LMS_TEST_DATABASE_URL required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	schema := pgx.Identifier{"migrate_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")}.Sanitize()
	if _, err := pool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	begin := func() pgx.Tx {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, "SET LOCAL search_path TO "+schema); err != nil {
			t.Fatal(err)
		}
		return tx
	}
	first := Migration{Version: 1, Name: "create", SQL: "CREATE TABLE example (id integer PRIMARY KEY)"}
	second := Migration{Version: 2, Name: "insert", SQL: "INSERT INTO example VALUES (1)"}
	runner := New([]Migration{second, first})
	tx := begin()
	if _, err := runner.Apply(ctx, tx, "test"); err == nil {
		t.Fatal("implicit bootstrap accepted")
	}
	tx.Rollback(ctx)
	runner.AllowBootstrap = true
	var wg sync.WaitGroup
	type result struct {
		n   int
		err error
	}
	results := make(chan result, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tx, err := pool.Begin(ctx)
			if err != nil {
				results <- result{err: err}
				return
			}
			defer tx.Rollback(ctx)
			if _, err = tx.Exec(ctx, "SET LOCAL search_path TO "+schema); err != nil {
				results <- result{err: err}
				return
			}
			versions, err := runner.Apply(ctx, tx, "test")
			if err == nil {
				err = tx.Commit(ctx)
			}
			results <- result{n: len(versions), err: err}
		}()
	}
	wg.Wait()
	close(results)
	total := 0
	for result := range results {
		if result.err != nil {
			t.Fatal(result.err)
		}
		total += result.n
	}
	if total != 2 {
		t.Fatalf("concurrent runs applied %d migrations", total)
	}
	tx = begin()
	var count int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM example").Scan(&count); err != nil || count != 1 {
		t.Fatalf("count=%d error=%v", count, err)
	}
	tx.Rollback(ctx)
	for _, invalid := range []Runner{
		New([]Migration{{Version: 1, Name: "create", SQL: first.SQL + " "}, second}),
		New([]Migration{{Version: 1, Name: "renamed", SQL: first.SQL}, second}),
		New([]Migration{first}),
		New([]Migration{first, first}),
		New([]Migration{{Version: 0, Name: "bad", SQL: "SELECT 1"}}),
	} {
		tx = begin()
		_, err := invalid.Apply(ctx, tx, "test")
		tx.Rollback(ctx)
		if err == nil {
			t.Fatal("invalid migration history accepted")
		}
	}
	failed := New([]Migration{first, second, {Version: 3, Name: "transient", SQL: "CREATE TABLE transient (id integer)"}, {Version: 4, Name: "failure", SQL: "SELECT * FROM nonexistent_table"}})
	tx = begin()
	if _, err := failed.Apply(ctx, tx, "test"); err == nil {
		t.Fatal("failed migration accepted")
	}
	tx.Rollback(ctx)
	tx = begin()
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM schema_migrations").Scan(&count); err != nil || count != 2 {
		t.Fatalf("failed migration recorded: %d %v", count, err)
	}
	var transient *string
	if err := tx.QueryRow(ctx, "SELECT to_regclass('transient')::text").Scan(&transient); err != nil || transient != nil {
		t.Fatalf("failed transaction left table: %v %v", transient, err)
	}
	tx.Rollback(ctx)
	tx, err = pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runner.Apply(ctx, tx, "test"); err == nil {
		t.Fatal("repeatable-read migration accepted")
	}
	tx.Rollback(ctx)
	legacySchema := pgx.Identifier{"migrate_legacy_" + strings.ReplaceAll(uuid.NewString(), "-", "")}.Sanitize()
	if _, err := pool.Exec(ctx, "CREATE SCHEMA "+legacySchema); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(context.Background(), "DROP SCHEMA "+legacySchema+" CASCADE")
	tx, err = pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SET LOCAL search_path TO "+legacySchema); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "CREATE TABLE schema_migrations(version integer PRIMARY KEY,name text NOT NULL,applied_at timestamptz NOT NULL DEFAULT now(),run_id text NOT NULL DEFAULT '')"); err != nil {
		t.Fatal(err)
	}
	if _, err := runner.Apply(ctx, tx, "test"); err == nil {
		t.Fatal("legacy history silently accepted")
	}
}

func TestProjectMigrationUpgrade(t *testing.T) {
	dsn := os.Getenv("LMS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("LMS_TEST_DATABASE_URL required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	dbName := "lms_migration_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	db := pgx.Identifier{dbName}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+db); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := admin.Exec(context.Background(), "DROP DATABASE "+db); err != nil {
			t.Error(err)
		}
	}()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.Database = dbName
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	paths, err := filepath.Glob("../../../db/migrations/*.sql")
	if err != nil || len(paths) < 2 {
		t.Fatalf("migration files: %d %v", len(paths), err)
	}
	var migrations []Migration
	for _, path := range paths {
		name := filepath.Base(path)
		parts := strings.SplitN(name, "_", 2)
		if len(parts) != 2 {
			t.Fatalf("invalid migration filename %s", name)
		}
		version, err := strconv.Atoi(parts[0])
		if err != nil {
			t.Fatal(err)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		migrations = append(migrations, Migration{Version: version, Name: name, SQL: string(content)})
	}
	apply := func(steps []Migration) int {
		t.Helper()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback(ctx)
		runner := New(steps)
		runner.AllowBootstrap = true
		done, err := runner.Apply(ctx, tx, "integration")
		if err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		return len(done)
	}
	if n := apply(migrations[:len(migrations)-1]); n != len(migrations)-1 {
		t.Fatalf("initial migrations: %d", n)
	}
	if n := apply(migrations); n != 1 {
		t.Fatalf("upgrade migrations: %d", n)
	}
	if n := apply(migrations); n != 0 {
		t.Fatalf("reapplied migrations: %d", n)
	}
}
