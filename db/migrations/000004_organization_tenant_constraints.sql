-- Reject cross-tenant branch references and groups linked to another branch's department.
-- Reconcile inconsistent existing records before applying.
ALTER TABLE departments
  ADD CONSTRAINT departments_tenant_branch_id_key UNIQUE (tenant_id, branch_id, id),
  ADD CONSTRAINT departments_branch_tenant_fk
    FOREIGN KEY (tenant_id, branch_id) REFERENCES branches (tenant_id, id);

ALTER TABLE groups
  ADD CONSTRAINT groups_branch_tenant_fk
    FOREIGN KEY (tenant_id, branch_id) REFERENCES branches (tenant_id, id),
  ADD CONSTRAINT groups_department_scope_fk
    FOREIGN KEY (tenant_id, branch_id, department_id)
    REFERENCES departments (tenant_id, branch_id, id);
