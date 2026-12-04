-- Role capabilities are assigned per tenant and read through verified tenant scope.
CREATE TABLE role_permissions (
  tenant_id uuid NOT NULL,
  role_id uuid NOT NULL,
  permission_id uuid NOT NULL REFERENCES permissions(id),
  PRIMARY KEY (tenant_id, role_id, permission_id),
  FOREIGN KEY (tenant_id, role_id) REFERENCES roles(tenant_id, id) ON DELETE CASCADE
);

ALTER TABLE role_permissions ENABLE ROW LEVEL SECURITY;
CREATE POLICY role_permissions_tenant_read ON role_permissions FOR SELECT
  USING (tenant_id::text = NULLIF(current_setting('app.tenant_id', true), ''));
CREATE POLICY memberships_tenant_read ON memberships FOR SELECT
  USING (tenant_id::text = NULLIF(current_setting('app.tenant_id', true), ''));
CREATE POLICY roles_tenant_read ON roles FOR SELECT
  USING (tenant_id::text = NULLIF(current_setting('app.tenant_id', true), ''));
CREATE POLICY role_grants_tenant_read ON role_grants FOR SELECT
  USING (tenant_id::text = NULLIF(current_setting('app.tenant_id', true), ''));
