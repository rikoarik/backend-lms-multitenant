-- +goose Up
-- +goose StatementBegin
-- 000020_privacy_platform_support — platform triage metadata for the PL-07
-- support case queue.
--
-- The platform console projects the tenant support tickets this module already
-- owns; it never copies learner rows, messages, media or AI content. Two
-- triage columns are added with honest defaults (normal severity, unassigned),
-- plus a platform-scoped read policy so the console can list the queue without
-- a tenant scope.
--
-- support_ticket_events gains a platform read policy restricted to
-- kind = 'internal_note': the platform console may read a support-authored
-- summary, never a tenant message. Defence in depth; the repository query is
-- narrower still.
--
-- Forward-only; no down migration by policy.


ALTER TABLE support_tickets
  ADD COLUMN IF NOT EXISTS severity text NOT NULL DEFAULT 'normal';

ALTER TABLE support_tickets
  ADD COLUMN IF NOT EXISTS assignee_user_id uuid NULL REFERENCES users(id) ON DELETE SET NULL;

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint WHERE conname = 'support_tickets_severity_check'
  ) THEN
    ALTER TABLE support_tickets
      ADD CONSTRAINT support_tickets_severity_check CHECK (severity IN ('low', 'normal', 'high'));
  END IF;
END $$;

CREATE INDEX IF NOT EXISTS support_tickets_severity_idx
  ON support_tickets (severity, updated_at DESC);

-- Platform operators read the queue in an explicit platform-scope transaction.
DROP POLICY IF EXISTS support_tickets_platform_read ON support_tickets;
CREATE POLICY support_tickets_platform_read ON support_tickets FOR SELECT
  USING (nullif(current_setting('app.platform', true), '') = '1');

-- Platform reads of history are limited to support-authored internal notes so a
-- tenant message body can never be selected through the platform scope.
DROP POLICY IF EXISTS support_ticket_events_platform_read ON support_ticket_events;
CREATE POLICY support_ticket_events_platform_read ON support_ticket_events FOR SELECT
  USING (
    nullif(current_setting('app.platform', true), '') = '1'
    AND kind = 'internal_note'
  );

GRANT SELECT ON support_tickets, support_ticket_events TO dexotic_app;

-- +goose StatementEnd
