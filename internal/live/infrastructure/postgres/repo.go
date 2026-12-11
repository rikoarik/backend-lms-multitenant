// Package postgres provides pgx implementations for the live module. Every
// write runs inside the caller's tenant-scoped transaction so RLS applies.
// Recording rows store only a WP03 asset reference; this package never writes
// another module's tables.
package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	liveApp "github.com/dexotic/dexotic-lms/internal/live/application"
	"github.com/dexotic/dexotic-lms/internal/live/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
)

// Factory binds repositories to a scoped executor.
type Factory struct{}

// NewFactory builds the postgres repository factory.
func NewFactory() *Factory { return &Factory{} }

// For returns repositories bound to exec.
func (f *Factory) For(exec db.Executor) liveApp.Repos { return &repos{exec: exec} }

type repos struct{ exec db.Executor }

func (r *repos) Sessions() liveApp.SessionRepo         { return &SessionRepo{exec: r.exec} }
func (r *repos) Participants() liveApp.ParticipantRepo { return &ParticipantRepo{exec: r.exec} }
func (r *repos) JoinTokens() liveApp.JoinTokenRepo     { return &JoinTokenRepo{exec: r.exec} }
func (r *repos) Consents() liveApp.ConsentRepo         { return &ConsentRepo{exec: r.exec} }
func (r *repos) Attendance() liveApp.AttendanceRepo    { return &AttendanceRepo{exec: r.exec} }
func (r *repos) Recordings() liveApp.RecordingRepo     { return &RecordingRepo{exec: r.exec} }
func (r *repos) Replay() liveApp.ReplayTokenRepo       { return &ReplayTokenRepo{exec: r.exec} }
func (r *repos) Moderation() liveApp.ModerationRepo    { return &ModerationRepo{exec: r.exec} }

const zeroUUID = `'00000000-0000-0000-0000-000000000000'::uuid`

const sessionCols = `id, tenant_id, branch_id, offering_id, title, description,
	start_at, end_at, timezone, capacity, recording_enabled,
	COALESCE(host_user_id, ` + zeroUUID + `), state, rtc_provider, rtc_room_id,
	started_at, ended_at, canceled_at, cancel_reason, COALESCE(created_by, ` + zeroUUID + `),
	created_at, updated_at`

// ---------------------------------------------------------------------------
// Sessions
// ---------------------------------------------------------------------------

// SessionRepo persists live sessions.
type SessionRepo struct{ exec db.Executor }

func scanSession(row pgx.Row) (*domain.Session, error) {
	var s domain.Session
	err := row.Scan(&s.ID, &s.TenantID, &s.BranchID, &s.OfferingID, &s.Title, &s.Description,
		&s.StartAt, &s.EndAt, &s.Timezone, &s.Capacity, &s.RecordingEnabled,
		&s.HostUserID, &s.State, &s.RTCProvider, &s.RTCRoomID,
		&s.StartedAt, &s.EndedAt, &s.CanceledAt, &s.CancelReason, &s.CreatedBy,
		&s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		return nil, db.MapError(err, "live session not found")
	}
	return &s, nil
}

// Create inserts a scheduled session.
func (r *SessionRepo) Create(ctx context.Context, s *domain.Session) error {
	tag, err := r.exec.Exec(ctx, `INSERT INTO live_sessions
		(id, tenant_id, branch_id, offering_id, title, description, start_at, end_at,
		 timezone, capacity, recording_enabled, host_user_id, state, rtc_provider,
		 rtc_room_id, started_at, ended_at, canceled_at, cancel_reason, created_by,
		 created_at, updated_at)
		SELECT $1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22
		WHERE ($3::uuid IS NULL OR EXISTS (SELECT FROM branches WHERE tenant_id=$2 AND id=$3))
		  AND ($4::uuid IS NULL OR EXISTS (SELECT FROM course_offerings WHERE tenant_id=$2 AND id=$4))`,
		s.ID, s.TenantID, s.BranchID, s.OfferingID, s.Title, s.Description,
		s.StartAt, s.EndAt, s.Timezone, s.Capacity, s.RecordingEnabled,
		s.HostUserID, s.State, s.RTCProvider, s.RTCRoomID,
		s.StartedAt, s.EndedAt, s.CanceledAt, s.CancelReason, s.CreatedBy,
		s.CreatedAt, s.UpdatedAt)
	if err != nil {
		return db.MapError(err, "failed to schedule live session")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "the branch or offering is not in this workspace")
	}
	return nil
}

