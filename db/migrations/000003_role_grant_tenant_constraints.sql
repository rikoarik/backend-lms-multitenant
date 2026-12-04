-- Reject role grants that combine resources from different tenants.
-- Existing inconsistent records must be reconciled before applying this migration.
ALTER TABLE memberships ADD CONSTRAINT memberships_tenant_id_id_key UNIQUE (tenant_id, id);
ALTER TABLE roles ADD CONSTRAINT roles_tenant_id_id_key UNIQUE (tenant_id, id);
ALTER TABLE branches ADD CONSTRAINT branches_tenant_id_id_key UNIQUE (tenant_id, id);

-- Deleting a branch must not turn a branch grant into an unrestricted grant.
ALTER TABLE role_grants DROP CONSTRAINT role_grants_branch_id_fkey;

ALTER TABLE role_grants
  ADD CONSTRAINT role_grants_membership_tenant_fk
    FOREIGN KEY (tenant_id, membership_id) REFERENCES memberships (tenant_id, id),
  ADD CONSTRAINT role_grants_role_tenant_fk
    FOREIGN KEY (tenant_id, role_id) REFERENCES roles (tenant_id, id),
  ADD CONSTRAINT role_grants_branch_tenant_fk
    FOREIGN KEY (tenant_id, branch_id) REFERENCES branches (tenant_id, id);
