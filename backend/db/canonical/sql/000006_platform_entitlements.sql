-- +goose Up
-- +goose StatementBegin
-- 000006_platform_entitlements — WP02 core: first-party module registry with a
-- dependency DAG, immutable published plan versions (admin-supplied values),
-- tenant subscriptions and add-on activations, tenant branding and custom
-- domain verification state. Forward-only.
--
-- Scope note (ADR-004): payment provider, invoices, dunning and usage ledgers
-- are deliberately absent. Those need a G1 provider/merchant decision and are
-- not invented here. Plan prices and trial lengths are supplied by platform
-- administrators through the API; no price is hardcoded.


-- ---------------------------------------------------------------------------
-- Module registry
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS module_definitions (
  key text PRIMARY KEY,
  name text NOT NULL,
  category text NOT NULL,
  description text NOT NULL DEFAULT '',
  core boolean NOT NULL DEFAULT false,
  status text NOT NULL DEFAULT 'available'
    CHECK (status IN ('enabled', 'available', 'locked')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS module_dependencies (
  module_key text NOT NULL REFERENCES module_definitions(key) ON DELETE CASCADE,
  depends_on_key text NOT NULL REFERENCES module_definitions(key) ON DELETE RESTRICT,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (module_key, depends_on_key),
  CHECK (module_key <> depends_on_key)
);
CREATE INDEX IF NOT EXISTS idx_module_dependencies_dep
  ON module_dependencies (depends_on_key);

-- Reject dependency cycles at write time. Application code also validates the
-- whole graph before publishing a plan version; this trigger protects the
-- table from any other writer.
CREATE OR REPLACE FUNCTION module_dependency_cycle_guard() RETURNS trigger AS $$
DECLARE
  found_cycle boolean;
BEGIN
  WITH RECURSIVE reachable(key) AS (
    SELECT NEW.depends_on_key
    UNION
    SELECT md.depends_on_key
    FROM module_dependencies md
    JOIN reachable r ON md.module_key = r.key
  )
  SELECT EXISTS (SELECT 1 FROM reachable WHERE key = NEW.module_key)
    INTO found_cycle;
  IF found_cycle THEN
    RAISE EXCEPTION 'module dependency cycle: % -> %', NEW.module_key, NEW.depends_on_key;
  END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_module_dependency_cycle ON module_dependencies;
CREATE TRIGGER trg_module_dependency_cycle
  BEFORE INSERT OR UPDATE ON module_dependencies
  FOR EACH ROW EXECUTE FUNCTION module_dependency_cycle_guard();

-- ---------------------------------------------------------------------------
-- Plan catalog. A plan is identified by plan_key; each publishable snapshot is
-- a plan_versions row. Published versions are immutable.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS plan_versions (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  plan_key citext NOT NULL,
  plan_name text NOT NULL,
  version integer NOT NULL CHECK (version > 0),
  status text NOT NULL DEFAULT 'draft'
    CHECK (status IN ('draft', 'published', 'retired')),
  currency text NOT NULL DEFAULT 'IDR' CHECK (char_length(currency) = 3),
  price_month_minor bigint CHECK (price_month_minor IS NULL OR price_month_minor >= 0),
  price_year_minor bigint CHECK (price_year_minor IS NULL OR price_year_minor >= 0),
  trial_days integer CHECK (trial_days IS NULL OR trial_days BETWEEN 0 AND 365),
  effective_at timestamptz,
  published_at timestamptz,
  created_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (plan_key, version)
);
CREATE INDEX IF NOT EXISTS idx_plan_versions_key_status
  ON plan_versions (plan_key, status);

CREATE TABLE IF NOT EXISTS plan_version_modules (
  plan_version_id uuid NOT NULL REFERENCES plan_versions(id) ON DELETE CASCADE,
  module_key text NOT NULL REFERENCES module_definitions(key) ON DELETE RESTRICT,
  PRIMARY KEY (plan_version_id, module_key)
);

CREATE TABLE IF NOT EXISTS plan_version_limits (
  plan_version_id uuid NOT NULL REFERENCES plan_versions(id) ON DELETE CASCADE,
  key text NOT NULL,
  label text NOT NULL,
  limit_value bigint CHECK (limit_value IS NULL OR limit_value >= 0),
  unit text NOT NULL DEFAULT '',
  PRIMARY KEY (plan_version_id, key)
);

-- Published snapshots cannot be rewritten, and child rows cannot be changed
-- after their parent is published. This keeps an invoice/entitlement snapshot
-- honest without any billing provider.
CREATE OR REPLACE FUNCTION plan_version_immutable_guard() RETURNS trigger AS $$
BEGIN
  IF OLD.status = 'published' THEN
    RAISE EXCEPTION 'published plan version % is immutable', OLD.id;
  END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_plan_version_immutable ON plan_versions;
CREATE TRIGGER trg_plan_version_immutable
  BEFORE UPDATE ON plan_versions
  FOR EACH ROW EXECUTE FUNCTION plan_version_immutable_guard();

CREATE OR REPLACE FUNCTION plan_child_immutable_guard() RETURNS trigger AS $$
DECLARE
  parent_id uuid;
  parent_status text;
BEGIN
  IF TG_OP = 'DELETE' THEN
    parent_id := OLD.plan_version_id;
  ELSE
    parent_id := NEW.plan_version_id;
  END IF;
  SELECT status INTO parent_status FROM plan_versions WHERE id = parent_id;
  IF parent_status = 'published' THEN
    RAISE EXCEPTION 'plan version % is published; child rows are immutable', parent_id;
  END IF;
  IF TG_OP = 'DELETE' THEN
    RETURN OLD;
  END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_plan_modules_immutable ON plan_version_modules;
CREATE TRIGGER trg_plan_modules_immutable
  BEFORE INSERT OR UPDATE OR DELETE ON plan_version_modules
  FOR EACH ROW EXECUTE FUNCTION plan_child_immutable_guard();

DROP TRIGGER IF EXISTS trg_plan_limits_immutable ON plan_version_limits;
CREATE TRIGGER trg_plan_limits_immutable
  BEFORE INSERT OR UPDATE OR DELETE ON plan_version_limits
  FOR EACH ROW EXECUTE FUNCTION plan_child_immutable_guard();

-- ---------------------------------------------------------------------------
-- Tenant subscription. No provider reference, invoice or payment state:
-- assigning a plan and recording a trial is the largest honest step without a
-- G1 payment decision.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS tenant_subscriptions (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id uuid NOT NULL UNIQUE REFERENCES tenants(id) ON DELETE CASCADE,
  plan_version_id uuid NOT NULL REFERENCES plan_versions(id) ON DELETE RESTRICT,
  status text NOT NULL DEFAULT 'trialing'
    CHECK (status IN ('trialing', 'active', 'past_due', 'canceled')),
  trial_started_at timestamptz,
  trial_ends_at timestamptz,
  current_period_start timestamptz,
  current_period_end timestamptz,
  cancel_at_period_end boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_tenant_subscriptions_plan
  ON tenant_subscriptions (plan_version_id);

-- ---------------------------------------------------------------------------
-- Add-on / explicit module activation. Deactivation keeps the row (state
-- 'disabled') so history and data references are never removed by a toggle.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS tenant_modules (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  module_key text NOT NULL REFERENCES module_definitions(key) ON DELETE RESTRICT,
  state text NOT NULL DEFAULT 'enabled' CHECK (state IN ('enabled', 'disabled')),
  source text NOT NULL DEFAULT 'addon' CHECK (source IN ('plan', 'addon')),
  activated_by uuid REFERENCES users(id) ON DELETE SET NULL,
  activated_at timestamptz,
  deactivated_at timestamptz,
  reason text NOT NULL DEFAULT '',
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, module_key)
);
CREATE INDEX IF NOT EXISTS idx_tenant_modules_tenant ON tenant_modules (tenant_id);

-- Append-only record of enable/disable/branding/domain/plan changes. Tenant
-- administrators may write within their tenant; the platform can read all.
CREATE TABLE IF NOT EXISTS tenant_change_log (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  area text NOT NULL CHECK (area IN ('module', 'branding', 'domain', 'subscription')),
  action text NOT NULL,
  target text NOT NULL DEFAULT '',
  actor_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
  reason text NOT NULL DEFAULT '',
  detail jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_tenant_change_log_tenant
  ON tenant_change_log (tenant_id, created_at DESC);

-- ---------------------------------------------------------------------------
-- Branding and verified custom domain state.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS tenant_branding (
  tenant_id uuid PRIMARY KEY REFERENCES tenants(id) ON DELETE CASCADE,
  accent text NOT NULL DEFAULT '',
  on_accent text NOT NULL DEFAULT '',
  terminology jsonb NOT NULL DEFAULT '{}'::jsonb,
  locale text NOT NULL DEFAULT 'id' CHECK (locale IN ('id', 'en')),
  time_zone text NOT NULL DEFAULT 'Asia/Jakarta',
  product_name text NOT NULL DEFAULT '',
  updated_by uuid REFERENCES users(id) ON DELETE SET NULL,
  updated_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE tenant_domains ADD COLUMN IF NOT EXISTS verification_token text NOT NULL DEFAULT '';
ALTER TABLE tenant_domains ADD COLUMN IF NOT EXISTS checked_at timestamptz;
ALTER TABLE tenant_domains ADD COLUMN IF NOT EXISTS last_error text NOT NULL DEFAULT '';
ALTER TABLE tenant_domains ADD COLUMN IF NOT EXISTS requested_by uuid REFERENCES users(id) ON DELETE SET NULL;

-- ---------------------------------------------------------------------------
-- RLS: catalog reads for authenticated users, all catalog writes platform-only,
-- tenant tables scoped to the verified tenant context.
-- ---------------------------------------------------------------------------
ALTER TABLE module_definitions ENABLE ROW LEVEL SECURITY;
ALTER TABLE module_dependencies ENABLE ROW LEVEL SECURITY;
ALTER TABLE plan_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE plan_version_modules ENABLE ROW LEVEL SECURITY;
ALTER TABLE plan_version_limits ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenant_subscriptions ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenant_modules ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenant_change_log ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenant_branding ENABLE ROW LEVEL SECURITY;

DO $$
DECLARE
  t text;
  tables text[] := ARRAY[
    'module_definitions', 'module_dependencies', 'plan_versions',
    'plan_version_modules', 'plan_version_limits', 'tenant_subscriptions',
    'tenant_modules', 'tenant_change_log', 'tenant_branding'
  ];
BEGIN
  FOREACH t IN ARRAY tables LOOP
    EXECUTE format('DROP POLICY IF EXISTS %I ON %I', t || '_platform_all', t);
    EXECUTE format(
      'CREATE POLICY %I ON %I USING (nullif(current_setting(''app.platform'', true), '''') = ''1'') WITH CHECK (nullif(current_setting(''app.platform'', true), '''') = ''1'')',
      t || '_platform_all', t);
  END LOOP;
END $$;

-- Any signed-in actor may read the catalog and published plan snapshots so the
-- tenant module screen can render eligibility before choosing a workspace.
DROP POLICY IF EXISTS module_definitions_authenticated_read ON module_definitions;
CREATE POLICY module_definitions_authenticated_read ON module_definitions FOR SELECT
  USING (nullif(current_setting('app.actor_id', true), '') <> '');

DROP POLICY IF EXISTS module_dependencies_authenticated_read ON module_dependencies;
CREATE POLICY module_dependencies_authenticated_read ON module_dependencies FOR SELECT
  USING (nullif(current_setting('app.actor_id', true), '') <> '');

DROP POLICY IF EXISTS plan_versions_authenticated_read ON plan_versions;
CREATE POLICY plan_versions_authenticated_read ON plan_versions FOR SELECT
  USING (status = 'published' AND nullif(current_setting('app.actor_id', true), '') <> '');

DROP POLICY IF EXISTS plan_version_modules_authenticated_read ON plan_version_modules;
CREATE POLICY plan_version_modules_authenticated_read ON plan_version_modules FOR SELECT
  USING (EXISTS (
    SELECT 1 FROM plan_versions pv
    WHERE pv.id = plan_version_id AND pv.status = 'published'
  ) AND nullif(current_setting('app.actor_id', true), '') <> '');

DROP POLICY IF EXISTS plan_version_limits_authenticated_read ON plan_version_limits;
CREATE POLICY plan_version_limits_authenticated_read ON plan_version_limits FOR SELECT
  USING (EXISTS (
    SELECT 1 FROM plan_versions pv
    WHERE pv.id = plan_version_id AND pv.status = 'published'
  ) AND nullif(current_setting('app.actor_id', true), '') <> '');

DROP POLICY IF EXISTS tenant_subscriptions_tenant_access ON tenant_subscriptions;
CREATE POLICY tenant_subscriptions_tenant_access ON tenant_subscriptions
  USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

DROP POLICY IF EXISTS tenant_modules_tenant_access ON tenant_modules;
CREATE POLICY tenant_modules_tenant_access ON tenant_modules
  USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

DROP POLICY IF EXISTS tenant_change_log_tenant_access ON tenant_change_log;
CREATE POLICY tenant_change_log_tenant_access ON tenant_change_log
  USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

DROP POLICY IF EXISTS tenant_branding_tenant_access ON tenant_branding;
CREATE POLICY tenant_branding_tenant_access ON tenant_branding
  USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

DROP POLICY IF EXISTS tenant_domains_tenant_access ON tenant_domains;
CREATE POLICY tenant_domains_tenant_access ON tenant_domains
  USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

-- Platform-specific tenant-domain management (support cases) stays explicit.
DROP POLICY IF EXISTS tenant_domains_platform_access ON tenant_domains;
CREATE POLICY tenant_domains_platform_access ON tenant_domains
  USING (nullif(current_setting('app.platform', true), '') = '1')
  WITH CHECK (nullif(current_setting('app.platform', true), '') = '1');

-- New tables created after 000004 need the runtime grants restated when the
-- migration runs under a role whose default privileges are not inherited.
GRANT SELECT, INSERT, UPDATE, DELETE ON
  module_definitions, module_dependencies, plan_versions, plan_version_modules,
  plan_version_limits, tenant_subscriptions, tenant_modules, tenant_change_log,
  tenant_branding
TO dexotic_app;

-- +goose StatementEnd
