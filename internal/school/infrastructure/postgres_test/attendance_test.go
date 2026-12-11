//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dexotic/dexotic-lms/internal/school/application"
	"github.com/dexotic/dexotic-lms/internal/school/domain"
	"github.com/dexotic/dexotic-lms/internal/school/infrastructure/postgres"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/authn"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
	tenancyDomain "github.com/dexotic/dexotic-lms/internal/tenancy/domain"
	tenancyPostgres "github.com/dexotic/dexotic-lms/internal/tenancy/infrastructure/postgres"
)

var attendanceTestDatabase = regexp.MustCompile(`^dexotic_(lms_test|free_course_[a-z0-9]+)$`)

// checkAttendanceTestTarget refuses anything that is not the documented scratch
// database on a local socket or loopback address.
func checkAttendanceTestTarget(conn *pgx.ConnConfig) error {
	local := func(host string) bool { return filepath.IsAbs(host) || net.ParseIP(host).IsLoopback() }
	if !attendanceTestDatabase.MatchString(conn.Database) || !local(conn.Host) {
		return errors.New("refusing to run SC-03 against a non-disposable or non-local database")
	}
	for _, fallback := range conn.Fallbacks {
		if !local(fallback.Host) {
			return errors.New("refusing to run SC-03 with a non-local database fallback")
		}
	}
	return nil
}

type attendanceLearningGate struct{}

func (attendanceLearningGate) LearningEnabled(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return true, nil
}

type attendanceMembership struct{ repos *tenancyPostgres.Factory }

func (m attendanceMembership) IsActiveMember(ctx context.Context, exec db.Executor, tenantID, userID uuid.UUID) (bool, error) {
	return m.activeMember(ctx, exec, tenantID, userID, false)
}

func (m attendanceMembership) LockActiveMember(ctx context.Context, exec db.Executor, tenantID, userID uuid.UUID) (bool, error) {
	return m.activeMember(ctx, exec, tenantID, userID, true)
}

func (m attendanceMembership) activeMember(ctx context.Context, exec db.Executor, tenantID, userID uuid.UUID, lock bool) (bool, error) {
	memberships := m.repos.For(exec).Memberships()
	var (
		member *tenancyDomain.Membership
		err    error
	)
	if lock {
		member, err = memberships.FindByTenantAndUserForUpdate(ctx, tenantID, userID)
	} else {
		member, err = memberships.FindByTenantAndUser(ctx, tenantID, userID)
	}
	if appErr, ok := apperror.As(err); ok && appErr.Code == apperror.CodeNotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return member.Status == tenancyDomain.MembershipActive, nil
}

type attendanceTransactorFunc func(context.Context, db.Scope, func(db.Executor) error) error

func (f attendanceTransactorFunc) Do(ctx context.Context, scope db.Scope, fn func(db.Executor) error) error {
	return f(ctx, scope, fn)
}

func openAttendanceTestDB(t *testing.T, ctx context.Context) *db.Pool {
	t.Helper()
	url := os.Getenv("LMS_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("SC-03 requires an explicitly configured local disposable PostgreSQL database")
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal("LMS_TEST_DATABASE_URL is invalid")
	}
	conn := cfg.ConnConfig
	if err := checkAttendanceTestTarget(conn); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LMS_DB_RUNTIME_ROLE", appTestRole)
	pool, err := db.Connect(ctx, url, 4)
	if err != nil {
		t.Fatalf("connect to disposable PostgreSQL: %v", err)
	}
	t.Cleanup(pool.Close)
	var name string
	if err := pool.Inner().QueryRow(ctx, `SELECT current_database()`).Scan(&name); err != nil || name != conn.Database {
		t.Fatalf("expected the configured disposable database, got %q: %v", name, err)
	}
	var canSeed bool
	if err := pool.Inner().QueryRow(ctx, `SELECT r.rolsuper OR pg_get_userbyid(d.datdba) = current_user
		FROM pg_database d JOIN pg_roles r ON r.rolname = current_user WHERE d.datname = current_database()`).Scan(&canSeed); err != nil {
		t.Fatalf("check fixture privileges: %v", err)
	}
	if !canSeed {
		t.Skipf("%s can read but not seed %s; point LMS_TEST_DATABASE_URL at the documented owner-owned dexotic_lms_test", conn.User, conn.Database)
	}
	ensureAppRole(ctx, pool.Inner(), t)
	if err := pool.Do(ctx, db.Scope{}, func(exec db.Executor) error {
		var role string
		var rlsActive bool
		if err := exec.QueryRow(ctx, `SELECT current_user, row_security_active('school_attendance'::regclass)`).Scan(&role, &rlsActive); err != nil {
			return err
		}
		if role != appTestRole || !rlsActive {
			t.Errorf("attendance transaction role=%q, RLS active=%t; want %q with RLS", role, rlsActive, appTestRole)
		}
		return nil
	}); err != nil {
		t.Fatalf("verify attendance transaction role: %v", err)
	}
	if t.Failed() {
		t.FailNow()
	}
	return pool
}

