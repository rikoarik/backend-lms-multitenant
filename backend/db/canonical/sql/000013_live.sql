-- +goose Up
-- +goose StatementBegin
-- 000013_live — WP08 internal live learning (FR-16).
--
-- Scheduling, join tokens, consent, participants, attendance, recordings,
-- replay tokens and append-only moderation. No media bytes are stored here:
-- a recording row references a WP03 media asset and is attached through the
-- RecordingSink port, never by writing media tables directly.
--
-- Session state is persisted but always re-derived server-side from host
-- actions and the clock. Join and replay tokens store only a hash; the opaque
-- plaintext is returned once. Real RTC/SFU and playback providers remain
-- vendor-blocked (G1); the local provider stub is deterministic for tests.
--
-- Forward-only. Every table is tenant-scoped through RLS with grants for the
-- unprivileged runtime role, so request traffic cannot bypass the policy.


-- ---------------------------------------------------------------------------
-- Sessions
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS live_sessions (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  branch_id uuid REFERENCES branches(id) ON DELETE SET NULL,
  offering_id uuid REFERENCES course_offerings(id) ON DELETE SET NULL,
  title text NOT NULL,
  description text NOT NULL DEFAULT '',
  start_at timestamptz NOT NULL,
  end_at timestamptz NOT NULL,
  timezone text NOT NULL DEFAULT 'UTC',
  capacity integer NOT NULL DEFAULT 0 CHECK (capacity >= 0),
  recording_enabled boolean NOT NULL DEFAULT false,
  host_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
  state text NOT NULL DEFAULT 'scheduled'
    CHECK (state IN ('scheduled', 'live', 'closed', 'canceled')),
  rtc_provider text NOT NULL DEFAULT '',
  rtc_room_id text NOT NULL DEFAULT '',
  started_at timestamptz,
  ended_at timestamptz,
  canceled_at timestamptz,
  cancel_reason text NOT NULL DEFAULT '',
  created_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CHECK (end_at > start_at)
);
CREATE INDEX IF NOT EXISTS live_sessions_tenant_start_idx
  ON live_sessions (tenant_id, start_at);
CREATE INDEX IF NOT EXISTS live_sessions_tenant_state_idx
  ON live_sessions (tenant_id, state, start_at);
CREATE INDEX IF NOT EXISTS live_sessions_branch_idx
  ON live_sessions (tenant_id, branch_id);
CREATE INDEX IF NOT EXISTS live_sessions_offering_idx
  ON live_sessions (tenant_id, offering_id);
CREATE INDEX IF NOT EXISTS live_sessions_host_idx
  ON live_sessions (tenant_id, host_user_id);

