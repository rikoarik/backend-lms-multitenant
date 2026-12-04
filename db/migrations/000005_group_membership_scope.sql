-- Backfill group tenant scope, then require every group member to have a
-- membership in that tenant. Existing inconsistent records must be reconciled.
ALTER TABLE groups ADD CONSTRAINT groups_tenant_id_id_key UNIQUE (tenant_id, id);
ALTER TABLE group_members ADD COLUMN tenant_id uuid;
UPDATE group_members AS gm
SET tenant_id = g.tenant_id
FROM groups AS g
WHERE gm.group_id = g.id;
ALTER TABLE group_members
  ALTER COLUMN tenant_id SET NOT NULL,
  ADD CONSTRAINT group_members_group_tenant_fk
    FOREIGN KEY (tenant_id, group_id) REFERENCES groups (tenant_id, id) ON DELETE CASCADE,
  ADD CONSTRAINT group_members_membership_tenant_fk
    FOREIGN KEY (tenant_id, user_id) REFERENCES memberships (tenant_id, user_id) ON DELETE CASCADE;