func TestAttendanceTestTargetGuard(t *testing.T) {
	for _, tc := range []struct {
		name string
		url  string
		ok   bool
	}{
		{"documented scratch database", "postgres:///dexotic_lms_test?host=/tmp&sslmode=disable", true},
		{"qa disposable database", "postgres:///dexotic_free_course_abc123?host=127.0.0.1&sslmode=disable", true},
		{"non-disposable name", "postgres:///dexotic_lms?host=/tmp&sslmode=disable", false},
		{"production-looking name", "postgres:///dexotic_prod?host=/tmp&sslmode=disable", false},
		{"remote host", "postgres://db.example.com/dexotic_lms_test?sslmode=disable", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := pgxpool.ParseConfig(tc.url)
			if err != nil {
				t.Fatal(err)
			}
			if err := checkAttendanceTestTarget(cfg.ConnConfig); (err == nil) != tc.ok {
				t.Fatalf("guard error=%v, want accepted=%t", err, tc.ok)
			}
		})
	}
}

func TestSchoolManualAttendancePersistence(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	pool := openAttendanceTestDB(t, ctx)
	tenantID, otherTenantID := uuid.New(), uuid.New()
	yearID, termID, classID := uuid.New(), uuid.New(), uuid.New()
	actor := authn.Actor{UserID: uuid.New()}
	learnerID, revokedID, teacherID := uuid.New(), uuid.New(), uuid.New()
	seedSchoolAttendance(
		t, ctx, pool, tenantID, otherTenantID, yearID, termID, classID,
		actor.UserID, learnerID, revokedID, teacherID)

	factory := postgres.NewFactory()
	membership := attendanceMembership{repos: tenancyPostgres.NewFactory()}
	service := application.NewService(factory, pool, nil, attendanceLearningGate{}, membership, nil, nil)
	access := application.WorkspaceAccess{TenantID: tenantID, Preset: domain.PresetSchool, Lifecycle: "active", Role: domain.RoleOwner}
	first := application.AttendanceInput{
		ClassID: classID, LearnerUserID: learnerID, SessionDate: time.Date(2026, 8, 10, 0, 0, 0, 0, time.UTC),
		State: domain.AttendancePresent, Minutes: 90,
	}
	assertRecord := func(t *testing.T, in application.AttendanceInput, id uuid.UUID) {
		t.Helper()
		view, err := service.Attendance(ctx, actor, access, in.ClassID, in.SessionDate)
		if err != nil {
			t.Fatalf("read attendance through school application: %v", err)
		}
		if len(view.Records) != 1 || view.Summary.Total != 1 {
			t.Fatalf("expected exactly one attendance record, got records=%+v summary=%+v", view.Records, view.Summary)
		}
		got := view.Records[0]
		if id == uuid.Nil || got.ID != id || got.ClassID != classID || got.TermID != termID || got.LearnerUserID != in.LearnerUserID ||
			!got.SessionDate.Equal(in.SessionDate) || got.State != in.State || got.Source != domain.SourceManual ||
			got.Minutes != in.Minutes || got.CorrectionReason != "" {
			t.Fatalf("persisted row=%+v; want ID=%s, term=%s and original input=%+v", got, id, termID, in)
		}
		if err := pool.Do(ctx, db.Scope{TenantID: tenantID, ActorID: actor.UserID}, func(exec db.Executor) error {
			var persistedID, recordedBy uuid.UUID
			if err := exec.QueryRow(ctx, `SELECT id, recorded_by FROM school_attendance
				WHERE class_id=$1 AND learner_user_id=$2 AND session_date=$3::date`, in.ClassID, in.LearnerUserID, in.SessionDate).Scan(&persistedID, &recordedBy); err != nil {
				return err
			}
			if persistedID != id || recordedBy != actor.UserID {
				t.Errorf("database ID=%s and recorded_by=%s, want %s and %s", persistedID, recordedBy, id, actor.UserID)
			}
			return nil
		}); err != nil {
			t.Fatalf("read committed attendance row: %v", err)
		}
	}

	original, err := service.RecordAttendance(ctx, actor, access, first)
	if err != nil || original == nil {
		t.Fatalf("record first attendance: result=%+v, error=%v", original, err)
	}
	assertRecord(t, first, original.ID)

	t.Run("duplicate leaves original unchanged", func(t *testing.T) {
		duplicate := first
		duplicate.State, duplicate.Minutes = domain.AttendanceAbsent, 0
		got, err := service.RecordAttendance(ctx, actor, access, duplicate)
		if appErr, ok := apperror.As(err); !ok || appErr.Code != apperror.CodeConflict ||
			appErr.Message != "attendance already exists for this learner and date" || got != nil {
			t.Fatalf("duplicate result=%+v, error=%v; want the insert-only conflict with no receipt", got, err)
		}
		assertRecord(t, first, original.ID)
	})

	t.Run("first entry rejects correction metadata", func(t *testing.T) {
		withReason := first
		withReason.SessionDate = time.Date(2026, 8, 11, 0, 0, 0, 0, time.UTC)
		withReason.CorrectionReason = "Manual register"
		got, err := service.RecordAttendance(ctx, actor, access, withReason)
		if appErr, ok := apperror.As(err); !ok || appErr.Code != apperror.CodeValidation ||
			appErr.Message != "correction metadata is not accepted on first entry" || got != nil {
			t.Fatalf("correction metadata result=%+v, error=%v; want validation with no receipt", got, err)
		}
		view, err := service.Attendance(ctx, actor, access, withReason.ClassID, withReason.SessionDate)
		if err != nil {
			t.Fatalf("read attendance after rejected reason: %v", err)
		}
		if len(view.Records) != 0 {
			t.Fatalf("rejected first entry wrote rows: %+v", view.Records)
		}
	})

	t.Run("concurrent first writes commit one row", func(t *testing.T) {
		ready, start := make(chan struct{}, 2), make(chan struct{})
		// Hold both scoped transactions open before either runs the write use case.
		concurrentTx := attendanceTransactorFunc(func(ctx context.Context, scope db.Scope, fn func(db.Executor) error) error {
			return pool.Do(ctx, scope, func(exec db.Executor) error {
				ready <- struct{}{}
				select {
				case <-start:
					return fn(exec)
				case <-ctx.Done():
					return ctx.Err()
				}
			})
		})
		concurrent := application.NewService(factory, concurrentTx, nil, attendanceLearningGate{}, membership, nil, nil)
		type outcome struct {
			input  application.AttendanceInput
			record *domain.AttendanceRecord
			err    error
		}
		results := make(chan outcome, 2)
		for i, state := range []string{domain.AttendancePresent, domain.AttendanceLate} {
			in := first
			in.SessionDate = first.SessionDate.AddDate(0, 0, 1)
			in.State, in.Minutes = state, first.Minutes-i*15
			go func() {
				record, err := concurrent.RecordAttendance(ctx, actor, access, in)
				results <- outcome{input: in, record: record, err: err}
			}()
		}
		for range 2 {
			select {
			case <-ready:
			case result := <-results:
				close(start)
				<-results
				t.Fatalf("write finished before both scoped transactions opened: %+v", result)
			case <-ctx.Done():
				close(start)
				<-results
				<-results
				t.Fatalf("open two scoped transactions: %v", ctx.Err())
			}
		}
		close(start)
		winner, loser := <-results, <-results
		if winner.err != nil {
			winner, loser = loser, winner
		}
		if appErr, ok := apperror.As(loser.err); winner.err != nil || winner.record == nil || !ok ||
			appErr.Code != apperror.CodeConflict || appErr.Message != "attendance already exists for this learner and date" || loser.record != nil {
			t.Fatalf("want one receipt and one insert-only conflict, got %+v and %+v", winner, loser)
		}
		assertRecord(t, winner.input, winner.record.ID)
		if err := pool.Do(ctx, db.Scope{TenantID: tenantID, ActorID: actor.UserID}, func(exec db.Executor) error {
			var total, days int
			if err := exec.QueryRow(ctx, `SELECT count(*), count(DISTINCT session_date) FROM school_attendance
				WHERE class_id=$1 AND learner_user_id=$2 AND session_date IN ($3::date, $4::date)`,
				classID, learnerID, first.SessionDate, first.SessionDate.AddDate(0, 0, 1)).Scan(&total, &days); err != nil {
				return err
			}
			if total != 2 || days != 2 {
				t.Errorf("concurrent writes left %d rows across %d dates, want exactly one row per date", total, days)
			}
			return nil
		}); err != nil {
			t.Fatalf("count concurrent attendance rows: %v", err)
		}
	})

	t.Run("delegated roster teacher records and reads the assigned class only", func(t *testing.T) {
		teacherActor := authn.Actor{UserID: teacherID}
		teacherAccess := access
		teacherAccess.Role = domain.RoleInstructor
		in := first
		in.SessionDate = first.SessionDate.AddDate(0, 0, 4)
		record, err := service.RecordAttendance(ctx, teacherActor, teacherAccess, in)
		if err != nil || record == nil {
			t.Fatalf("delegated teacher record: %v (%+v)", err, record)
		}
		if err := pool.Do(ctx, db.Scope{TenantID: tenantID, ActorID: teacherID}, func(exec db.Executor) error {
			var recordedBy uuid.UUID
			check := exec.QueryRow(ctx,
				`SELECT recorded_by FROM school_attendance WHERE id=$1`, record.ID)
			if err := check.Scan(&recordedBy); err != nil {
				return err
			}
			if recordedBy != teacherID {
				t.Errorf("delegated record recorded_by=%s, want teacher %s", recordedBy, teacherID)
			}
			return nil
		}); err != nil {
			t.Fatalf("check delegated recorded_by: %v", err)
		}
		view, err := service.Attendance(ctx, teacherActor, teacherAccess, classID, in.SessionDate)
		if err != nil || len(view.Records) != 1 || view.Records[0].ID != record.ID {
			t.Fatalf("delegated teacher read: records=%+v err=%v", view.Records, err)
		}
	})

	t.Run("scope rejects ineligible writes and hides foreign rows", func(t *testing.T) {
		foreign := access
		foreign.TenantID = otherTenantID
		branchAdmin := access
		branchAdmin.Role = domain.RoleBranchAdmin
		instructor := access
		instructor.Role = domain.RoleInstructor
		for _, tc := range []struct {
			name    string
			access  application.WorkspaceAccess
			learner uuid.UUID
			code    apperror.Code
		}{
			{"foreign class", foreign, learnerID, apperror.CodeNotFound},
			{"branch administrator", branchAdmin, learnerID, apperror.CodeDenied},
			{"instructor", instructor, learnerID, apperror.CodeDenied},
			{"active member not on roster", access, actor.UserID, apperror.CodeDenied},
			{"rostered learner with revoked membership", access, revokedID, apperror.CodeDenied},
		} {
			t.Run(tc.name, func(t *testing.T) {
				in := first
				in.LearnerUserID, in.SessionDate = tc.learner, first.SessionDate.AddDate(0, 0, 2)
				got, err := service.RecordAttendance(ctx, actor, tc.access, in)
				if appErr, ok := apperror.As(err); !ok || appErr.Code != tc.code || got != nil {
					t.Fatalf("out-of-scope result=%+v, error=%v; want %s with no receipt", got, err, tc.code)
				}
			})
		}
		view, err := service.Attendance(ctx, actor, foreign, classID, first.SessionDate)
		if appErr, ok := apperror.As(err); !ok || appErr.Code != apperror.CodeNotFound || len(view.Records) != 0 {
			t.Fatalf("foreign attendance read=%+v, error=%v; want not found with no records", view, err)
		}
		if err := pool.Do(ctx, db.Scope{TenantID: otherTenantID, ActorID: actor.UserID}, func(exec db.Executor) error {
			var count int
			if err := exec.QueryRow(ctx, `SELECT count(*) FROM school_attendance WHERE id=$1`, original.ID).Scan(&count); err != nil {
				return err
			}
			if count != 0 {
				t.Errorf("PostgreSQL exposed %d foreign attendance records", count)
			}
			return nil
		}); err != nil {
			t.Fatalf("check PostgreSQL tenant isolation: %v", err)
		}
	})
}

