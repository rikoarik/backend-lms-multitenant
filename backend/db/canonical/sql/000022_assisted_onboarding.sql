-- +goose Up
-- +goose StatementBegin
-- 000020_assisted_onboarding — ON-03 assisted onboarding (platform support).
--
-- Assisted onboarding is a platform-support operation, not a tenant operation:
-- a platform operator opens a case that carries the customer name, the target
-- tenant slug, the imported roster preview and the provisioning state. The
-- case table is platform-scoped (RLS platform only); no tenant role can read
-- it. Creating a case does NOT create a tenant: no provisioning worker exists
-- in this release, so the case stays `queued` and says so (ADR-003 style
-- provisional behaviour, recorded in the team report).
--
-- Forward-only: no existing migration is edited.


-- Human-readable case reference (SUP-000001). A sequence keeps the reference
-- stable and collision-free without scanning the table for a maximum.
CREATE SEQUENCE IF NOT EXISTS onboarding_case_ref_seq START 1;

CREATE TABLE IF NOT EXISTS onboarding_cases (
  id uuid PRIMARY KEY,
  case_ref text NOT NULL UNIQUE
    DEFAULT ('SUP-' || lpad(nextval('onboarding_case_ref_seq')::text, 6, '0')),
  customer_name text NOT NULL,
  target_tenant_slug citext NOT NULL,
  preset text NOT NULL,
  assigned_to text NOT NULL,
  assigned_user_id uuid NULL REFERENCES users(id) ON DELETE SET NULL,
  status text NOT NULL DEFAULT 'queued'
    CHECK (status IN ('queued', 'running', 'succeeded', 'failed', 'needs_attention')),
  status_reason text NOT NULL DEFAULT '',
  -- The roster preview is stored so a support operator can reopen the case
  -- without re-uploading the file. Only the parsed projection is stored, never
  -- the raw upload, and the event log never repeats row content.
  csv_file_name text NOT NULL,
  csv_columns text[] NOT NULL DEFAULT '{}',
  csv_rows jsonb NOT NULL DEFAULT '[]'::jsonb,
  csv_issues jsonb NOT NULL DEFAULT '[]'::jsonb,
  csv_summary jsonb NOT NULL DEFAULT '{}'::jsonb,
  provisioning_id uuid NOT NULL,
  -- Steps are persisted exactly as reported; this release never writes a step
  -- as done because no provisioning worker runs.
  provisioning_steps jsonb NOT NULL DEFAULT '[]'::jsonb,
  provisioning_started_at timestamptz NULL,
  provisioning_finished_at timestamptz NULL,
  created_by uuid NULL REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS onboarding_cases_created_idx
  ON onboarding_cases (created_at DESC);
CREATE INDEX IF NOT EXISTS onboarding_cases_status_idx
  ON onboarding_cases (status, created_at DESC);

-- One open case per target tenant: a double-submitted form must not create two
-- competing cases for the same workspace.
CREATE UNIQUE INDEX IF NOT EXISTS onboarding_cases_open_target_idx
  ON onboarding_cases (target_tenant_slug)
  WHERE status IN ('queued', 'running', 'needs_attention');

CREATE TABLE IF NOT EXISTS onboarding_case_events (
  id uuid PRIMARY KEY,
  case_id uuid NOT NULL REFERENCES onboarding_cases(id) ON DELETE CASCADE,
  actor_user_id uuid NULL REFERENCES users(id) ON DELETE SET NULL,
  actor_label text NOT NULL DEFAULT '',
  action text NOT NULL,
  target text NOT NULL DEFAULT '',
  reason text NOT NULL DEFAULT '',
  scope text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS onboarding_case_events_case_idx
  ON onboarding_case_events (case_id, created_at);

ALTER TABLE onboarding_cases ENABLE ROW LEVEL SECURITY;
ALTER TABLE onboarding_case_events ENABLE ROW LEVEL SECURITY;

-- Platform scope only: the GUC is set by server code, never by client input.
DROP POLICY IF EXISTS onboarding_cases_platform_only ON onboarding_cases;
CREATE POLICY onboarding_cases_platform_only ON onboarding_cases
  USING (nullif(current_setting('app.platform', true), '') = '1')
  WITH CHECK (nullif(current_setting('app.platform', true), '') = '1');

DROP POLICY IF EXISTS onboarding_case_events_platform_only ON onboarding_case_events;
CREATE POLICY onboarding_case_events_platform_only ON onboarding_case_events
  USING (nullif(current_setting('app.platform', true), '') = '1')
  WITH CHECK (nullif(current_setting('app.platform', true), '') = '1');

GRANT SELECT, INSERT, UPDATE, DELETE ON onboarding_cases, onboarding_case_events TO dexotic_app;
GRANT USAGE, SELECT ON SEQUENCE onboarding_case_ref_seq TO dexotic_app;

-- +goose StatementEnd
