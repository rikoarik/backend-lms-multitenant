-- +goose Up
-- +goose StatementBegin
-- 000018_integration — WP15 integration & automation (FR-30, FR-31).
--
-- Provisional slice. Secrets are stored as hashes only; plaintext appears once
-- at creation and is never persisted. Webhook deliveries and automation runs
-- are append-only with idempotency guards. CSV jobs run preview (no write)
-- then execute with per-row results. No table here writes into another
-- module; cross-module effects go through application ports.
--
-- SIAKAD scope is basic CSV mapping (prodi/semester/nilai) only; no national
-- PDDikti connector is claimed.


-- ---------------------------------------------------------------------------
-- Service credentials: scoped per tenant, revocable. Secret hash only.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS service_credentials (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  name text NOT NULL,
  scopes text[] NOT NULL DEFAULT '{}',
  secret_hash text NOT NULL,
  revoked_at timestamptz,
  idempotency_key text NOT NULL,
  created_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, idempotency_key),
  UNIQUE (tenant_id, name)
);
CREATE INDEX IF NOT EXISTS service_credentials_tenant_idx ON service_credentials (tenant_id, created_at DESC);

-- ---------------------------------------------------------------------------
-- Webhook endpoints: tenant allowlist URL + event filter + secret hash.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS webhook_endpoints (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  name text NOT NULL,
  url text NOT NULL,
  events text[] NOT NULL DEFAULT '{}',
  secret_hash text NOT NULL,
  status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disabled')),
  idempotency_key text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, idempotency_key),
  UNIQUE (tenant_id, name)
);
CREATE INDEX IF NOT EXISTS webhook_endpoints_tenant_idx ON webhook_endpoints (tenant_id, created_at DESC);

-- ---------------------------------------------------------------------------
-- Webhook deliveries: append-only, idempotent per (tenant, endpoint, event)
-- and per idempotency key. Retry with bounded attempts.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS webhook_deliveries (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  endpoint_id uuid NOT NULL REFERENCES webhook_endpoints(id) ON DELETE CASCADE,
  event_id text NOT NULL,
  event_type text NOT NULL DEFAULT '',
  payload_hash text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'delivered', 'failed')),
  attempt integer NOT NULL DEFAULT 0 CHECK (attempt >= 0),
  next_retry_at timestamptz,
  last_error text NOT NULL DEFAULT '',
  idempotency_key text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, idempotency_key),
  UNIQUE (tenant_id, endpoint_id, event_id)
);
CREATE INDEX IF NOT EXISTS webhook_deliveries_tenant_endpoint_idx ON webhook_deliveries (tenant_id, endpoint_id, created_at DESC);
CREATE INDEX IF NOT EXISTS webhook_deliveries_tenant_status_idx ON webhook_deliveries (tenant_id, status, next_retry_at);

-- ---------------------------------------------------------------------------
-- CSV jobs: import/export with mapping + preview then execute. Partial errors
-- are visible per row in csv_job_rows.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS csv_jobs (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  kind text NOT NULL CHECK (kind IN ('import', 'export')),
  entity text NOT NULL CHECK (entity IN ('users', 'enrollments', 'siakad_grades')),
  mapping jsonb NOT NULL DEFAULT '{}',
  state text NOT NULL DEFAULT 'draft' CHECK (state IN ('draft', 'previewed', 'executing', 'completed', 'failed')),
  total_rows integer NOT NULL DEFAULT 0 CHECK (total_rows >= 0),
  valid_rows integer NOT NULL DEFAULT 0 CHECK (valid_rows >= 0),
  invalid_rows integer NOT NULL DEFAULT 0 CHECK (invalid_rows >= 0),
  applied_rows integer NOT NULL DEFAULT 0 CHECK (applied_rows >= 0),
  error text NOT NULL DEFAULT '',
  idempotency_key text NOT NULL,
  created_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, idempotency_key)
);
CREATE INDEX IF NOT EXISTS csv_jobs_tenant_idx ON csv_jobs (tenant_id, created_at DESC);

CREATE TABLE IF NOT EXISTS csv_job_rows (
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  job_id uuid NOT NULL REFERENCES csv_jobs(id) ON DELETE CASCADE,
  row_no integer NOT NULL CHECK (row_no > 0),
  status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'valid', 'invalid', 'applied', 'failed')),
  error text NOT NULL DEFAULT '',
  data jsonb NOT NULL DEFAULT '{}',
  PRIMARY KEY (job_id, row_no)
);
CREATE INDEX IF NOT EXISTS csv_job_rows_tenant_job_idx ON csv_job_rows (tenant_id, job_id, row_no);

-- ---------------------------------------------------------------------------
-- Automation rules: template per tenant, opt-out aware. Runs are append-only
-- and idempotent per (tenant, rule, event).
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS automation_rules (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  template text NOT NULL CHECK (template IN ('enrollment_reminder', 'due_date_reminder', 'completion_notice', 'certificate_delivery')),
  name text NOT NULL DEFAULT '',
  trigger_event text NOT NULL DEFAULT '',
  filter jsonb NOT NULL DEFAULT '{}',
  action text NOT NULL DEFAULT '',
  enabled boolean NOT NULL DEFAULT false,
  respect_opt_out boolean NOT NULL DEFAULT true,
  idempotency_key text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, idempotency_key)
);
CREATE INDEX IF NOT EXISTS automation_rules_tenant_idx ON automation_rules (tenant_id, created_at DESC);

CREATE TABLE IF NOT EXISTS automation_runs (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  rule_id uuid NOT NULL REFERENCES automation_rules(id) ON DELETE CASCADE,
  event_id text NOT NULL,
  status text NOT NULL DEFAULT 'delivered' CHECK (status IN ('delivered', 'skipped_opt_out', 'skipped_disabled', 'failed')),
  detail text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, rule_id, event_id)
);
CREATE INDEX IF NOT EXISTS automation_runs_tenant_rule_idx ON automation_runs (tenant_id, rule_id, created_at DESC);

-- ---------------------------------------------------------------------------
-- RLS: tenant scope on every table.
-- ---------------------------------------------------------------------------
DO $$
DECLARE
  t text;
  tables text[] := ARRAY[
    'service_credentials', 'webhook_endpoints', 'webhook_deliveries',
    'csv_jobs', 'csv_job_rows', 'automation_rules', 'automation_runs'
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
  service_credentials, webhook_endpoints, webhook_deliveries,
  csv_jobs, csv_job_rows, automation_rules, automation_runs
TO dexotic_app;

-- +goose StatementEnd
