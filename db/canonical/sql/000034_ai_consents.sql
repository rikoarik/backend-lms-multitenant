-- +goose Up
-- +goose StatementBegin
-- 000034_ai_consents — per-user, per-feature AI consent (decision A1).
--
-- Consent is the user's own decision, not a tenant-wide switch: `tutor` covers
-- asking the assistant, `authoring` covers staff draft generation. The current
-- row carries the effective state and the notice version the user saw; the
-- event table keeps every grant and withdrawal as append-only evidence.

CREATE TABLE ai_consents (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  feature text NOT NULL CHECK (feature IN ('tutor', 'authoring')),
  granted boolean NOT NULL,
  -- notice_version is the version of the notice the user accepted or rejected.
  notice_version text NOT NULL CHECK (char_length(btrim(notice_version)) BETWEEN 1 AND 60),
  granted_at timestamptz,
  revoked_at timestamptz,
  updated_by uuid NOT NULL REFERENCES users(id),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, user_id, feature),
  CHECK (
    (granted AND granted_at IS NOT NULL AND revoked_at IS NULL)
    OR (NOT granted AND revoked_at IS NOT NULL AND granted_at IS NULL)
  )
);

CREATE TABLE ai_consent_events (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  feature text NOT NULL CHECK (feature IN ('tutor', 'authoring')),
  granted boolean NOT NULL,
  notice_version text NOT NULL,
  actor_user_id uuid NOT NULL REFERENCES users(id),
  occurred_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX ai_consent_events_lookup_idx
  ON ai_consent_events (tenant_id, user_id, feature, occurred_at);

ALTER TABLE ai_consents ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai_consents FORCE ROW LEVEL SECURITY;
ALTER TABLE ai_consent_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai_consent_events FORCE ROW LEVEL SECURITY;

REVOKE ALL ON ai_consents, ai_consent_events FROM PUBLIC, dexotic_app;
-- The current state is readable/writable by its owner and by tenant admins; the
-- event ledger is append-only by privilege.
GRANT SELECT, INSERT, UPDATE ON ai_consents TO dexotic_app;
GRANT SELECT, INSERT ON ai_consent_events TO dexotic_app;

CREATE POLICY ai_consents_read ON ai_consents FOR SELECT TO dexotic_app
  USING (
    tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
    AND EXISTS (
      SELECT FROM memberships m
      WHERE m.tenant_id = ai_consents.tenant_id
        AND m.user_id = nullif(current_setting('app.actor_id', true), '')::uuid
        AND m.status = 'active'
        AND (m.user_id = ai_consents.user_id OR m.role IN ('owner', 'admin'))
    )
  );

CREATE POLICY ai_consents_write ON ai_consents FOR INSERT TO dexotic_app
  WITH CHECK (
    tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
    AND user_id = nullif(current_setting('app.actor_id', true), '')::uuid
    AND updated_by = nullif(current_setting('app.actor_id', true), '')::uuid
    AND EXISTS (
      SELECT FROM memberships m
      WHERE m.tenant_id = ai_consents.tenant_id
        AND m.user_id = ai_consents.user_id AND m.status = 'active'
    )
  );

CREATE POLICY ai_consents_update ON ai_consents FOR UPDATE TO dexotic_app
  USING (
    tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
    AND user_id = nullif(current_setting('app.actor_id', true), '')::uuid
  )
  WITH CHECK (
    tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
    AND user_id = nullif(current_setting('app.actor_id', true), '')::uuid
    AND updated_by = nullif(current_setting('app.actor_id', true), '')::uuid
  );

CREATE POLICY ai_consent_events_read ON ai_consent_events FOR SELECT TO dexotic_app
  USING (
    tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
    AND EXISTS (
      SELECT FROM memberships m
      WHERE m.tenant_id = ai_consent_events.tenant_id
        AND m.user_id = nullif(current_setting('app.actor_id', true), '')::uuid
        AND m.status = 'active'
        AND (m.user_id = ai_consent_events.user_id OR m.role IN ('owner', 'admin'))
    )
  );

CREATE POLICY ai_consent_events_append ON ai_consent_events FOR INSERT TO dexotic_app
  WITH CHECK (
    tenant_id = nullif(current_setting('app.tenant_id', true), '')::uuid
    AND actor_user_id = nullif(current_setting('app.actor_id', true), '')::uuid
    AND user_id = nullif(current_setting('app.actor_id', true), '')::uuid
    AND EXISTS (
      SELECT FROM memberships m
      WHERE m.tenant_id = ai_consent_events.tenant_id
        AND m.user_id = actor_user_id AND m.status = 'active'
    )
  );
-- +goose StatementEnd
