-- +goose Up
-- +goose StatementBegin
-- 000021_platform_console_white_label — PL-08 white-label build queue.
--
-- Platform-owned provisioning metadata only: the tenant reference, package
-- label, target platform, pipeline status and the audit note. No binary,
-- signing key, store credential or tenant content is stored here.
--
-- One open request per (tenant, package label, platform) so a repeated click
-- cannot queue duplicate builds; the partial unique index covers the states
-- that still represent in-flight work.
--
-- Forward-only; no down migration by policy.


CREATE TABLE IF NOT EXISTS white_label_builds (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  package_name text NOT NULL,
  platform text NOT NULL CHECK (platform IN ('ios', 'android')),
  status text NOT NULL DEFAULT 'requested'
    CHECK (status IN ('requested', 'building', 'review', 'rejected', 'released', 'blocked')),
  note text NOT NULL DEFAULT '',
  requested_by uuid NULL REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS white_label_builds_tenant_idx
  ON white_label_builds (tenant_id, created_at DESC);

CREATE INDEX IF NOT EXISTS white_label_builds_status_idx
  ON white_label_builds (status, updated_at DESC);

CREATE UNIQUE INDEX IF NOT EXISTS white_label_builds_open_request_idx
  ON white_label_builds (tenant_id, lower(package_name), platform)
  WHERE status IN ('requested', 'building', 'review');

-- Platform-only: no tenant scope ever reads or writes this table.
ALTER TABLE white_label_builds ENABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS white_label_builds_platform_only ON white_label_builds;
CREATE POLICY white_label_builds_platform_only ON white_label_builds
  USING (nullif(current_setting('app.platform', true), '') = '1')
  WITH CHECK (nullif(current_setting('app.platform', true), '') = '1');

GRANT SELECT, INSERT, UPDATE, DELETE ON white_label_builds TO dexotic_app;

-- +goose StatementEnd
