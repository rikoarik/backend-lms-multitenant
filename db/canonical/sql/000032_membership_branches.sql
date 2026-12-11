-- +goose Up
-- +goose StatementBegin
ALTER TABLE memberships ADD CONSTRAINT memberships_tenant_id_id_key UNIQUE (tenant_id, id);
ALTER TABLE branches ADD CONSTRAINT branches_tenant_id_id_key UNIQUE (tenant_id, id);

CREATE TABLE membership_branches (
  tenant_id uuid NOT NULL,
  membership_id uuid NOT NULL,
  branch_id uuid NOT NULL,
  scope text NOT NULL DEFAULT 'branch_access' CHECK (scope = 'branch_access'),
  PRIMARY KEY (tenant_id, membership_id, branch_id),
  FOREIGN KEY (tenant_id, membership_id) REFERENCES memberships (tenant_id, id) ON DELETE CASCADE,
  FOREIGN KEY (tenant_id, branch_id) REFERENCES branches (tenant_id, id) ON DELETE CASCADE
);

CREATE TABLE membership_branch_events (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  tenant_id uuid NOT NULL,
  membership_id uuid NOT NULL,
  branch_id uuid NOT NULL,
  granted boolean NOT NULL,
  actor_user_id uuid NOT NULL,
  occurred_at timestamptz NOT NULL DEFAULT now(),
  FOREIGN KEY (tenant_id, membership_id) REFERENCES memberships (tenant_id, id),
  FOREIGN KEY (tenant_id, branch_id) REFERENCES branches (tenant_id, id)
);

ALTER TABLE membership_branches ENABLE ROW LEVEL SECURITY;
ALTER TABLE membership_branches FORCE ROW LEVEL SECURITY;
ALTER TABLE membership_branch_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE membership_branch_events FORCE ROW LEVEL SECURITY;

REVOKE ALL ON membership_branches, membership_branch_events FROM PUBLIC, dexotic_app;
GRANT SELECT, INSERT, DELETE ON membership_branches TO dexotic_app;
GRANT INSERT ON membership_branch_events TO dexotic_app;

CREATE POLICY membership_branches_read ON membership_branches FOR SELECT TO dexotic_app
  USING (
    tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
    AND EXISTS (
      SELECT FROM memberships m
      WHERE m.tenant_id = membership_branches.tenant_id AND m.status = 'active'
        AND m.user_id = nullif(current_setting('app.actor_id', true), '')::uuid
        AND (m.id = membership_branches.membership_id OR m.role IN ('owner', 'admin'))
    )
  );

CREATE POLICY membership_branches_insert ON membership_branches FOR INSERT TO dexotic_app
  WITH CHECK (
    tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
    AND EXISTS (
      SELECT FROM memberships m
      WHERE m.tenant_id = membership_branches.tenant_id AND m.status = 'active'
        AND m.user_id = nullif(current_setting('app.actor_id', true), '')::uuid
        AND m.role IN ('owner', 'admin')
    )
  );

CREATE POLICY membership_branches_delete ON membership_branches FOR DELETE TO dexotic_app
  USING (
    tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
    AND EXISTS (
      SELECT FROM memberships m
      WHERE m.tenant_id = membership_branches.tenant_id AND m.status = 'active'
        AND m.user_id = nullif(current_setting('app.actor_id', true), '')::uuid
        AND m.role IN ('owner', 'admin')
    )
  );

CREATE POLICY membership_branch_events_append ON membership_branch_events FOR INSERT TO dexotic_app
  WITH CHECK (
    tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
    AND actor_user_id = nullif(current_setting('app.actor_id', true), '')::uuid
    AND EXISTS (
      SELECT FROM memberships m
      WHERE m.tenant_id = membership_branch_events.tenant_id AND m.user_id = actor_user_id
        AND m.status = 'active' AND m.role IN ('owner', 'admin')
    )
  );
-- +goose StatementEnd
