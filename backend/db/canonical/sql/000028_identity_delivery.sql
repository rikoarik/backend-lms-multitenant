-- +goose Up
-- +goose StatementBegin
-- Proposed WP01 delivery queue. Requires reconciliation of earlier migration
-- versions before deployment; never alter applied migration history.
CREATE TABLE identity_rate_limits (
  bucket text NOT NULL,
  subject_hash text NOT NULL,
  window_start timestamptz NOT NULL,
  count integer NOT NULL CHECK (count > 0),
  PRIMARY KEY (bucket, subject_hash)
);
ALTER TABLE identity_rate_limits ENABLE ROW LEVEL SECURITY;
CREATE POLICY identity_rate_limits_platform_access ON identity_rate_limits
  USING (nullif(current_setting('app.platform', true), '') = '1')
  WITH CHECK (nullif(current_setting('app.platform', true), '') = '1');
GRANT SELECT, INSERT, UPDATE, DELETE ON identity_rate_limits TO dexotic_app;

CREATE TABLE identity_email_verifications (
  id uuid PRIMARY KEY,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  email citext NOT NULL,
  token_hash text NOT NULL UNIQUE,
  expires_at timestamptz NOT NULL,
  used_at timestamptz,
  created_at timestamptz NOT NULL
);
CREATE INDEX identity_email_verifications_user ON identity_email_verifications (user_id, created_at DESC);
ALTER TABLE identity_email_verifications ENABLE ROW LEVEL SECURITY;
CREATE POLICY identity_verification_platform_access ON identity_email_verifications
  USING (nullif(current_setting('app.platform', true), '') = '1')
  WITH CHECK (nullif(current_setting('app.platform', true), '') = '1');
GRANT SELECT, INSERT, UPDATE ON identity_email_verifications TO dexotic_app;

CREATE TABLE identity_delivery_jobs (
  id uuid PRIMARY KEY,
  payload bytea,
  expires_at timestamptz NOT NULL,
  available_at timestamptz NOT NULL,
  lease_id uuid,
  lease_until timestamptz,
  attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
  accepted_at timestamptz,
  discarded_at timestamptz,
  created_at timestamptz NOT NULL,
  CHECK ((lease_id IS NULL) = (lease_until IS NULL)),
  CHECK (NOT (accepted_at IS NOT NULL AND discarded_at IS NOT NULL))
);
CREATE INDEX identity_delivery_jobs_ready ON identity_delivery_jobs (available_at, id)
  WHERE accepted_at IS NULL AND discarded_at IS NULL;
ALTER TABLE identity_delivery_jobs ENABLE ROW LEVEL SECURITY;
CREATE POLICY identity_delivery_platform_access ON identity_delivery_jobs
  USING (nullif(current_setting('app.platform', true), '') = '1')
  WITH CHECK (nullif(current_setting('app.platform', true), '') = '1');
GRANT SELECT, INSERT, UPDATE ON identity_delivery_jobs TO dexotic_app;
-- +goose StatementEnd
