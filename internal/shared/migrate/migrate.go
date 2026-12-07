// Package migrate runs versioned forward SQL migrations with an advisory lock.
// No destructive auto-down in production: restore/forward-fix after review.
package migrate

import (
	"context"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5"
)

// Migration is one versioned forward step. Checksum is informational
// (recorded after apply); rollback strategy is forward-fix/restore by runbook.
type Migration struct {
	Version int
	Name    string
	SQL     string
}

// Runner applies migrations inside transactions, one deployment job at a time
// via pg_advisory_xact_lock.
type Runner struct {
	Migrations []Migration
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

// Apply runs pending migrations; advisory lock serializes concurrent jobs.
func (r Runner) Apply(ctx context.Context, tx pgx.Tx, runID string) ([]int, error) {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7271001)`); err != nil {
		return nil, fmt.Errorf("acquire migration lock: %w", err)
	}
	if err := r.EnsureTable(ctx, tx); err != nil {
		return nil, err
	}
	applied, err := Applied(ctx, tx)
	if err != nil {
		return nil, err
	}
	var done []int
	for _, m := range r.Migrations {
		if applied[m.Version] {
			continue
		}
		if _, err := tx.Exec(ctx, m.SQL); err != nil {
			return done, fmt.Errorf("apply migration %d %s: %w", m.Version, m.Name, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations(version, name, run_id) VALUES ($1,$2,$3)`, m.Version, m.Name, runID); err != nil {
			return done, fmt.Errorf("record migration %d: %w", m.Version, err)
		}
		done = append(done, m.Version)
	}
	return done, nil
}
