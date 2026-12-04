-- Allow only the tenant-scoped branch-created event for explicitly granted
-- runtime roles. This policy does not grant SQL privileges.
CREATE POLICY outbox_branch_created_insert ON outbox FOR INSERT
  WITH CHECK (tenant_id::text = NULLIF(current_setting('app.tenant_id', true), '')
              AND event_type = 'organization.branch_created');