-- ---------------------------------------------------------------------------
-- Join tokens: scoped to session + user + role with a hard expiry. Single-use
-- is enforced by the consuming UPDATE (used_at IS NULL) and a unique hash.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS live_join_tokens (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  session_id uuid NOT NULL REFERENCES live_sessions(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  role text NOT NULL DEFAULT 'participant'
    CHECK (role IN ('host', 'moderator', 'participant')),
  token_hash text NOT NULL UNIQUE,
  expires_at timestamptz NOT NULL,
  used_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS live_join_tokens_session_idx
  ON live_join_tokens (tenant_id, session_id);
CREATE INDEX IF NOT EXISTS live_join_tokens_user_idx
  ON live_join_tokens (session_id, user_id);

-- ---------------------------------------------------------------------------
-- Participants: one row per session per user. Capacity counts joined rows.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS live_participants (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  session_id uuid NOT NULL REFERENCES live_sessions(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  role text NOT NULL DEFAULT 'participant'
    CHECK (role IN ('host', 'moderator', 'participant')),
  state text NOT NULL DEFAULT 'invited'
    CHECK (state IN ('invited', 'joined', 'left', 'removed')),
  joined_at timestamptz,
  left_at timestamptz,
  last_seen_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (session_id, user_id)
);
CREATE INDEX IF NOT EXISTS live_participants_tenant_state_idx
  ON live_participants (tenant_id, session_id, state);

-- ---------------------------------------------------------------------------
-- Consent: participation notice and recording consent are separate grants.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS live_consents (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  session_id uuid NOT NULL REFERENCES live_sessions(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  kind text NOT NULL CHECK (kind IN ('participation', 'recording')),
  granted boolean NOT NULL DEFAULT false,
  notice_version text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (session_id, user_id, kind)
);

-- ---------------------------------------------------------------------------
-- Attendance: deduped per participant, kind and minute bucket. Counting the
-- distinct participant and distinct buckets prevents double-counting a
-- heartbeat storm as attendance.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS live_attendance_events (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  session_id uuid NOT NULL REFERENCES live_sessions(id) ON DELETE CASCADE,
  participant_id uuid NOT NULL REFERENCES live_participants(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  kind text NOT NULL CHECK (kind IN ('join', 'heartbeat', 'leave', 'reconnect')),
  minute_bucket timestamptz NOT NULL,
  occurred_at timestamptz NOT NULL DEFAULT now(),
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (session_id, participant_id, kind, minute_bucket)
);
CREATE INDEX IF NOT EXISTS live_attendance_tenant_time_idx
  ON live_attendance_events (tenant_id, session_id, occurred_at DESC);

-- ---------------------------------------------------------------------------
-- Recordings: reference only. The asset itself belongs to WP03 media and is
-- attached through the RecordingSink port.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS live_recordings (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  session_id uuid NOT NULL REFERENCES live_sessions(id) ON DELETE CASCADE,
  asset_id uuid NOT NULL REFERENCES media_assets(id) ON DELETE CASCADE,
  state text NOT NULL DEFAULT 'processing'
    CHECK (state IN ('processing', 'ready', 'failed')),
  duration_seconds integer NOT NULL DEFAULT 0 CHECK (duration_seconds >= 0),
  created_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (session_id)
);
CREATE INDEX IF NOT EXISTS live_recordings_asset_idx
  ON live_recordings (tenant_id, asset_id);

-- ---------------------------------------------------------------------------
-- Replay tokens: scoped to recording + user with expiry and revocation.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS live_replay_tokens (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  session_id uuid NOT NULL REFERENCES live_sessions(id) ON DELETE CASCADE,
  recording_id uuid NOT NULL REFERENCES live_recordings(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  token_hash text NOT NULL UNIQUE,
  expires_at timestamptz NOT NULL,
  revoked_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS live_replay_tokens_session_idx
  ON live_replay_tokens (tenant_id, session_id);
CREATE INDEX IF NOT EXISTS live_replay_tokens_user_idx
  ON live_replay_tokens (recording_id, user_id);

-- ---------------------------------------------------------------------------
-- Moderation: append-only ledger. Every action carries a caller reason.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS live_moderation_actions (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  session_id uuid NOT NULL REFERENCES live_sessions(id) ON DELETE CASCADE,
  actor_id uuid REFERENCES users(id) ON DELETE SET NULL,
  target_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
  action text NOT NULL
    CHECK (action IN ('mute', 'unmute', 'remove', 'restore', 'chat_disable', 'chat_enable')),
  reason text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS live_moderation_session_idx
  ON live_moderation_actions (tenant_id, session_id, created_at DESC);

-- Moderation history must never be rewritten.
CREATE OR REPLACE FUNCTION live_moderation_guard() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION 'live moderation actions are append-only';
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS live_moderation_actions_append_only ON live_moderation_actions;
CREATE TRIGGER live_moderation_actions_append_only
  BEFORE UPDATE OR DELETE ON live_moderation_actions
  FOR EACH ROW EXECUTE FUNCTION live_moderation_guard();

-- ---------------------------------------------------------------------------
-- RLS: tenant scope on every table.
-- ---------------------------------------------------------------------------
DO $$
DECLARE
  t text;
  tables text[] := ARRAY[
    'live_sessions', 'live_join_tokens', 'live_participants', 'live_consents',
    'live_attendance_events', 'live_recordings', 'live_replay_tokens',
    'live_moderation_actions'
  ];
BEGIN
  FOREACH t IN ARRAY tables LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('DROP POLICY IF EXISTS %I ON %I', t || '_tenant_access', t);
    EXECUTE format(
      'CREATE POLICY %I ON %I USING (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid) WITH CHECK (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid)',
      t || '_tenant_access', t);
  END LOOP;
END $$;

GRANT SELECT, INSERT, UPDATE, DELETE ON
  live_sessions, live_join_tokens, live_participants, live_consents,
  live_attendance_events, live_recordings, live_replay_tokens,
  live_moderation_actions
TO dexotic_app;

-- +goose StatementEnd