// Get returns one tenant-scoped session.
func (r *SessionRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*domain.Session, error) {
	return scanSession(r.exec.QueryRow(ctx, `SELECT `+sessionCols+` FROM live_sessions WHERE tenant_id=$1 AND id=$2`, tenantID, id))
}

// GetForUpdate locks the session row for serialized transitions and capacity.
func (r *SessionRepo) GetForUpdate(ctx context.Context, tenantID, id uuid.UUID) (*domain.Session, error) {
	return scanSession(r.exec.QueryRow(ctx, `SELECT `+sessionCols+` FROM live_sessions WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenantID, id))
}

// List returns sessions ordered by schedule, optionally branch-scoped.
func (r *SessionRepo) List(ctx context.Context, tenantID uuid.UUID, branchID *uuid.UUID) ([]domain.Session, error) {
	query := `SELECT ` + sessionCols + ` FROM live_sessions WHERE tenant_id=$1`
	args := []any{tenantID}
	if branchID != nil {
		query += ` AND branch_id=$2`
		args = append(args, *branchID)
	}
	query += ` ORDER BY start_at DESC, title ASC`
	rows, err := r.exec.Query(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err, "live sessions not found")
	}
	defer rows.Close()
	out := make([]domain.Session, 0, 16)
	for rows.Next() {
		var s domain.Session
		if err := rows.Scan(&s.ID, &s.TenantID, &s.BranchID, &s.OfferingID, &s.Title, &s.Description,
			&s.StartAt, &s.EndAt, &s.Timezone, &s.Capacity, &s.RecordingEnabled,
			&s.HostUserID, &s.State, &s.RTCProvider, &s.RTCRoomID,
			&s.StartedAt, &s.EndedAt, &s.CanceledAt, &s.CancelReason, &s.CreatedBy,
			&s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, db.MapError(err, "live session not found")
		}
		out = append(out, s)
	}
	return out, db.MapError(rows.Err(), "live sessions not found")
}

// Update persists the state machine and room reference.
func (r *SessionRepo) Update(ctx context.Context, s *domain.Session) error {
	tag, err := r.exec.Exec(ctx, `UPDATE live_sessions SET
		branch_id=$3, offering_id=$4, title=$5, description=$6, start_at=$7, end_at=$8,
		timezone=$9, capacity=$10, recording_enabled=$11, host_user_id=$12, state=$13,
		rtc_provider=$14, rtc_room_id=$15, started_at=$16, ended_at=$17, canceled_at=$18,
		cancel_reason=$19, updated_at=$20
		WHERE tenant_id=$1 AND id=$2`,
		s.TenantID, s.ID, s.BranchID, s.OfferingID, s.Title, s.Description,
		s.StartAt, s.EndAt, s.Timezone, s.Capacity, s.RecordingEnabled,
		s.HostUserID, s.State, s.RTCProvider, s.RTCRoomID,
		s.StartedAt, s.EndedAt, s.CanceledAt, s.CancelReason, s.UpdatedAt)
	if err != nil {
		return db.MapError(err, "live session not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "live session not found")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Participants
// ---------------------------------------------------------------------------

// ParticipantRepo persists per-session presence.
type ParticipantRepo struct{ exec db.Executor }

const participantCols = `id, tenant_id, session_id, user_id, role, state,
	joined_at, left_at, last_seen_at, created_at, updated_at`

func scanParticipant(row pgx.Row) (*domain.Participant, error) {
	var p domain.Participant
	err := row.Scan(&p.ID, &p.TenantID, &p.SessionID, &p.UserID, &p.Role, &p.State,
		&p.JoinedAt, &p.LeftAt, &p.LastSeenAt, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, db.MapError(err, "participant not found")
	}
	return &p, nil
}

// Get returns one participant in a session.
func (r *ParticipantRepo) Get(ctx context.Context, tenantID, sessionID, userID uuid.UUID) (*domain.Participant, error) {
	return scanParticipant(r.exec.QueryRow(ctx, `SELECT `+participantCols+`
		FROM live_participants WHERE tenant_id=$1 AND session_id=$2 AND user_id=$3`, tenantID, sessionID, userID))
}

// Upsert writes presence; one row per session and user.
func (r *ParticipantRepo) Upsert(ctx context.Context, p *domain.Participant) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO live_participants (`+participantCols+`)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		ON CONFLICT (session_id, user_id) DO UPDATE SET
			role=EXCLUDED.role, state=EXCLUDED.state, joined_at=EXCLUDED.joined_at,
			left_at=EXCLUDED.left_at, last_seen_at=EXCLUDED.last_seen_at,
			updated_at=EXCLUDED.updated_at`,
		p.ID, p.TenantID, p.SessionID, p.UserID, p.Role, p.State,
		p.JoinedAt, p.LeftAt, p.LastSeenAt, p.CreatedAt, p.UpdatedAt)
	return db.MapError(err, "participant not found")
}

// List returns every participant in the session.
func (r *ParticipantRepo) List(ctx context.Context, tenantID, sessionID uuid.UUID) ([]domain.Participant, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+participantCols+`
		FROM live_participants WHERE tenant_id=$1 AND session_id=$2
		ORDER BY created_at ASC`, tenantID, sessionID)
	if err != nil {
		return nil, db.MapError(err, "participants not found")
	}
	defer rows.Close()
	out := make([]domain.Participant, 0, 16)
	for rows.Next() {
		var p domain.Participant
		if err := rows.Scan(&p.ID, &p.TenantID, &p.SessionID, &p.UserID, &p.Role, &p.State,
			&p.JoinedAt, &p.LeftAt, &p.LastSeenAt, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, db.MapError(err, "participants not found")
		}
		out = append(out, p)
	}
	return out, db.MapError(rows.Err(), "participants not found")
}

