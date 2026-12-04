-- Entries are scoped to the verified tenant and actor. No expiry is selected
-- until a retention policy is approved; response snapshots support exact retry.
CREATE TABLE branch_creation_requests (
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  actor_id uuid NOT NULL REFERENCES users(id),
  key_hash text NOT NULL,
  request_hash text NOT NULL,
  response jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, actor_id, key_hash),
  CHECK (key_hash ~ '^[0-9a-f]{64}$' AND request_hash ~ '^[0-9a-f]{64}$')
);
ALTER TABLE branch_creation_requests ENABLE ROW LEVEL SECURITY;
CREATE POLICY branch_creation_requests_scope ON branch_creation_requests
  USING (tenant_id::text = NULLIF(current_setting('app.tenant_id', true), ''))
  WITH CHECK (tenant_id::text = NULLIF(current_setting('app.tenant_id', true), ''));
