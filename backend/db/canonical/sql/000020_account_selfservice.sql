-- +goose Up
-- +goose StatementBegin
-- 000020_account_selfservice — account preferences, session self-service,
-- deletion requests and invitation decline. Forward-only.
--
-- Scope: AU-01/AU-02/AU-03 account self-service. Every table is account-scoped
-- (global user, not tenant data) and RLS is actor-only: a request may only see
-- or write rows for `app.actor_id` / `app.actor_email` that the middleware
-- already verified. Platform scope is not granted to client-driven paths.


-- ---------------------------------------------------------------------------
-- Display preferences. One row per user; absent means "provisional defaults"
-- (recorded in ADR-003), not "not configured".
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS user_preferences (
  user_id uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  locale text NOT NULL,
  time_zone text NOT NULL,
  email_notifications boolean NOT NULL DEFAULT false,
  product_updates boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT user_preferences_locale_check CHECK (locale IN ('id','en'))
);

ALTER TABLE user_preferences ENABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS user_preferences_actor_all ON user_preferences;
CREATE POLICY user_preferences_actor_all ON user_preferences
  USING (user_id = nullif(current_setting('app.actor_id', true), '')::uuid)
  WITH CHECK (user_id = nullif(current_setting('app.actor_id', true), '')::uuid);

-- ---------------------------------------------------------------------------
-- Account deletion requests. A request is recorded with an explicit status;
-- it never deletes the account. `scheduled` is reserved for the retention and
-- verification decision tracked by A14/G1, so the only status written today is
-- `pending_verification`.
-- ---------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS account_deletion_requests (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  status text NOT NULL DEFAULT 'pending_verification',
  note text NOT NULL DEFAULT '',
  requested_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT account_deletion_requests_status_check
    CHECK (status IN ('pending_verification','scheduled','canceled','completed'))
);

-- At most one open request per account; re-requesting returns the existing row.
CREATE UNIQUE INDEX IF NOT EXISTS idx_account_deletion_open
  ON account_deletion_requests (user_id)
  WHERE status IN ('pending_verification','scheduled');
CREATE INDEX IF NOT EXISTS idx_account_deletion_user
  ON account_deletion_requests (user_id, requested_at DESC);

ALTER TABLE account_deletion_requests ENABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS account_deletion_requests_actor_read ON account_deletion_requests;
CREATE POLICY account_deletion_requests_actor_read ON account_deletion_requests FOR SELECT
  USING (user_id = nullif(current_setting('app.actor_id', true), '')::uuid);

DROP POLICY IF EXISTS account_deletion_requests_actor_insert ON account_deletion_requests;
CREATE POLICY account_deletion_requests_actor_insert ON account_deletion_requests FOR INSERT
  WITH CHECK (user_id = nullif(current_setting('app.actor_id', true), '')::uuid);

-- ---------------------------------------------------------------------------
-- Invitations: an invitee may decline their own invitation. Accepted and
-- declined are mutually exclusive responses; the conditional UPDATE in the
-- repository makes a double response fail safely.
-- ---------------------------------------------------------------------------
ALTER TABLE invitations ADD COLUMN IF NOT EXISTS declined_at timestamptz;

CREATE INDEX IF NOT EXISTS idx_invitations_email
  ON invitations (email, created_at DESC);

-- The actor may update only rows addressed to the verified email. The
-- repository only ever writes declined_at.
DROP POLICY IF EXISTS invitations_actor_decline ON invitations;
CREATE POLICY invitations_actor_decline ON invitations FOR UPDATE
  USING (email = nullif(current_setting('app.actor_email', true), '')::citext)
  WITH CHECK (email = nullif(current_setting('app.actor_email', true), '')::citext);

-- An invitee is not a member yet, so the membership policy alone would hide
-- the workspace name from the invitation list. This policy exposes only the
-- tenant referenced by an invitation addressed to the verified email.
DROP POLICY IF EXISTS tenants_invitee_read ON tenants;
CREATE POLICY tenants_invitee_read ON tenants FOR SELECT
  USING (id IN (
    SELECT i.tenant_id FROM invitations i
    WHERE i.email = nullif(current_setting('app.actor_email', true), '')::citext
      AND i.accepted_at IS NULL
      AND i.declined_at IS NULL
  ));

-- +goose StatementEnd
