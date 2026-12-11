//go:build integration

package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dexotic/dexotic-lms/backend/internal/school/application"
	"github.com/dexotic/dexotic-lms/backend/internal/school/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/school/infrastructure/postgres"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

func TestSchoolYearClosureSerializesWithTermActivation(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	pool := openAttendanceTestDB(t, ctx)
	factory := postgres.NewFactory()

	for _, from := range []struct{ state, intent, reason string }{
		{domain.TermPlanned, "open", ""},
		{domain.TermClosed, "reopen", "Correct a mark"},
	} {
		for _, closeFirst := range []bool{true, false} {
			order := "term first"
			if closeFirst {
				order = "year first"
			}
			t.Run(from.intent+"/"+order, func(t *testing.T) {
				tenantID := createTenant(t, ctx, pool.Inner(), "period-lock-"+uuid.NewString())
				t.Cleanup(func() {
					cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
					defer cancel()
					if _, err := pool.Inner().Exec(cleanup, `DELETE FROM tenants WHERE id=$1`, tenantID); err != nil {
						t.Errorf("remove period fixture: %v", err)
					}
				})
				actor := authn.Actor{UserID: uuid.New()}
				access := application.WorkspaceAccess{
					TenantID: tenantID, Preset: domain.PresetSchool, Lifecycle: "active", Role: domain.RoleOwner,
				}
				scope := db.Scope{TenantID: tenantID, ActorID: actor.UserID}
				yearID, termID := uuid.New(), uuid.New()
				if err := pool.Do(ctx, scope, func(exec db.Executor) error {
					_, err := exec.Exec(ctx, `INSERT INTO school_academic_years
						(id,tenant_id,name,starts_at,ends_at,state)
						VALUES ($1,$2,'2026/2027','2026-07-01','2027-06-30',$3)`,
						yearID, tenantID, domain.YearOpen)
					if err != nil {
						return err
					}
					_, err = exec.Exec(ctx, `INSERT INTO school_terms
						(id,tenant_id,academic_year_id,name,sequence,starts_at,ends_at,state)
						VALUES ($1,$2,$3,'Semester 1',1,'2026-07-01','2026-12-31',$4)`,
						termID, tenantID, yearID, from.state)
					return err
				}); err != nil {
					t.Fatalf("seed periods: %v", err)
				}

				closeYear := func(ctx context.Context, service *application.Service) error {
					_, err := service.TransitionYear(ctx, actor, access, yearID, domain.YearClosed)
					return err
				}
				activateTerm := func(ctx context.Context, service *application.Service) error {
					_, err := service.TransitionTerm(ctx, actor, access, termID, from.intent, from.reason)
					return err
				}
				winner, loser := activateTerm, closeYear
				wantYear, wantTerm, wantReason := domain.YearOpen, domain.TermActive, from.reason
				wantConflict := "close the active term before closing the academic year"
				if closeFirst {
					winner, loser = closeYear, activateTerm
					wantYear, wantTerm, wantReason = domain.YearClosed, from.state, ""
					wantConflict = "an active term requires an open academic year"
				}
				err := runPeriodLockRace(t, ctx, pool, winner, loser)
				if appErr, ok := apperror.As(err); !ok || appErr.Code != apperror.CodeConflict ||
					appErr.Message != wantConflict {
					t.Fatalf("second transition got %v; want conflict: %s", err, wantConflict)
				}
				if err := pool.Do(ctx, scope, func(exec db.Executor) error {
					repos := factory.For(exec)
					year, err := repos.Years().Get(ctx, tenantID, yearID)
					if err != nil {
						return err
					}
					term, err := repos.Terms().Get(ctx, tenantID, termID)
					if err != nil {
						return err
					}
					if year.State != wantYear || term.State != wantTerm || term.ReopenedReason != wantReason {
						t.Errorf("stored year=%s term=%s reason=%q; want %s, %s, %q",
							year.State, term.State, term.ReopenedReason, wantYear, wantTerm, wantReason)
					}
					return nil
				}); err != nil {
					t.Fatalf("read committed periods: %v", err)
				}
			})
		}
	}
}

func runPeriodLockRace(
	t *testing.T, parent context.Context, pool *db.Pool,
	first, second func(context.Context, *application.Service) error,
) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	defer cancel()
	readyToCommit, secondStarted := make(chan int32, 1), make(chan int32, 1)
	commitFirst := make(chan struct{})
	firstDone, secondDone := make(chan error, 1), make(chan error, 1)
	defer func() {
		cancel()
		<-firstDone
		<-secondDone
	}()

	factory := postgres.NewFactory()
	firstTx := attendanceTransactorFunc(func(ctx context.Context, scope db.Scope, fn func(db.Executor) error) error {
		return pool.Do(ctx, scope, func(exec db.Executor) error {
			var pid int32
			if err := exec.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
				return err
			}
			if err := fn(exec); err != nil {
				return err
			}
			readyToCommit <- pid
			select {
			case <-commitFirst:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	})
	secondTx := attendanceTransactorFunc(func(ctx context.Context, scope db.Scope, fn func(db.Executor) error) error {
		return pool.Do(ctx, scope, func(exec db.Executor) error {
			var pid int32
			if err := exec.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&pid); err != nil {
				return err
			}
			secondStarted <- pid
			return fn(exec)
		})
	})
	firstService := application.NewService(factory, firstTx, nil, attendanceLearningGate{}, nil, nil, nil)
	secondService := application.NewService(factory, secondTx, nil, attendanceLearningGate{}, nil, nil, nil)
	start := make(chan struct{})
	var firstErr, secondErr error
	go func() {
		firstErr = first(ctx, firstService)
		close(firstDone)
	}()
	go func() {
		defer close(secondDone)
		select {
		case <-start:
			secondErr = second(ctx, secondService)
		case <-ctx.Done():
		}
	}()
	var firstPID, secondPID int32
	select {
	case firstPID = <-readyToCommit:
	case <-firstDone:
		t.Fatalf("first transition did not reach commit: %v", firstErr)
	case <-ctx.Done():
		t.Fatalf("wait for first transition: %v", ctx.Err())
	}
	close(start)
	select {
	case secondPID = <-secondStarted:
	case <-secondDone:
		t.Fatalf("second transition did not reach PostgreSQL: %v", secondErr)
	case <-ctx.Done():
		t.Fatalf("open second transaction: %v", ctx.Err())
	}

	// Observe PostgreSQL blocking rather than relying on an arbitrary delay before commit.
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		var blocked bool
		if err := pool.Inner().QueryRow(ctx, `SELECT $1::integer = ANY(pg_blocking_pids($2))`,
			firstPID, secondPID).Scan(&blocked); err != nil {
			t.Fatalf("inspect PostgreSQL locks: %v", err)
		}
		if blocked {
			break
		}
		select {
		case <-secondDone:
			t.Fatalf("second transition finished without waiting for the first: %v", secondErr)
		case <-ctx.Done():
			t.Fatalf("wait for PostgreSQL lock: %v", ctx.Err())
		case <-ticker.C:
		}
	}
	close(commitFirst)
	<-firstDone
	<-secondDone
	if firstErr != nil {
		t.Fatalf("first transition could not commit: %v", firstErr)
	}
	return secondErr
}
