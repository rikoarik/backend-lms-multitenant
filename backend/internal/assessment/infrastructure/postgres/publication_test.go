package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/dexotic/dexotic-lms/backend/internal/assessment/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
	"github.com/jackc/pgx/v5/pgconn"
)

type publicationExec struct {
	db.Executor
	tag pgconn.CommandTag
	err error
}

func (e publicationExec) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return e.tag, e.err
}

func TestCreatePublicationRequiresInsertedRow(t *testing.T) {
	for _, tc := range []struct {
		name, tag               string
		err                     error
		wantConflict, wantError bool
	}{
		{name: "inserted", tag: "INSERT 0 1"},
		{name: "duplicate", tag: "INSERT 0 0", wantConflict: true, wantError: true},
		{name: "database error", err: errors.New("write failed"), wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &GradeRepo{exec: publicationExec{tag: pgconn.NewCommandTag(tc.tag), err: tc.err}}
			err := r.CreatePublication(context.Background(), &domain.GradePublication{})
			if (err != nil) != tc.wantError {
				t.Fatalf("err=%v", err)
			}
			if tc.wantConflict {
				typed, ok := apperror.As(err)
				if !ok || typed.Code != apperror.CodeConflict {
					t.Fatalf("expected conflict, got %v", err)
				}
			}
		})
	}
}
