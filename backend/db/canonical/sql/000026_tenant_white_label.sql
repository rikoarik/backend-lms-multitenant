-- +goose Up
-- +goose StatementBegin
-- 000020_tenant_white_label — WP02 follow-up: tenant-owned white-label requests.
--
-- The white-label screen (TN-11) shows a request lifecycle, but until now no
-- table existed to record one. This stores the tenant's *request* only: the
-- platform build pipeline, signing service and store submission remain
-- unconnected and are NOT modelled here. Status values match the reviewed
-- tenant contract (draft/requested/in_review/approved/rejected); a decision is
-- made by the platform operator, never by the tenant.
--
-- Forward-only; no down migration by policy.


CREATE TABLE IF NOT EXISTS tenant_white_label_requests (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  status text NOT NULL DEFAULT 'draft'
    CHECK (status IN ('draft', 'requested', 'in_review', 'approved', 'rejected')),
  package_name text NOT NULL,
  app_name text NOT NULL,
  bundle_id text NOT NULL,
  domain text NOT NULL DEFAULT '',
  theme_accent text NULL,
  icon_ref text NOT NULL DEFAULT '',
  note text NOT NULL DEFAULT '',
  submitted_by uuid NULL REFERENCES users(id) ON DELETE SET NULL,
  submitted_at timestamptz NULL,
  decided_at timestamptz NULL,
  decision_note text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  -- A draft has no submission time; anything past draft must have one, so the
  -- screen can never render a submitted request without a real timestamp.
  CONSTRAINT tenant_white_label_submitted_at_check
    CHECK ((status = 'draft' AND submitted_at IS NULL) OR (status <> 'draft' AND submitted_at IS NOT NULL))
);

-- At most one open request per tenant. Rejected and approved requests stay as
-- history; a rejection may be followed by a new submission.
CREATE UNIQUE INDEX IF NOT EXISTS tenant_white_label_requests_open_idx
  ON tenant_white_label_requests (tenant_id)
  WHERE status IN ('draft', 'requested', 'in_review');

CREATE INDEX IF NOT EXISTS tenant_white_label_requests_tenant_idx
  ON tenant_white_label_requests (tenant_id, updated_at DESC);

-- Tenant isolation: the API always runs this table under a tenant-scoped
-- transaction, so a tenant role resolves only its own request rows.
ALTER TABLE tenant_white_label_requests ENABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS tenant_white_label_requests_tenant_isolation ON tenant_white_label_requests;
CREATE POLICY tenant_white_label_requests_tenant_isolation ON tenant_white_label_requests
  USING (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid);

GRANT SELECT, INSERT, UPDATE, DELETE ON tenant_white_label_requests TO dexotic_app;

-- +goose StatementEnd