// CountJoined is the server-side capacity input.
func (r *ParticipantRepo) CountJoined(ctx context.Context, tenantID, sessionID uuid.UUID) (int, error) {
	var n int
	err := r.exec.QueryRow(ctx, `SELECT count(*) FROM live_participants
		WHERE tenant_id=$1 AND session_id=$2 AND state='joined'`, tenantID, sessionID).Scan(&n)
	return n, db.MapError(err, "participants not found")
}

// LeftAll expires presence when the host ends the session.
func (r *ParticipantRepo) LeftAll(ctx context.Context, tenantID, sessionID uuid.UUID, at time.Time) error {
	_, err := r.exec.Exec(ctx, `UPDATE live_participants SET state='left', left_at=$3, updated_at=$3
		WHERE tenant_id=$1 AND session_id=$2 AND state='joined'`, tenantID, sessionID, at)
	return db.MapError(err, "participants not found")
}

// ---------------------------------------------------------------------------
// Join tokens
// ---------------------------------------------------------------------------

// JoinTokenRepo persists single-use join grants.
type JoinTokenRepo struct{ exec db.Executor }

// Insert stores the hash only.
func (r *JoinTokenRepo) Insert(ctx context.Context, t *domain.JoinToken) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO live_join_tokens
		(id, tenant_id, session_id, user_id, role, token_hash, expires_at, used_at, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		t.ID, t.TenantID, t.SessionID, t.UserID, t.Role, t.TokenHash, t.ExpiresAt, t.UsedAt, t.CreatedAt)
	return db.MapError(err, "join token not found")
}

// Consume marks a token used and returns it only for an exact scope match.
func (r *JoinTokenRepo) Consume(ctx context.Context, tenantID, sessionID, userID uuid.UUID, hash string, now time.Time) (*domain.JoinToken, error) {
	var t domain.JoinToken
	err := r.exec.QueryRow(ctx, `UPDATE live_join_tokens SET used_at=$5
		WHERE tenant_id=$1 AND session_id=$2 AND user_id=$3 AND token_hash=$4
		  AND used_at IS NULL AND expires_at > $5
		RETURNING id, tenant_id, session_id, user_id, role, token_hash, expires_at, used_at, created_at`,
		tenantID, sessionID, userID, hash, now).Scan(
		&t.ID, &t.TenantID, &t.SessionID, &t.UserID, &t.Role, &t.TokenHash, &t.ExpiresAt, &t.UsedAt, &t.CreatedAt)
	if err != nil {
		return nil, db.MapError(err, "join token is invalid, expired or already used")
	}
	return &t, nil
}

// ---------------------------------------------------------------------------
// Consent
// ---------------------------------------------------------------------------

// ConsentRepo persists explicit grants.
type ConsentRepo struct{ exec db.Executor }

const consentCols = `id, tenant_id, session_id, user_id, kind, granted, notice_version, created_at, updated_at`

