-- +goose Up
-- +goose StatementBegin
-- 000004_auth_runtime_rls — unprivileged runtime role, real auth sessions,
-- password reset, MFA challenge storage and platform/actor RLS policies.
-- Forward-only.
--
-- The API pool connects as the migration role, but every request transaction
-- runs `SET LOCAL ROLE dexotic_app` before touching data. dexotic_app is
-- NOLOGIN, NOSUPERUSER and NOBYPASSRLS, and does not own any table, so the
-- policies below are actually enforced for request traffic.


-- ---------------------------------------------------------------------------
-- Runtime role
-- ---------------------------------------------------------------------------
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'dexotic_app') THEN
    CREATE ROLE dexotic_app NOLOGIN NOSUPERUSER NOBYPASSRLS NOINHERIT;
  END IF;
END $$;

GRANT USAGE ON SCHEMA public TO dexotic_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO dexotic_app;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO dexotic_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO dexotic_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public
  GRANT USAGE, SELECT ON SEQUENCES TO dexotic_app;

-- ---------------------------------------------------------------------------
-- Membership role (denormalized tenant role; role_grants stays the finer
-- grained model but this column is the authoritative membership role for
-- provisional WP01 tenant authorization checks).
-- ---------------------------------------------------------------------------
ALTER TABLE memberships ADD COLUMN IF NOT EXISTS role text NOT NULL DEFAULT 'learner';

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint WHERE conname = 'memberships_role_check'
  ) THEN
    ALTER TABLE memberships ADD CONSTRAINT memberships_role_check CHECK (role IN (
      'owner','admin','branch_admin','instructor','evaluator',
      'learner','guardian','finance','supervisor','moderator'
    ));
  END IF;
END $$;

-- ---------------------------------------------------------------------------
-- Sessions: opaque bearer token hashed at rest plus server-side workspace state.
-- ---------------------------------------------------------------------------
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS token_hash text;
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS last_used_at timestamptz;
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS active_tenant_id uuid REFERENCES tenants(id) ON DELETE SET NULL;
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS active_branch_id text NOT NULL DEFAULT 'all';
ALTER TABLE sessions ADD COLUMN IF NOT EXISTS mode text NOT NULL DEFAULT 'manage';
CREATE UNIQUE INDEX IF NOT EXISTS idx_sessions_token_hash
  ON sessions (token_hash) WHERE token_hash IS NOT NULL;

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conname = 'sessions_mode_check') THEN
    ALTER TABLE sessions ADD CONSTRAINT sessions_mode_check
      CHECK (mode IN ('manage','teach','learn'));
  END IF;
END $$;

-- ---------------------------------------------------------------------------
-- MFA challenge storage (verification flow is deferred; table keeps the shape
-- so a provider-backed step-up can be added without another migration).
-- ---------------------------------------------------------------------------
ALTER TABLE users ADD COLUMN IF NOT EXISTS mfa_enabled boolean NOT NULL DEFAULT false;

