-- Supports tenant-scoped branch keyset pagination.
CREATE INDEX branches_tenant_id_cursor_idx ON branches (tenant_id, id);