func scanConsent(row pgx.Row) (*domain.Consent, error) {
	var c domain.Consent
	err := row.Scan(&c.ID, &c.TenantID, &c.SessionID, &c.UserID, &c.Kind, &c.Granted,
		&c.NoticeVersion, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return nil, db.MapError(err, "consent not found")
	}
	return &c, nil
}

// Upsert records the latest decision for one kind.
func (r *ConsentRepo) Upsert(ctx context.Context, c *domain.Consent) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO live_consents (`+consentCols+`)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (session_id, user_id, kind) DO UPDATE SET
			granted=EXCLUDED.granted, notice_version=EXCLUDED.notice_version,
			updated_at=EXCLUDED.updated_at`,
		c.ID, c.TenantID, c.SessionID, c.UserID, c.Kind, c.Granted,
		c.NoticeVersion, c.CreatedAt, c.UpdatedAt)
	return db.MapError(err, "consent not found")
}

// Get returns one consent record.
func (r *ConsentRepo) Get(ctx context.Context, tenantID, sessionID, userID uuid.UUID, kind domain.ConsentKind) (*domain.Consent, error) {
	return scanConsent(r.exec.QueryRow(ctx, `SELECT `+consentCols+`
		FROM live_consents WHERE tenant_id=$1 AND session_id=$2 AND user_id=$3 AND kind=$4`,
		tenantID, sessionID, userID, kind))
}

// ---------------------------------------------------------------------------
// Attendance
// ---------------------------------------------------------------------------

// AttendanceRepo persists deduped presence events.
type AttendanceRepo struct{ exec db.Executor }

const attendanceCols = `id, tenant_id, session_id, participant_id, user_id, kind, minute_bucket, occurred_at, created_at`

// Insert returns false when the same minute bucket already holds this event.
func (r *AttendanceRepo) Insert(ctx context.Context, e *domain.AttendanceEvent) (bool, error) {
	tag, err := r.exec.Exec(ctx, `INSERT INTO live_attendance_events (`+attendanceCols+`)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (session_id, participant_id, kind, minute_bucket) DO NOTHING`,
		e.ID, e.TenantID, e.SessionID, e.ParticipantID, e.UserID, e.Kind,
		e.MinuteBucket, e.OccurredAt, e.CreatedAt)
	if err != nil {
		return false, db.MapError(err, "attendance event not found")
	}
	return tag.RowsAffected() > 0, nil
}

// Recent returns the newest events for the review surface.
func (r *AttendanceRepo) Recent(ctx context.Context, tenantID, sessionID uuid.UUID, limit int) ([]domain.AttendanceEvent, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := r.exec.Query(ctx, `SELECT `+attendanceCols+`
		FROM live_attendance_events WHERE tenant_id=$1 AND session_id=$2
		ORDER BY occurred_at DESC LIMIT $3`, tenantID, sessionID, limit)
	if err != nil {
		return nil, db.MapError(err, "attendance not found")
	}
	defer rows.Close()
	out := make([]domain.AttendanceEvent, 0, limit)
	for rows.Next() {
		var e domain.AttendanceEvent
		if err := rows.Scan(&e.ID, &e.TenantID, &e.SessionID, &e.ParticipantID, &e.UserID,
			&e.Kind, &e.MinuteBucket, &e.OccurredAt, &e.CreatedAt); err != nil {
			return nil, db.MapError(err, "attendance not found")
		}
		out = append(out, e)
	}
	return out, db.MapError(rows.Err(), "attendance not found")
}

// MinutesByParticipant counts distinct active minutes per user. The snapshot
// read model is keyed by user id, so the aggregate must group by user_id even
// though the event row also carries participant_id.
func (r *AttendanceRepo) MinutesByParticipant(ctx context.Context, tenantID, sessionID uuid.UUID) (map[uuid.UUID]int, error) {
	rows, err := r.exec.Query(ctx, `SELECT user_id, count(DISTINCT minute_bucket)
		FROM live_attendance_events
		WHERE tenant_id=$1 AND session_id=$2 AND kind IN ('join','heartbeat','reconnect')
		GROUP BY user_id`, tenantID, sessionID)
	if err != nil {
		return nil, db.MapError(err, "attendance not found")
	}
	defer rows.Close()
	out := map[uuid.UUID]int{}
	for rows.Next() {
		var id uuid.UUID
		var minutes int
		if err := rows.Scan(&id, &minutes); err != nil {
			return nil, db.MapError(err, "attendance not found")
		}
		out[id] = minutes
	}
	return out, db.MapError(rows.Err(), "attendance not found")
}

// ---------------------------------------------------------------------------
// Recordings
// ---------------------------------------------------------------------------

// RecordingRepo stores the WP03 asset reference.
type RecordingRepo struct{ exec db.Executor }

const recordingCols = `id, tenant_id, session_id, asset_id, state, duration_seconds,
	COALESCE(created_by, ` + zeroUUID + `), created_at, updated_at`

func scanRecording(row pgx.Row) (*domain.Recording, error) {
	var rec domain.Recording
	err := row.Scan(&rec.ID, &rec.TenantID, &rec.SessionID, &rec.AssetID, &rec.State,
		&rec.DurationSeconds, &rec.CreatedBy, &rec.CreatedAt, &rec.UpdatedAt)
	if err != nil {
		return nil, db.MapError(err, "recording not found")
	}
	return &rec, nil
}

// Upsert writes the single recording reference for a session.
func (r *RecordingRepo) Upsert(ctx context.Context, rec *domain.Recording) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO live_recordings
		(id, tenant_id, session_id, asset_id, state, duration_seconds, created_by, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (session_id) DO UPDATE SET
			asset_id=EXCLUDED.asset_id, state=EXCLUDED.state,
			duration_seconds=EXCLUDED.duration_seconds, updated_at=EXCLUDED.updated_at`,
		rec.ID, rec.TenantID, rec.SessionID, rec.AssetID, rec.State,
		rec.DurationSeconds, rec.CreatedBy, rec.CreatedAt, rec.UpdatedAt)
	return db.MapError(err, "recording not found")
}

