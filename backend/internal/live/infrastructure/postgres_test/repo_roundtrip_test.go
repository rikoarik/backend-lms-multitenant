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

// TestLiveRepositoriesRoundTrip exercises every WP08 repository method against
// the real schema as dexotic_app inside a tenant-scoped transaction. It catches
// SQL/scan drift that the in-memory transport fake cannot.
func TestLiveRepositoriesRoundTrip(t *testing.T) {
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
	tenantID := createTenant(t, ctx, pool, "live-rt-"+suffix)
	userID := createUser(t, ctx, pool, "live-rt-"+suffix+"@example.com")
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id=$1`, tenantID)
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})

	now := time.Now().UTC().Truncate(time.Second)
	assetID := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO media_assets(id,tenant_id,name,kind,state)
		VALUES ($1,$2,'Existing recording','video','ready')`, assetID, tenantID); err != nil {
		t.Fatalf("seed media asset: %v", err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SET LOCAL ROLE `+appTestRole); err != nil {
		t.Fatalf("set role: %v", err)
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, tenantID.String()); err != nil {
		t.Fatalf("set tenant: %v", err)
	}
	repos := postgres.NewFactory().For(tx)

	// Sessions: create, read, lock-read, list, update.
	session := &domain.Session{
		ID: uuid.New(), TenantID: tenantID, Title: "Round trip", Description: "desc",
		StartAt: now, EndAt: now.Add(time.Hour), Timezone: "UTC", Capacity: 2,
		RecordingEnabled: true, HostUserID: userID, State: domain.StateScheduled,
		CreatedBy: userID, CreatedAt: now, UpdatedAt: now,
	}
	if err := repos.Sessions().Create(ctx, session); err != nil {
		t.Fatalf("session create: %v", err)
	}
	got, err := repos.Sessions().Get(ctx, tenantID, session.ID)
	if err != nil {
		t.Fatalf("session get: %v", err)
	}
	if got.Title != "Round trip" || !got.RecordingEnabled {
		t.Fatalf("session round trip lost fields: %+v", got)
	}
	locked, err := repos.Sessions().GetForUpdate(ctx, tenantID, session.ID)
	if err != nil {
		t.Fatalf("session get for update: %v", err)
	}
	locked.State = domain.StateLive
	startedAt := now
	locked.StartedAt = &startedAt
	locked.RTCRoomID = "room-round-trip"
	locked.RTCProvider = "local-stub"
	locked.UpdatedAt = now
	if err := repos.Sessions().Update(ctx, locked); err != nil {
		t.Fatalf("session update: %v", err)
	}
	list, err := repos.Sessions().List(ctx, tenantID, nil)
	if err != nil {
		t.Fatalf("session list: %v", err)
	}
	if len(list) != 1 || list[0].RTCRoomID != "room-round-trip" {
		t.Fatalf("session list: %+v", list)
	}

	// Consent: upsert then read; a second upsert replaces the decision.
	consent := &domain.Consent{
		ID: uuid.New(), TenantID: tenantID, SessionID: session.ID, UserID: userID,
		Kind: domain.ConsentParticipation, Granted: true, NoticeVersion: "2026-12",
		CreatedAt: now, UpdatedAt: now,
	}
	if err := repos.Consents().Upsert(ctx, consent); err != nil {
		t.Fatalf("consent upsert: %v", err)
	}
	consent.Granted = false
	consent.UpdatedAt = now.Add(time.Minute)
	if err := repos.Consents().Upsert(ctx, consent); err != nil {
		t.Fatalf("consent re-upsert: %v", err)
	}
	readConsent, err := repos.Consents().Get(ctx, tenantID, session.ID, userID, domain.ConsentParticipation)
	if err != nil {
		t.Fatalf("consent get: %v", err)
	}
	if readConsent.Granted {
		t.Fatal("consent upsert did not replace the decision")
	}

	// Participants: upsert, read, count, list, release all.
	participant := &domain.Participant{
		ID: uuid.New(), TenantID: tenantID, SessionID: session.ID, UserID: userID,
		Role: domain.RoleParticipant, State: domain.ParticipantJoined,
		JoinedAt: &startedAt, LastSeenAt: &startedAt, CreatedAt: now, UpdatedAt: now,
	}
	if err := repos.Participants().Upsert(ctx, participant); err != nil {
		t.Fatalf("participant upsert: %v", err)
	}
	readParticipant, err := repos.Participants().Get(ctx, tenantID, session.ID, userID)
	if err != nil {
		t.Fatalf("participant get: %v", err)
	}
	if readParticipant.State != domain.ParticipantJoined {
		t.Fatalf("participant state=%s", readParticipant.State)
	}
	joined, err := repos.Participants().CountJoined(ctx, tenantID, session.ID)
	if err != nil || joined != 1 {
		t.Fatalf("count joined=%d err=%v", joined, err)
	}
	people, err := repos.Participants().List(ctx, tenantID, session.ID)
	if err != nil || len(people) != 1 {
		t.Fatalf("participant list=%d err=%v", len(people), err)
	}
	if err := repos.Participants().LeftAll(ctx, tenantID, session.ID, now.Add(time.Minute)); err != nil {
		t.Fatalf("left all: %v", err)
	}
	joined, err = repos.Participants().CountJoined(ctx, tenantID, session.ID)
	if err != nil || joined != 0 {
		t.Fatalf("count joined after left all=%d err=%v", joined, err)
	}

	// Attendance: insert dedupes, recent reads, minutes aggregate.
	event := &domain.AttendanceEvent{
		ID: uuid.New(), TenantID: tenantID, SessionID: session.ID,
		ParticipantID: participant.ID, UserID: userID, Kind: domain.AttendanceHeartbeat,
		MinuteBucket: domain.MinuteBucket(now), OccurredAt: now, CreatedAt: now,
	}
	inserted, err := repos.Attendance().Insert(ctx, event)
	if err != nil || !inserted {
		t.Fatalf("attendance first=%v err=%v", inserted, err)
	}
	event.ID = uuid.New()
	inserted, err = repos.Attendance().Insert(ctx, event)
	if err != nil || inserted {
		t.Fatalf("attendance duplicate inserted=%v err=%v", inserted, err)
	}
	recent, err := repos.Attendance().Recent(ctx, tenantID, session.ID, 10)
	if err != nil || len(recent) != 1 {
		t.Fatalf("attendance recent=%d err=%v", len(recent), err)
	}
	minutes, err := repos.Attendance().MinutesByParticipant(ctx, tenantID, session.ID)
	if err != nil || minutes[participant.UserID] != 1 {
		t.Fatalf("attendance minutes=%v err=%v", minutes, err)
	}

	// Recordings: upsert then read; one row per session.
	recording := &domain.Recording{
		ID: uuid.New(), TenantID: tenantID, SessionID: session.ID, AssetID: assetID,
		State: domain.RecordingReady, DurationSeconds: 120,
		CreatedBy: userID, CreatedAt: now, UpdatedAt: now,
	}
	if err := repos.Recordings().Upsert(ctx, recording); err != nil {
		t.Fatalf("recording upsert: %v", err)
	}
	readRecording, err := repos.Recordings().GetBySession(ctx, tenantID, session.ID)
	if err != nil {
		t.Fatalf("recording get: %v", err)
	}
	if readRecording.AssetID != assetID || readRecording.DurationSeconds != 120 {
		t.Fatalf("recording round trip: %+v", readRecording)
	}

	// Replay tokens: insert a scoped grant.
	_, hash, err := domain.NewOpaqueToken()
	if err != nil {
		t.Fatalf("token: %v", err)
	}
	replay := &domain.ReplayToken{
		ID: uuid.New(), TenantID: tenantID, SessionID: session.ID,
		RecordingID: recording.ID, UserID: userID, TokenHash: hash,
		ExpiresAt: now.Add(time.Hour), CreatedAt: now,
	}
	if err := repos.Replay().Insert(ctx, replay); err != nil {
		t.Fatalf("replay insert: %v", err)
	}

	// Moderation: append with and without a target, then read the ledger.
	if err := repos.Moderation().Insert(ctx, &domain.Moderation{
		ID: uuid.New(), TenantID: tenantID, SessionID: session.ID, ActorID: userID,
		Action: domain.ModerationChatDisable, Reason: "exam in progress", CreatedAt: now,
	}); err != nil {
		t.Fatalf("moderation insert (no target): %v", err)
	}
	target := userID
	if err := repos.Moderation().Insert(ctx, &domain.Moderation{
		ID: uuid.New(), TenantID: tenantID, SessionID: session.ID, ActorID: userID,
		TargetUserID: &target, Action: domain.ModerationMute, Reason: "noise",
		CreatedAt: now.Add(time.Second),
	}); err != nil {
		t.Fatalf("moderation insert (target): %v", err)
	}
	ledger, err := repos.Moderation().List(ctx, tenantID, session.ID)
	if err != nil {
		t.Fatalf("moderation list: %v", err)
	}
	if len(ledger) != 2 {
		t.Fatalf("moderation list len=%d", len(ledger))
	}
	nullTargets := 0
	for _, m := range ledger {
		if m.TargetUserID == nil {
			nullTargets++
		}
	}
	if nullTargets != 1 {
		t.Fatalf("moderation nullable target scan failed: %+v", ledger)
	}
}
