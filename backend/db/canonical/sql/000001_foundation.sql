-- +goose Up
-- +goose StatementBegin
-- 000001_foundation.sql — WP00 foundation: outbox relay + consumer inbox.
-- No business tables yet (WP01 owns DB01/DB02). RLS is enabled on tenant-scoped
-- outbox with a deny-by-default policy; runtime sets app.tenant_id transaction-locally.
-- Forward-only; no down migration by policy.

CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS outbox (
  event_id uuid PRIMARY KEY,
  event_type text NOT NULL,
  schema_version integer NOT NULL,
  tenant_id uuid NULL,
  aggregate_id text NOT NULL,
  aggregate_version bigint NOT NULL,
  occurred_at timestamptz NOT NULL DEFAULT now(),
  actor_ref text NOT NULL DEFAULT '',
  correlation_id text NOT NULL DEFAULT '',
  payload text NOT NULL DEFAULT '{}',
  published_at timestamptz NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_outbox_unpublished
  ON outbox (occurred_at) WHERE published_at IS NULL;

CREATE TABLE IF NOT EXISTS consumer_inbox (
  consumer text NOT NULL,
  event_id uuid NOT NULL,
  received_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (consumer, event_id)
);

-- Tenant context helper: fail closed when unset.
-- RLS on outbox: deny by default; service roles get explicit policies per WP.
ALTER TABLE outbox ENABLE ROW LEVEL SECURITY;
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE policyname = 'outbox_deny_by_default') THEN
    CREATE POLICY outbox_deny_by_default ON outbox USING (false) WITH CHECK (false);
  END IF;
END $$;

ALTER TABLE consumer_inbox ENABLE ROW LEVEL SECURITY;
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_policies WHERE policyname = 'inbox_deny_by_default') THEN
    CREATE POLICY inbox_deny_by_default ON consumer_inbox USING (false) WITH CHECK (false);
  END IF;
END $$;
-- +goose StatementEnd
