package postgres

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/dexotic/dexotic-lms/backend/internal/learning/domain"
)

type captureProgressSQL struct{ sql string }

func (c *captureProgressSQL) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	c.sql = sql
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}
func (*captureProgressSQL) Query(context.Context, string, ...any) (pgx.Rows, error) {
	panic("unexpected query")
}
func (*captureProgressSQL) QueryRow(context.Context, string, ...any) pgx.Row {
	panic("unexpected query")
}

func TestProgressUpsertPreservesCompletedStateOnConflict(t *testing.T) {
	exec := &captureProgressSQL{}
	if err := (&ProgressRepo{exec: exec}).Upsert(context.Background(), &domain.ProgressRecord{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(exec.sql, "WHEN lesson_progress.state = 'completed' THEN lesson_progress.state") {
		t.Fatal("upsert must preserve an already completed lesson")
	}
}
