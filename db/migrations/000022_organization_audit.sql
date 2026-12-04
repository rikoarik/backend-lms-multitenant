-- Append-only to the application role. Tenant audit access and retention are
-- separate policies; no read, update, delete or SQL privileges are granted here.
CREATE TABLE organization_audit (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id),
  actor_id uuid NOT NULL,
  action text NOT NULL CHECK (action = 'branch.created'),
  branch_id uuid NOT NULL,
  correlation_id text NOT NULL CHECK (correlation_id <> ''),
  occurred_at timestamptz NOT NULL
);
CREATE INDEX organization_audit_tenant_time ON organization_audit (tenant_id, occurred_at, id);
ALTER TABLE organization_audit ENABLE ROW LEVEL SECURITY;
CREATE POLICY organization_audit_branch_insert ON organization_audit FOR INSERT
  WITH CHECK (tenant_id::text = NULLIF(current_setting('app.tenant_id', true), '')
              AND action = 'branch.created');