CREATE TABLE IF NOT EXISTS mfa_challenges (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  code_hash text NOT NULL,
  attempts integer NOT NULL DEFAULT 0,
  expires_at timestamptz NOT NULL,
  consumed_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_mfa_challenges_user ON mfa_challenges (user_id);

-- ---------------------------------------------------------------------------
-- Password reset: single-use hashed token with expiry.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS password_resets (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  token_hash text NOT NULL UNIQUE,
  expires_at timestamptz NOT NULL,
  used_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_password_resets_user ON password_resets (user_id);

-- ---------------------------------------------------------------------------
-- Platform policies: only server code that explicitly opens a platform-scope
-- transaction sets app.platform = '1'. Never derived from client input.
-- ---------------------------------------------------------------------------
ALTER TABLE users ENABLE ROW LEVEL SECURITY;
ALTER TABLE sessions ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity_links ENABLE ROW LEVEL SECURITY;
ALTER TABLE platform_audit ENABLE ROW LEVEL SECURITY;
ALTER TABLE mfa_challenges ENABLE ROW LEVEL SECURITY;
ALTER TABLE password_resets ENABLE ROW LEVEL SECURITY;
ALTER TABLE outbox ENABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS users_deny_by_default ON users;
DROP POLICY IF EXISTS users_platform_access ON users;
CREATE POLICY users_platform_access ON users
  USING (nullif(current_setting('app.platform', true), '') = '1')
  WITH CHECK (nullif(current_setting('app.platform', true), '') = '1');

DROP POLICY IF EXISTS users_self_access ON users;
CREATE POLICY users_self_access ON users
  USING (id = nullif(current_setting('app.actor_id', true), '')::uuid)
  WITH CHECK (id = nullif(current_setting('app.actor_id', true), '')::uuid);

DROP POLICY IF EXISTS sessions_deny_by_default ON sessions;
DROP POLICY IF EXISTS sessions_platform_access ON sessions;
CREATE POLICY sessions_platform_access ON sessions
  USING (nullif(current_setting('app.platform', true), '') = '1')
  WITH CHECK (nullif(current_setting('app.platform', true), '') = '1');

DROP POLICY IF EXISTS sessions_actor_access ON sessions;
CREATE POLICY sessions_actor_access ON sessions
  USING (user_id = nullif(current_setting('app.actor_id', true), '')::uuid)
  WITH CHECK (user_id = nullif(current_setting('app.actor_id', true), '')::uuid);

DROP POLICY IF EXISTS identity_links_deny_by_default ON identity_links;
DROP POLICY IF EXISTS identity_links_platform_access ON identity_links;
CREATE POLICY identity_links_platform_access ON identity_links
  USING (nullif(current_setting('app.platform', true), '') = '1')
  WITH CHECK (nullif(current_setting('app.platform', true), '') = '1');

DROP POLICY IF EXISTS platform_audit_deny_by_default ON platform_audit;
DROP POLICY IF EXISTS platform_audit_platform_access ON platform_audit;
CREATE POLICY platform_audit_platform_access ON platform_audit
  USING (nullif(current_setting('app.platform', true), '') = '1')
  WITH CHECK (nullif(current_setting('app.platform', true), '') = '1');

DROP POLICY IF EXISTS mfa_challenges_deny_by_default ON mfa_challenges;
CREATE POLICY mfa_challenges_platform_access ON mfa_challenges
  USING (nullif(current_setting('app.platform', true), '') = '1')
  WITH CHECK (nullif(current_setting('app.platform', true), '') = '1');

DROP POLICY IF EXISTS password_resets_deny_by_default ON password_resets;
CREATE POLICY password_resets_platform_access ON password_resets
  USING (nullif(current_setting('app.platform', true), '') = '1')
  WITH CHECK (nullif(current_setting('app.platform', true), '') = '1');

-- Outbox is an internal append-only event log with no client-facing endpoint.
-- The runtime role may write/relay it; tenant payloads still carry tenant_id.
DROP POLICY IF EXISTS outbox_deny_by_default ON outbox;
DROP POLICY IF EXISTS outbox_app_access ON outbox;
CREATE POLICY outbox_app_access ON outbox
  USING (true) WITH CHECK (true);

-- ---------------------------------------------------------------------------
-- Account-scoped reads: a signed-in user may list its own memberships,
-- invitations and tenant rows. Tenant-scoped policies remain the primary guard
-- for all tenant work; these permissive policies only add actor-owned rows.
-- ---------------------------------------------------------------------------
DROP POLICY IF EXISTS memberships_actor_read ON memberships;
CREATE POLICY memberships_actor_read ON memberships FOR SELECT
  USING (user_id = nullif(current_setting('app.actor_id', true), '')::uuid);

DROP POLICY IF EXISTS memberships_platform_write ON memberships;
CREATE POLICY memberships_platform_write ON memberships FOR INSERT
  WITH CHECK (nullif(current_setting('app.platform', true), '') = '1');

DROP POLICY IF EXISTS invitations_actor_read ON invitations;
CREATE POLICY invitations_actor_read ON invitations FOR SELECT
  USING (email = nullif(current_setting('app.actor_email', true), '')::citext);

DROP POLICY IF EXISTS tenants_member_read ON tenants;
CREATE POLICY tenants_member_read ON tenants FOR SELECT
  USING (id IN (
    SELECT m.tenant_id FROM memberships m
    WHERE m.user_id = nullif(current_setting('app.actor_id', true), '')::uuid
  ));

-- Provisioning is a platform-scoped use case: it creates a brand new tenant
-- before any tenant scope can exist. Only platform transactions pass.
DROP POLICY IF EXISTS tenants_platform_write ON tenants;
CREATE POLICY tenants_platform_write ON tenants FOR INSERT
  WITH CHECK (nullif(current_setting('app.platform', true), '') = '1');

DROP POLICY IF EXISTS tenants_platform_read ON tenants;
CREATE POLICY tenants_platform_read ON tenants FOR SELECT
  USING (nullif(current_setting('app.platform', true), '') = '1');

-- Members of a tenant may read the profile rows of that tenant's members.
-- The subquery is limited by the memberships tenant policy, so it can only
-- enumerate users that already belong to the active tenant.
DROP POLICY IF EXISTS users_tenant_member_read ON users;
CREATE POLICY users_tenant_member_read ON users FOR SELECT
  USING (id IN (
    SELECT m.user_id FROM memberships m
    WHERE m.tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
  ));

-- Provisioning creates the first branch in the same platform transaction that
-- creates the tenant.
DROP POLICY IF EXISTS branches_platform_write ON branches;
CREATE POLICY branches_platform_write ON branches FOR INSERT
  WITH CHECK (nullif(current_setting('app.platform', true), '') = '1');

-- +goose StatementEnd
