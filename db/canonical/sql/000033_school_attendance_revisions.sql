-- +goose Up
-- +goose StatementBegin
-- Append-only ledger for attendance corrections (decision S3). The current row
-- keeps the latest state; every correction also writes the previous snapshot so
-- a report card can explain what changed and who changed it.
CREATE TABLE school_attendance_revisions (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  attendance_id uuid NOT NULL REFERENCES school_attendance(id) ON DELETE CASCADE,
  class_id uuid NOT NULL REFERENCES school_classes(id) ON DELETE CASCADE,
  learner_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  session_date date NOT NULL,
  previous_state text NOT NULL CHECK (previous_state IN ('present', 'absent', 'late', 'excused')),
  previous_minutes integer NOT NULL CHECK (previous_minutes >= 0),
  previous_source text NOT NULL CHECK (previous_source IN ('manual', 'live')),
  previous_reason text NOT NULL DEFAULT '',
  state text NOT NULL CHECK (state IN ('present', 'absent', 'late', 'excused')),
  minutes integer NOT NULL CHECK (minutes >= 0),
  source text NOT NULL CHECK (source IN ('manual', 'live')),
  reason text NOT NULL CHECK (char_length(btrim(reason)) >= 8),
  actor_user_id uuid NOT NULL REFERENCES users(id),
  occurred_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX school_attendance_revisions_lookup_idx
  ON school_attendance_revisions (tenant_id, attendance_id, occurred_at);

ALTER TABLE school_attendance_revisions ENABLE ROW LEVEL SECURITY;
ALTER TABLE school_attendance_revisions FORCE ROW LEVEL SECURITY;

-- The ledger is append-only by privilege: the runtime role can read and insert,
-- never update or delete. Corrections are evidence, not mutable state.
REVOKE ALL ON school_attendance_revisions FROM PUBLIC, dexotic_app;
GRANT SELECT, INSERT ON school_attendance_revisions TO dexotic_app;

CREATE POLICY school_attendance_revisions_read ON school_attendance_revisions FOR SELECT TO dexotic_app
  USING (
    tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
    AND EXISTS (
      SELECT FROM memberships m
      WHERE m.tenant_id = school_attendance_revisions.tenant_id
        AND m.user_id = nullif(current_setting('app.actor_id', true), '')::uuid
        AND m.status = 'active'
    )
  );

CREATE POLICY school_attendance_revisions_append ON school_attendance_revisions FOR INSERT TO dexotic_app
  WITH CHECK (
    tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
    AND actor_user_id = nullif(current_setting('app.actor_id', true), '')::uuid
    AND EXISTS (
      SELECT FROM memberships m
      WHERE m.tenant_id = school_attendance_revisions.tenant_id
        AND m.user_id = actor_user_id
        AND m.status = 'active'
        AND m.role IN ('owner', 'admin', 'instructor')
    )
  );
-- +goose StatementEnd
