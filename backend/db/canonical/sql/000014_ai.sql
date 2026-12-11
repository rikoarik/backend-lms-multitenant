-- +goose Up
-- +goose StatementBegin
-- 000014_ai — WP09 AI policy, grounded tutor, authoring drafts and usage.
--
-- The AI module never stores provider credentials. A policy row holds the
-- tenant-owned model allowlist, an enabled switch, retention window and
-- non-secret instruction text. Every answered request appends one usage event
-- (tokens and status) and, for the tutor, the citations that grounded it.
--
-- ai_usage_events is append-only: the runtime role only has SELECT/INSERT and a
-- trigger rejects UPDATE/DELETE for every role. Retention deletion is therefore
-- an explicit, audited maintenance operation rather than an application write.
--
-- Limits are never hardcoded here: the application reads the published
-- `ai_messages` plan limit through the entitlements catalog. This migration only
-- stores tenant policy and the metered usage ledger.


CREATE TABLE IF NOT EXISTS ai_policies (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  enabled boolean NOT NULL DEFAULT false,
  -- allowed_models is a JSON array of provider model identifiers. The
  -- application enforces it; the provider adapter receives only an allowed id.
  allowed_models jsonb NOT NULL DEFAULT '[]'::jsonb
    CHECK (jsonb_typeof(allowed_models) = 'array'),
  default_model text NOT NULL DEFAULT '',
  -- retention_days governs how long usage/citation rows may be kept by the
  -- maintenance job. It is not a licence to keep prompts or PII.
  retention_days integer NOT NULL DEFAULT 30
    CHECK (retention_days BETWEEN 1 AND 3650),
  tutor_instructions text NOT NULL DEFAULT '',
  authoring_instructions text NOT NULL DEFAULT '',
  updated_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id)
);

CREATE TABLE IF NOT EXISTS ai_usage_events (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  feature text NOT NULL
    CHECK (feature IN ('tutor', 'course_draft', 'question_draft')),
  model text NOT NULL DEFAULT '',
  status text NOT NULL
    CHECK (status IN ('succeeded', 'refused', 'failed', 'denied')),
  input_tokens integer NOT NULL DEFAULT 0 CHECK (input_tokens >= 0),
  output_tokens integer NOT NULL DEFAULT 0 CHECK (output_tokens >= 0),
  -- correlation_id is the request trace id only. Prompts, answers and user
  -- emails are deliberately not stored in this ledger.
  correlation_id text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);
-- Usage is counted per tenant and billing period.
CREATE INDEX IF NOT EXISTS ai_usage_events_tenant_period_idx
  ON ai_usage_events (tenant_id, created_at DESC);
CREATE INDEX IF NOT EXISTS ai_usage_events_tenant_user_period_idx
  ON ai_usage_events (tenant_id, user_id, created_at DESC);

CREATE OR REPLACE FUNCTION ai_usage_events_append_only()
RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION 'ai_usage_events is append-only';
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS ai_usage_events_no_mutation ON ai_usage_events;
CREATE TRIGGER ai_usage_events_no_mutation
  BEFORE UPDATE OR DELETE ON ai_usage_events
  FOR EACH ROW EXECUTE FUNCTION ai_usage_events_append_only();

CREATE TABLE IF NOT EXISTS ai_citations (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  usage_event_id uuid NOT NULL REFERENCES ai_usage_events(id) ON DELETE CASCADE,
  course_id uuid NOT NULL,
  -- chunk_ref is the retriever's stable reference for the authorized source.
  chunk_ref text NOT NULL,
  source_title text NOT NULL DEFAULT '',
  source_locator text NOT NULL DEFAULT '',
  -- quote is a bounded excerpt from content the retriever already authorized
  -- for this tenant and course. It never holds a user prompt or PII.
  quote text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS ai_citations_tenant_event_idx
  ON ai_citations (tenant_id, usage_event_id);

CREATE TABLE IF NOT EXISTS ai_feedback (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  usage_event_id uuid NOT NULL REFERENCES ai_usage_events(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  helpful boolean NOT NULL,
  comment text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  -- One rating per user per answer; a repeated submission is a conflict.
  UNIQUE (tenant_id, usage_event_id, user_id)
);
CREATE INDEX IF NOT EXISTS ai_feedback_tenant_created_idx
  ON ai_feedback (tenant_id, created_at DESC);

-- ---------------------------------------------------------------------------
-- RLS: tenant scope on every table. Usage and citation rows are additionally
-- scoped by the application; the tenant policy is the outer boundary.
-- ---------------------------------------------------------------------------
DO $$
DECLARE
  t text;
  tables text[] := ARRAY[
    'ai_policies', 'ai_usage_events', 'ai_citations', 'ai_feedback'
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

-- Least privilege. Migration 000004 set default privileges that would otherwise
-- give the runtime role UPDATE/DELETE on new tables, so the append-only ledger
-- is explicitly narrowed. The trigger above is the backstop even for the owner.
GRANT SELECT, INSERT, UPDATE ON ai_policies TO dexotic_app;
GRANT SELECT, INSERT ON ai_usage_events, ai_citations, ai_feedback TO dexotic_app;
REVOKE DELETE ON ai_policies FROM dexotic_app;
REVOKE UPDATE, DELETE ON ai_usage_events, ai_citations FROM dexotic_app;
REVOKE UPDATE, DELETE ON ai_feedback FROM dexotic_app;

-- +goose StatementEnd