func seedSchoolAttendance(
	t *testing.T, ctx context.Context, pool *db.Pool,
	tenantID, otherTenantID, yearID, termID, classID uuid.UUID,
	actorID, learnerID, revokedID, teacherID uuid.UUID,
) {
	t.Helper()
	tx, err := pool.Inner().Begin(ctx)
	if err != nil {
		t.Fatalf("begin attendance fixture: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	exec := func(stmt string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, stmt, args...); err != nil {
			t.Fatalf("seed attendance fixture: %v", err)
		}
	}
	exec(`INSERT INTO tenants(id, slug, name, preset, lifecycle) VALUES
		($1,$2,'Attendance School','school','active'), ($3,$4,'Other School','school','active')`,
		tenantID, "attendance-"+tenantID.String(), otherTenantID, "attendance-"+otherTenantID.String())
	for _, id := range []uuid.UUID{actorID, learnerID, revokedID, teacherID} {
		exec(`INSERT INTO users(id,email,display_name,password_hash,email_verified) VALUES ($1,$2,'Attendance Fixture','unused',true)`,
			id, "attendance-"+id.String()+"@example.org")
	}
	exec(`INSERT INTO memberships(tenant_id,user_id,role,status) VALUES
		($1,$2,'owner','active'), ($1,$3,'learner','active'), ($1,$4,'learner','revoked'), ($5,$2,'owner','active'),
		($1,$6,'instructor','active')`,
		tenantID, actorID, learnerID, revokedID, otherTenantID, teacherID)
	exec(`INSERT INTO school_academic_years(id,tenant_id,name,starts_at,ends_at,state)
		VALUES ($1,$2,'2026/2027','2026-07-01','2027-06-30','open')`, yearID, tenantID)
	exec(`INSERT INTO school_terms(id,tenant_id,academic_year_id,name,sequence,starts_at,ends_at,state)
		VALUES ($1,$2,$3,'Semester 1',1,'2026-07-10','2026-12-20','active')`, termID, tenantID, yearID)
	exec(`INSERT INTO school_classes(id,tenant_id,term_id,name) VALUES ($1,$2,$3,'7A')`, classID, tenantID, termID)
	exec(`INSERT INTO school_roster_members(id,tenant_id,class_id,user_id,member_role,state) VALUES
		($1,$2,$3,$4,'learner','active'), ($5,$2,$3,$6,'learner','active'), ($7,$2,$3,$8,'teacher','active')`,
		uuid.New(), tenantID, classID, learnerID, uuid.New(), revokedID, uuid.New(), teacherID)
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit attendance fixture: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := pool.Inner().Exec(ctx, `DELETE FROM tenants WHERE id IN ($1,$2)`, tenantID, otherTenantID); err != nil {
			t.Errorf("remove attendance fixtures: %v", err)
		}
		deleteUsers := `DELETE FROM users WHERE id IN ($1,$2,$3,$4)`
		if _, err := pool.Inner().Exec(ctx, deleteUsers,
			actorID, learnerID, revokedID, teacherID); err != nil {
			t.Errorf("remove attendance fixture users: %v", err)
		}
	})
}
