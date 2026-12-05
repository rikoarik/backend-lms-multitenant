// Package migrate runs versioned forward SQL migrations with an advisory lock.
// No destructive auto-down in production: restore/forward-fix after review.
package migrate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Migration is one immutable versioned forward step. Recovery uses a reviewed
// forward fix or restore; applied steps must never be edited.
type Migration struct {
	Version int
	Name    string
	SQL     string
}

// Runner applies migrations inside transactions, one deployment job at a time
// via pg_advisory_xact_lock.
type Runner struct {
	Migrations []Migration
	// AllowBootstrap permits creation of a new history on an independently
	// verified empty database. It does not adopt manually applied migrations.
	AllowBootstrap bool
}

// New sorts migrations by version.
func New(migs []Migration) Runner {
	out := append([]Migration(nil), migs...)
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return Runner{Migrations: out}
}

// EnsureTable creates the bookkeeping table when absent.
func (r Runner) EnsureTable(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
  version integer PRIMARY KEY,
  name text NOT NULL,
  checksum text NOT NULL,
  applied_at timestamptz NOT NULL DEFAULT now(),
  run_id text NOT NULL DEFAULT ''
)`)
	return err
}

// Applied returns the set of applied versions.
func Applied(ctx context.Context, tx pgx.Tx) (map[int]bool, error) {
	rows, err := tx.Query(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int]bool{}
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out[v] = true
	}
	return out, rows.Err()
}

// Apply runs pending migrations in the supplied read-committed transaction.
// The caller must roll back on every error and commit only after success; the
// returned versions are not durable until that commit succeeds.
func (r Runner) Apply(ctx context.Context, tx pgx.Tx, runID string) ([]int, error) {
	migrations := append([]Migration(nil), r.Migrations...)
	sort.Slice(migrations, func(i, j int) bool { return migrations[i].Version < migrations[j].Version })
	for i, m := range migrations {
		if m.Version <= 0 || strings.TrimSpace(m.Name) == "" || strings.TrimSpace(m.SQL) == "" {
			return nil, fmt.Errorf("invalid migration at index %d", i)
		}
		if i > 0 && migrations[i-1].Version == m.Version {
			return nil, fmt.Errorf("duplicate migration version %d", m.Version)
		}
	}
	var isolation string
	if err := tx.QueryRow(ctx, `SHOW transaction_isolation`).Scan(&isolation); err != nil {
		return nil, fmt.Errorf("read transaction isolation: %w", err)
	}
	if isolation != "read committed" {
		return nil, fmt.Errorf("migration transaction must use read committed isolation")
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7271001)`); err != nil {
		return nil, fmt.Errorf("acquire migration lock: %w", err)
	}
	var historyTable *string
	if err := tx.QueryRow(ctx, `SELECT to_regclass('schema_migrations')::text`).Scan(&historyTable); err != nil {
		return nil, fmt.Errorf("locate migration history: %w", err)
	}
	if historyTable == nil && !r.AllowBootstrap {
		return nil, fmt.Errorf("migration history missing; explicit empty-database bootstrap required")
	}
	if err := r.EnsureTable(ctx, tx); err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT version, name, checksum FROM schema_migrations ORDER BY version`)
	if err != nil {
		return nil, fmt.Errorf("read migration history (legacy histories require reconciliation): %w", err)
	}
	type record struct {
		version        int
		name, checksum string
	}
	var history []record
	for rows.Next() {
		var rec record
		if err := rows.Scan(&rec.version, &rec.name, &rec.checksum); err != nil {
			rows.Close()
			return nil, err
		}
		history = append(history, rec)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	if len(history) > len(migrations) {
		return nil, fmt.Errorf("migration history contains unknown versions")
	}
	for i, rec := range history {
		m := migrations[i]
		if rec.version != m.Version || rec.name != m.Name || rec.checksum != checksum(m.SQL) {
			return nil, fmt.Errorf("migration history mismatch at version %d", rec.version)
		}
	}
	var done []int
	for _, m := range migrations[len(history):] {
		if _, err := tx.Exec(ctx, m.SQL); err != nil {
			return nil, fmt.Errorf("apply migration %d %s: %w", m.Version, m.Name, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations(version, name, checksum, run_id) VALUES ($1,$2,$3,$4)`, m.Version, m.Name, checksum(m.SQL), runID); err != nil {
			return nil, fmt.Errorf("record migration %d: %w", m.Version, err)
		}
		done = append(done, m.Version)
	}
	return done, nil
}

func checksum(sql string) string {
	digest := sha256.Sum256([]byte(sql))
	return hex.EncodeToString(digest[:])
}