// GetBySession returns the session recording if one exists.
func (r *RecordingRepo) GetBySession(ctx context.Context, tenantID, sessionID uuid.UUID) (*domain.Recording, error) {
	return scanRecording(r.exec.QueryRow(ctx, `SELECT `+recordingCols+`
		FROM live_recordings WHERE tenant_id=$1 AND session_id=$2`, tenantID, sessionID))
}

// ---------------------------------------------------------------------------
// Replay tokens
// ---------------------------------------------------------------------------

// ReplayTokenRepo stores scoped replay grants.
type ReplayTokenRepo struct{ exec db.Executor }

// Insert stores the hash only.
func (r *ReplayTokenRepo) Insert(ctx context.Context, t *domain.ReplayToken) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO live_replay_tokens
		(id, tenant_id, session_id, recording_id, user_id, token_hash, expires_at, revoked_at, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		t.ID, t.TenantID, t.SessionID, t.RecordingID, t.UserID,
		t.TokenHash, t.ExpiresAt, t.RevokedAt, t.CreatedAt)
	return db.MapError(err, "replay token not found")
}

// ---------------------------------------------------------------------------
// Moderation
// ---------------------------------------------------------------------------

// ModerationRepo stores the append-only ledger.
type ModerationRepo struct{ exec db.Executor }

// Insert appends one action. The table trigger rejects updates and deletes.
func (r *ModerationRepo) Insert(ctx context.Context, m *domain.Moderation) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO live_moderation_actions
		(id, tenant_id, session_id, actor_id, target_user_id, action, reason, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		m.ID, m.TenantID, m.SessionID, m.ActorID, m.TargetUserID, m.Action, m.Reason, m.CreatedAt)
	return db.MapError(err, "moderation action not found")
}

// List returns the session ledger newest first.
func (r *ModerationRepo) List(ctx context.Context, tenantID, sessionID uuid.UUID) ([]domain.Moderation, error) {
	rows, err := r.exec.Query(ctx, `SELECT id, tenant_id, session_id,
		COALESCE(actor_id, `+zeroUUID+`), target_user_id, action, reason, created_at
		FROM live_moderation_actions WHERE tenant_id=$1 AND session_id=$2
		ORDER BY created_at DESC`, tenantID, sessionID)
	if err != nil {
		return nil, db.MapError(err, "moderation actions not found")
	}
	defer rows.Close()
	out := make([]domain.Moderation, 0, 16)
	for rows.Next() {
		var m domain.Moderation
		if err := rows.Scan(&m.ID, &m.TenantID, &m.SessionID, &m.ActorID,
			&m.TargetUserID, &m.Action, &m.Reason, &m.CreatedAt); err != nil {
			return nil, db.MapError(err, "moderation actions not found")
		}
		out = append(out, m)
	}
	return out, db.MapError(rows.Err(), "moderation actions not found")
}
