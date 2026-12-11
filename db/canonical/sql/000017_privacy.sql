-- +goose Up
-- +goose StatementBegin
-- 000017_privacy — WP14 privacy, support and incident tables (FR-28).
--
-- Provisional workflow: data-subject requests (export/delete/rectify/
-- guardian-change) with an append-only event history, legal holds that block
-- delete execution, tenant-scoped support tickets with append-only history,
-- cross-module abuse reports with dedupe and appeals, platform-scoped
-- security incidents, and per-tenant retention overrides that may only
-- narrow the provisional defaults while G1 has not decided final policy.
--
-- Nothing here asserts legal compliance (UU PDP, child privacy): deferred to
-- G4. No payment or entitlement history is touched by this package; the Go
-- anonymizer stub is deterministic and a real adapter must still exclude
-- billing tables (BR-T07). No backup storage, mail or push provider is
-- wired; real providers fail closed until G1.
-- Forward-only; no down migration by policy.


-- ---------------------------------------------------------------------------
-- Privacy requests
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS privacy_requests (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  subject_user_id uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  kind text NOT NULL CHECK (kind IN ('export', 'delete', 'rectify', 'guardian-change')),
  state text NOT NULL DEFAULT 'requested'
    CHECK (state IN ('requested', 'verifying', 'in_review', 'executing',
                     'completed', 'rejected', 'blocked_legal_hold')),
  idempotency_key text NOT NULL,
  requested_by uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  verified_at timestamptz,
  verified_by uuid REFERENCES users(id) ON DELETE SET NULL,
  executed_at timestamptz,
  export_job_ref text NOT NULL DEFAULT '',
  note text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, idempotency_key)
);
CREATE INDEX IF NOT EXISTS privacy_requests_tenant_subject_idx
  ON privacy_requests (tenant_id, subject_user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS privacy_requests_tenant_state_idx
  ON privacy_requests (tenant_id, state);

CREATE TABLE IF NOT EXISTS privacy_request_events (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  request_id uuid NOT NULL REFERENCES privacy_requests(id) ON DELETE CASCADE,
  from_state text NOT NULL,
  to_state text NOT NULL,
  actor_id uuid REFERENCES users(id) ON DELETE SET NULL,
  reason text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS privacy_request_events_request_idx
  ON privacy_request_events (request_id, created_at ASC);

CREATE OR REPLACE FUNCTION privacy_request_event_guard() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION 'privacy request history is append-only';
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS privacy_request_events_append_only ON privacy_request_events;
CREATE TRIGGER privacy_request_events_append_only
  BEFORE UPDATE OR DELETE ON privacy_request_events
  FOR EACH ROW EXECUTE FUNCTION privacy_request_event_guard();

-- ---------------------------------------------------------------------------
-- Legal holds: an active tenant-wide or per-user hold blocks delete execution.
-- Revocation keeps the row with a reason; history is never removed.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS privacy_legal_holds (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  scope text NOT NULL CHECK (scope IN ('tenant', 'user')),
  subject_user_id uuid REFERENCES users(id) ON DELETE CASCADE,
  reason text NOT NULL,
  active boolean NOT NULL DEFAULT true,
  created_by uuid REFERENCES users(id) ON DELETE SET NULL,
  revoked_by uuid REFERENCES users(id) ON DELETE SET NULL,
  revoke_reason text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  revoked_at timestamptz,
  CHECK (scope = 'tenant' OR subject_user_id IS NOT NULL)
);
CREATE INDEX IF NOT EXISTS privacy_legal_holds_tenant_active_idx
  ON privacy_legal_holds (tenant_id, active) WHERE active;

-- ---------------------------------------------------------------------------
-- Support tickets (tenant-scoped) with append-only history.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS support_tickets (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  requester_id uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  subject text NOT NULL,
  state text NOT NULL DEFAULT 'open' CHECK (state IN ('open', 'pending', 'closed')),
  idempotency_key text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, idempotency_key)
);
CREATE INDEX IF NOT EXISTS support_tickets_tenant_state_idx
  ON support_tickets (tenant_id, state, updated_at DESC);
CREATE INDEX IF NOT EXISTS support_tickets_tenant_requester_idx
  ON support_tickets (tenant_id, requester_id, created_at DESC);

CREATE TABLE IF NOT EXISTS support_ticket_events (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  ticket_id uuid NOT NULL REFERENCES support_tickets(id) ON DELETE CASCADE,
  kind text NOT NULL CHECK (kind IN ('message', 'internal_note', 'state')),
  body text NOT NULL DEFAULT '',
  from_state text NOT NULL DEFAULT '',
  to_state text NOT NULL DEFAULT '',
  actor_id uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS support_ticket_events_ticket_idx
  ON support_ticket_events (ticket_id, created_at ASC);

CREATE OR REPLACE FUNCTION support_ticket_event_guard() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION 'support ticket history is append-only';
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS support_ticket_events_append_only ON support_ticket_events;
CREATE TRIGGER support_ticket_events_append_only
  BEFORE UPDATE OR DELETE ON support_ticket_events
  FOR EACH ROW EXECUTE FUNCTION support_ticket_event_guard();

-- ---------------------------------------------------------------------------
-- Abuse reports: dedupe per (tenant, reporter, target); appeals reopen the
-- report and are recorded on the row with reason, actor and timestamp.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS abuse_reports (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  reporter_id uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  target_type text NOT NULL CHECK (target_type IN ('post', 'member', 'event')),
  target_id uuid NOT NULL,
  reason_code text NOT NULL,
  note text NOT NULL DEFAULT '',
  state text NOT NULL DEFAULT 'open'
    CHECK (state IN ('open', 'triaged', 'actioned', 'dismissed')),
  action_note text NOT NULL DEFAULT '',
  appeal_count integer NOT NULL DEFAULT 0 CHECK (appeal_count >= 0),
  appeal_reason text NOT NULL DEFAULT '',
  appealed_by uuid REFERENCES users(id) ON DELETE SET NULL,
  appealed_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, reporter_id, target_type, target_id)
);
CREATE INDEX IF NOT EXISTS abuse_reports_tenant_state_idx
  ON abuse_reports (tenant_id, state, created_at DESC);

-- ---------------------------------------------------------------------------
-- Security incidents: platform-scoped, never tenant-writable. A null
-- tenant_id means platform-wide; otherwise the incident references the
-- affected tenant for triage. Break-glass/support access is recorded on the
-- row with reason and actor; tenants have no read access in this build.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS security_incidents (
  id uuid PRIMARY KEY,
  tenant_id uuid REFERENCES tenants(id) ON DELETE SET NULL,
  title text NOT NULL,
  severity text NOT NULL CHECK (severity IN ('low', 'medium', 'high', 'critical')),
  state text NOT NULL DEFAULT 'open'
    CHECK (state IN ('open', 'contained', 'resolved')),
  summary text NOT NULL DEFAULT '',
  access_reason text NOT NULL DEFAULT '',
  access_by uuid REFERENCES users(id) ON DELETE SET NULL,
  accessed_at timestamptz,
  created_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS security_incidents_state_idx
  ON security_incidents (state, created_at DESC);

-- ---------------------------------------------------------------------------
-- Retention overrides: one row per (tenant, category) that narrows the
-- provisional default. Absence of a row means the domain default applies.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS retention_policies (
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  data_category text NOT NULL
    CHECK (data_category IN ('ai_chat', 'recording', 'export_artifact', 'audit')),
  retention_days integer NOT NULL CHECK (retention_days > 0),
  updated_by uuid REFERENCES users(id) ON DELETE SET NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, data_category)
);

-- ---------------------------------------------------------------------------
-- RLS: tenant scope on every tenant table, platform-only on incidents.
-- ---------------------------------------------------------------------------
ALTER TABLE privacy_requests ENABLE ROW LEVEL SECURITY;
ALTER TABLE privacy_request_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE privacy_legal_holds ENABLE ROW LEVEL SECURITY;
ALTER TABLE support_tickets ENABLE ROW LEVEL SECURITY;
ALTER TABLE support_ticket_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE abuse_reports ENABLE ROW LEVEL SECURITY;
ALTER TABLE security_incidents ENABLE ROW LEVEL SECURITY;
ALTER TABLE retention_policies ENABLE ROW LEVEL SECURITY;

DO $$
DECLARE
  t text;
  tables text[] := ARRAY[
    'privacy_requests', 'privacy_request_events', 'privacy_legal_holds',
    'support_tickets', 'support_ticket_events', 'abuse_reports',
    'retention_policies'
  ];
BEGIN
  FOREACH t IN ARRAY tables LOOP
    EXECUTE format('DROP POLICY IF EXISTS %I ON %I', t || '_tenant_access', t);
    EXECUTE format(
      'CREATE POLICY %I ON %I USING (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid) WITH CHECK (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid)',
      t || '_tenant_access', t);
  END LOOP;
END $$;

-- Incidents are platform-operated only; tenant scope never matches.
DROP POLICY IF EXISTS security_incidents_platform_only ON security_incidents;
CREATE POLICY security_incidents_platform_only ON security_incidents
  USING (nullif(current_setting('app.platform', true), '') = '1')
  WITH CHECK (nullif(current_setting('app.platform', true), '') = '1');

GRANT SELECT, INSERT, UPDATE, DELETE ON
  privacy_requests, privacy_request_events, privacy_legal_holds,
  support_tickets, support_ticket_events, abuse_reports,
  security_incidents, retention_policies
TO dexotic_app;

-- +goose StatementEnd
