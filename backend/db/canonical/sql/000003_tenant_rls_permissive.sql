-- +goose Up
-- +goose StatementBegin
-- 000003_tenant_rls_permissive — replace deny-by-default with tenant-scoped isolation
-- Forward-only. Every tenant-scoped table resolves access from app.tenant_id, which is
-- set transaction-locally by the runtime connection (see internal/shared/db.WithTenant).
-- When app.tenant_id is unset or empty, nullif() yields NULL and the comparison matches
-- nothing: deny-by-default is preserved instead of silently allowing access.


-- group_members is the only tenant-scoped table without a tenant_id column; derive it
-- from groups so the same policy shape applies everywhere.
ALTER TABLE group_members
  ADD COLUMN IF NOT EXISTS tenant_id uuid REFERENCES tenants(id) ON DELETE CASCADE;

UPDATE group_members gm
   SET tenant_id = g.tenant_id
  FROM groups g
 WHERE gm.group_id = g.id
   AND gm.tenant_id IS DISTINCT FROM g.tenant_id;

ALTER TABLE group_members ALTER COLUMN tenant_id SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_group_members_tenant ON group_members (tenant_id);

DO $$
DECLARE
  t text;
  tables text[] := ARRAY[
    'branches','departments','groups','group_members','roles','role_grants',
    'guardian_links','consent_records','memberships','invitations','tenant_domains'
  ];
BEGIN
  FOREACH t IN ARRAY tables LOOP
    EXECUTE format('DROP POLICY IF EXISTS %I ON %I', t || '_deny_by_default', t);
    EXECUTE format('DROP POLICY IF EXISTS %I ON %I', t || '_tenant_isolation', t);
    EXECUTE format(
      'CREATE POLICY %I ON %I USING (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid) WITH CHECK (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid)',
      t || '_tenant_isolation', t);
  END LOOP;
END $$;

-- Tenants resolve to their own row only.
DROP POLICY IF EXISTS tenants_deny_by_default ON tenants;
DROP POLICY IF EXISTS tenants_self_access ON tenants;
CREATE POLICY tenants_self_access ON tenants
  USING (id = nullif(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (id = nullif(current_setting('app.tenant_id', true), '')::uuid);

-- users, identity_links, sessions and platform_audit stay deny-by-default on purpose:
-- global identity and platform operations must use the narrowly privileged platform
-- role, never a tenant role. Documented as deferred hardening in .opencode/sync-issues.md.

-- +goose StatementEnd
