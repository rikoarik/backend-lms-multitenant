-- PostgreSQL's existing four-column UNIQUE constraint permits multiple NULL
-- branch IDs. Fail migration if duplicates exist; reconcile them explicitly.
CREATE UNIQUE INDEX role_grants_global_unique
  ON role_grants (tenant_id, membership_id, role_id)
  WHERE branch_id IS NULL;
