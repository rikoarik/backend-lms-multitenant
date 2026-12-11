//go:build integration

package postgres_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dexotic/dexotic-lms/backend/internal/live/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/live/infrastructure/postgres"
)

const appTestRole = "dexotic_app"

func ensureAppRole(ctx context.Context, pool *pgxpool.Pool, t *testing.T) {
	t.Helper()
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname=$1)`, appTestRole).Scan(&exists); err != nil {
		t.Fatalf("check role: %v", err)
	}
	if !exists {
		if _, err := pool.Exec(ctx, `CREATE ROLE `+appTestRole+` NOLOGIN NOSUPERUSER NOBYPASSRLS`); err != nil {
			t.Fatalf("create role: %v", err)
		}
	}
	for _, stmt := range []string{
		`GRANT USAGE ON SCHEMA public TO ` + appTestRole,
		`GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO ` + appTestRole,
	} {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			t.Fatalf("grant: %v", err)
		}
	}
}

func createTenant(t *testing.T, ctx context.Context, pool *pgxpool.Pool, slug string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO tenants(id,slug,name) VALUES ($1,$2,$3)`, id, slug, slug); err != nil {
		t.Fatalf("create tenant %s: %v", slug, err)
	}
	return id
}

func createUser(t *testing.T, ctx context.Context, pool *pgxpool.Pool, email string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO users(id,email,display_name,password_hash,email_verified)
		VALUES ($1,$2,'Live User','x',true)`, id, email); err != nil {
		t.Fatalf("create user %s: %v", email, err)
	}
	return id
}

// TestLiveRLSTenantIsolationAndDedupe proves every WP08 table is tenant-scoped,
// that a cross-tenant session read is not found, that attendance dedupes and
// that a join token is single-use and that moderation history is append-only.
func TestLiveRLSTenantIsolationAndDedupe(t *testing.T) {
	ctx := context.Background()
	dsn := os.Getenv("LMS_TEST_DATABASE_URL")
	if dsn == "" {
		dsn = "postgres:///dexotic_lms_test?host=/tmp&sslmode=disable"
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Skipf("pg pool: %v", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("pg ping: %v", err)
	}
	ensureAppRole(ctx, pool, t)

	suffix := uuid.NewString()[:8]
	tenantA := createTenant(t, ctx, pool, "live-a-"+suffix)
	tenantB := createTenant(t, ctx, pool, "live-b-"+suffix)
	userB := createUser(t, ctx, pool, "live-b-"+suffix+"@example.com")
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id IN ($1,$2)`, tenantA, tenantB)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userB)
	})

	now := time.Now().UTC()
	sessionB := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO live_sessions
		(id, tenant_id, title, start_at, end_at, timezone, capacity, host_user_id, state)
		VALUES ($1,$2,'Tenant B class',$3,$4,'UTC',10,$5,'scheduled')`,
		sessionB, tenantB, now.Add(time.Hour), now.Add(2*time.Hour), userB); err != nil {
		t.Fatalf("seed session: %v", err)
	}

	// Tenant A scope must not read tenant B rows in any WP08 table.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE `+appTestRole); err != nil {
		t.Fatalf("set role: %v", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenantA.String()); err != nil {
		t.Fatalf("set tenant: %v", err)
	}
	for _, probe := range []struct {
		name  string
		query string
	}{
		{"live_sessions", `SELECT count(*) FROM live_sessions`},
		{"live_join_tokens", `SELECT count(*) FROM live_join_tokens`},
		{"live_participants", `SELECT count(*) FROM live_participants`},
		{"live_consents", `SELECT count(*) FROM live_consents`},
		{"live_attendance_events", `SELECT count(*) FROM live_attendance_events`},
		{"live_recordings", `SELECT count(*) FROM live_recordings`},
		{"live_replay_tokens", `SELECT count(*) FROM live_replay_tokens`},
		{"live_moderation_actions", `SELECT count(*) FROM live_moderation_actions`},
	} {
		var n int
		if err := tx.QueryRow(ctx, probe.query).Scan(&n); err != nil {
			t.Fatalf("%s read: %v", probe.name, err)
		}
		if n != 0 {
			t.Fatalf("%s leaked %d cross-tenant rows, want 0", probe.name, n)
		}
	}
	// The repository cannot fetch another tenant's session either.
	if _, err := postgres.NewFactory().For(tx).Sessions().Get(ctx, tenantA, sessionB); err == nil {
		t.Fatal("cross-tenant session read must be not found")
	}
	// A cross-tenant write is rejected by WITH CHECK.
	if _, err := tx.Exec(ctx, `SAVEPOINT cross_probe`); err != nil {
		t.Fatalf("savepoint: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO live_sessions(id,tenant_id,title,start_at,end_at)
		VALUES ($1,$2,'x',$3,$4)`, uuid.New(), tenantB, now, now.Add(time.Hour)); err == nil {
		t.Fatal("cross-tenant session insert should be rejected")
	}
	if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT cross_probe`); err != nil {
		t.Fatalf("rollback savepoint: %v", err)
	}
	_ = tx.Rollback(ctx)

	// Tenant B scope sees its session and can write deduped attendance.
	tx2, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin 2: %v", err)
	}
	defer func() { _ = tx2.Rollback(ctx) }()
	if _, err := tx2.Exec(ctx, `SET LOCAL ROLE `+appTestRole); err != nil {
		t.Fatalf("set role 2: %v", err)
	}
	if _, err := tx2.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenantB.String()); err != nil {
		t.Fatalf("set tenant 2: %v", err)
	}
	repos := postgres.NewFactory().For(tx2)
	session, err := repos.Sessions().Get(ctx, tenantB, sessionB)
	if err != nil {
		t.Fatalf("tenant B session read: %v", err)
	}
	if session.Title != "Tenant B class" {
		t.Fatalf("title=%q", session.Title)
	}

	participant := &domain.Participant{
		ID: uuid.New(), TenantID: tenantB, SessionID: sessionB, UserID: userB,
		Role: domain.RoleParticipant, State: domain.ParticipantJoined,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := repos.Participants().Upsert(ctx, participant); err != nil {
		t.Fatalf("participant upsert: %v", err)
	}
	event := &domain.AttendanceEvent{
		ID: uuid.New(), TenantID: tenantB, SessionID: sessionB,
		ParticipantID: participant.ID, UserID: userB, Kind: domain.AttendanceHeartbeat,
		MinuteBucket: domain.MinuteBucket(now), OccurredAt: now, CreatedAt: now,
	}
	inserted, err := repos.Attendance().Insert(ctx, event)
	if err != nil || !inserted {
		t.Fatalf("first heartbeat inserted=%v err=%v", inserted, err)
	}
	event.ID = uuid.New()
	inserted, err = repos.Attendance().Insert(ctx, event)
	if err != nil {
		t.Fatalf("second heartbeat: %v", err)
	}
	if inserted {
		t.Fatal("duplicate heartbeat in the same minute must dedupe")
	}
	minutes, err := repos.Attendance().MinutesByParticipant(ctx, tenantB, sessionB)
	if err != nil {
		t.Fatalf("minutes: %v", err)
	}
	if minutes[participant.UserID] != 1 {
		t.Fatalf("minutes=%d want 1 (dedupe)", minutes[participant.UserID])
	}

	// A join token is single-use.
	plain, hash, err := domain.NewOpaqueToken()
	if err != nil {
		t.Fatalf("token: %v", err)
	}
	_ = plain
	if err := repos.JoinTokens().Insert(ctx, &domain.JoinToken{
		ID: uuid.New(), TenantID: tenantB, SessionID: sessionB, UserID: userB,
		Role: domain.RoleParticipant, TokenHash: hash,
		ExpiresAt: now.Add(15 * time.Minute), CreatedAt: now,
	}); err != nil {
		t.Fatalf("join token insert: %v", err)
	}
	if _, err := repos.JoinTokens().Consume(ctx, tenantB, sessionB, userB, hash, now); err != nil {
		t.Fatalf("first consume: %v", err)
	}
	if _, err := repos.JoinTokens().Consume(ctx, tenantB, sessionB, userB, hash, now); err == nil {
		t.Fatal("second consume of a single-use token must fail")
	}
	_ = tx2.Rollback(ctx)

	// Moderation rows are append-only.
	modID := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO live_moderation_actions
		(id,tenant_id,session_id,actor_id,target_user_id,action,reason)
		VALUES ($1,$2,$3,$4,$4,'mute','noise')`, modID, tenantB, sessionB, userB); err != nil {
		t.Fatalf("moderation insert: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE live_moderation_actions SET reason='rewritten' WHERE id=$1`, modID); err == nil {
		t.Fatal("moderation update must be rejected by the append-only trigger")
	}
}
