-- +goose Up
-- +goose StatementBegin
-- 000011_engagement — WP06 communication, reporting and certificates.
--
-- Announcements fan out to in-app notifications with a per-recipient dedup key;
-- delivery channels beyond in-app are recorded as preferences but are not
-- connected in this build. Certificate issuance stores an opaque verification
-- token; verification exposes only the minimum public projection. Report
-- exports are scoped jobs with no artifact until a worker exists.
--
-- Calendar events and report values are derived through read-only,
-- security-invoker views over the owning modules' tables. They never write.
-- Payment, live sessions and email/push providers remain outside this package
-- (ADR-004, ADR-008).


CREATE TABLE IF NOT EXISTS announcements (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  subject text NOT NULL,
  body text NOT NULL,
  audience text NOT NULL CHECK (audience IN ('all_members', 'learners', 'instructors')),
  status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published')),
  scheduled_at timestamptz,
  published_at timestamptz,
  created_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS announcements_tenant_created_idx ON announcements (tenant_id, created_at DESC);

CREATE TABLE IF NOT EXISTS announcement_recipients (
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  announcement_id uuid NOT NULL REFERENCES announcements(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  delivered_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (announcement_id, user_id)
);

CREATE TABLE IF NOT EXISTS notifications (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  category text NOT NULL,
  title text NOT NULL,
  body text NOT NULL,
  href text NOT NULL DEFAULT '',
  -- dedup_key makes a repeated delivery of the same event a no-op.
  dedup_key text NOT NULL,
  read_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, user_id, dedup_key)
);
CREATE INDEX IF NOT EXISTS notifications_tenant_user_idx ON notifications (tenant_id, user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS notification_preferences (
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  category text NOT NULL,
  in_app boolean NOT NULL DEFAULT true,
  email boolean NOT NULL DEFAULT false,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, user_id, category)
);

CREATE TABLE IF NOT EXISTS certificate_templates (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  name text NOT NULL,
  issuer text NOT NULL,
  -- criteria is a JSON array of human-readable requirement strings shown on the
  -- certificate screen; eligibility is evaluated by the server, not the text.
  criteria jsonb NOT NULL DEFAULT '[]'::jsonb,
  validity_months integer NOT NULL DEFAULT 0 CHECK (validity_months >= 0),
  status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'archived')),
  created_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS certificate_templates_tenant_idx ON certificate_templates (tenant_id, status, created_at);

CREATE TABLE IF NOT EXISTS certificates (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  template_id uuid NOT NULL REFERENCES certificate_templates(id) ON DELETE RESTRICT,
  learner_user_id uuid NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  offering_id uuid NOT NULL,
  course_id uuid NOT NULL,
  course_title text NOT NULL,
  learner_name text NOT NULL,
  issuer text NOT NULL,
  state text NOT NULL DEFAULT 'issued' CHECK (state IN ('issued', 'revoked')),
  -- verification_token is an opaque capability shown on the certificate. It is
  -- meant to be public; verification returns only the minimum projection.
  verification_token text NOT NULL UNIQUE,
  completion_percent integer NOT NULL DEFAULT 0 CHECK (completion_percent BETWEEN 0 AND 100),
  issued_at timestamptz NOT NULL DEFAULT now(),
  issued_by uuid REFERENCES users(id) ON DELETE SET NULL,
  expires_at timestamptz,
  revoked_at timestamptz,
  revoked_reason text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, template_id, offering_id, learner_user_id)
);
CREATE INDEX IF NOT EXISTS certificates_tenant_learner_idx ON certificates (tenant_id, learner_user_id);
CREATE INDEX IF NOT EXISTS certificates_tenant_offering_idx ON certificates (tenant_id, offering_id);

CREATE TABLE IF NOT EXISTS report_exports (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  definition_id text NOT NULL,
  definition_label text NOT NULL,
  format text NOT NULL CHECK (format IN ('csv', 'xlsx')),
  state text NOT NULL DEFAULT 'queued' CHECK (state IN ('queued', 'running', 'ready', 'failed')),
  row_count integer NOT NULL DEFAULT 0 CHECK (row_count >= 0),
  file_name text NOT NULL DEFAULT '',
  storage_path text NOT NULL DEFAULT '',
  error text NOT NULL DEFAULT '',
  requested_by uuid REFERENCES users(id) ON DELETE SET NULL,
  requested_at timestamptz NOT NULL DEFAULT now(),
  completed_at timestamptz,
  expires_at timestamptz
);
CREATE INDEX IF NOT EXISTS report_exports_tenant_requested_idx ON report_exports (tenant_id, requested_at DESC);

-- ---------------------------------------------------------------------------
-- Read-only projections. security_invoker keeps the caller's RLS on the base
-- tables, so a projection can never widen tenant scope.
-- ---------------------------------------------------------------------------

-- Calendar: examination windows and assignment deadlines. Live sessions are
-- not implemented in this build, so no synthetic class event is invented.
CREATE OR REPLACE VIEW engagement_calendar_events
WITH (security_invoker = true) AS
  SELECT
    s.tenant_id,
    s.branch_id,
    s.id,
    s.title,
    'assessment'::text AS event_type,
    s.window_start AS starts_at,
    s.window_end AS ends_at,
    s.timezone,
    s.state AS status,
    c.title AS course_title,
    s.eligibility_note AS note
  FROM exam_sessions s
  LEFT JOIN courses c ON c.id = s.course_id AND c.tenant_id = s.tenant_id
  UNION ALL
  SELECT
    a.tenant_id,
    a.branch_id,
    a.id,
    a.title,
    'deadline'::text AS event_type,
    a.due_at AS starts_at,
    a.due_at AS ends_at,
    a.timezone,
    a.status,
    c.title AS course_title,
    a.instructions AS note
  FROM assignments a
  LEFT JOIN courses c ON c.id = a.course_id AND c.tenant_id = a.tenant_id
  WHERE a.due_at IS NOT NULL;

-- Certificate candidates: active enrolments with their server-computed
-- completion. Eligibility is decided by the application, not this view.
CREATE OR REPLACE VIEW engagement_certificate_candidates
WITH (security_invoker = true) AS
  SELECT
    e.tenant_id,
    e.id AS enrollment_id,
    e.offering_id,
    o.course_id,
    o.branch_id,
    c.title AS course_title,
    e.learner_user_id,
    COALESCE(NULLIF(u.display_name, ''), u.email::text, e.learner_email) AS learner_name,
    e.learner_email,
    e.state AS enrollment_state,
    b.name AS branch_name,
    COALESCE(req.total, 0) AS required_lessons,
    COALESCE(req.done, 0) AS completed_lessons,
    CASE WHEN COALESCE(req.total, 0) = 0 THEN 0
         ELSE LEAST(100, COALESCE(req.done, 0) * 100 / req.total) END AS completion_percent,
    req.completed_at
  FROM course_enrollments e
  JOIN course_offerings o ON o.id = e.offering_id AND o.tenant_id = e.tenant_id
  JOIN courses c ON c.id = o.course_id AND c.tenant_id = e.tenant_id
  LEFT JOIN users u ON u.id = e.learner_user_id
  LEFT JOIN branches b ON b.id = o.branch_id AND b.tenant_id = e.tenant_id
  LEFT JOIN LATERAL (
    SELECT
      count(*) FILTER (WHERE l.required) AS total,
      count(*) FILTER (WHERE l.required AND lp.state = 'completed') AS done,
      max(lp.completed_at) FILTER (WHERE l.required AND lp.state = 'completed') AS completed_at
    FROM course_lessons l
    LEFT JOIN lesson_progress lp
      ON lp.lesson_id = l.id AND lp.enrollment_id = e.id AND lp.tenant_id = e.tenant_id
    WHERE l.course_id = o.course_id AND l.tenant_id = e.tenant_id
  ) req ON true
  WHERE e.state = 'enrolled';

-- Report values: completion ratio and released-score mean. Both are scoped by
-- tenant and optional branch; a missing measurement is returned as no rows.
CREATE OR REPLACE VIEW report_completion_projection
WITH (security_invoker = true) AS
  SELECT tenant_id, branch_id, enrollment_id, completion_percent,
         (required_lessons > 0 AND completion_percent = 100) AS completed
  FROM engagement_certificate_candidates;

CREATE OR REPLACE VIEW report_score_projection
WITH (security_invoker = true) AS
  SELECT
    gp.tenant_id,
    o.branch_id,
    gp.assessment_id,
    gp.learner_user_id,
    a.title AS assessment_title,
    a.course_id,
    at.total_score AS score
  FROM grade_publications gp
  JOIN assessments a ON a.id = gp.assessment_id AND a.tenant_id = gp.tenant_id
  JOIN LATERAL (
    SELECT total_score
    FROM assessment_attempts
    WHERE tenant_id = gp.tenant_id AND assessment_id = gp.assessment_id
      AND learner_user_id = gp.learner_user_id
      AND state IN ('graded', 'released', 'withheld')
    ORDER BY submitted_at DESC NULLS LAST
    LIMIT 1
  ) at ON true
  JOIN LATERAL (
    SELECT o2.branch_id
    FROM course_enrollments e
    JOIN course_offerings o2 ON o2.id = e.offering_id AND o2.tenant_id = e.tenant_id
    WHERE e.tenant_id = gp.tenant_id AND e.learner_user_id = gp.learner_user_id
      AND o2.course_id = a.course_id AND e.state = 'enrolled'
    LIMIT 1
  ) o ON true;

-- Public certificate verification: minimal projection, exact-token match. A
-- SECURITY DEFINER function because the anonymous path has no tenant scope.
CREATE OR REPLACE FUNCTION certificate_verify(p_token text)
RETURNS TABLE (
  state text,
  holder_name text,
  course_title text,
  issuer text,
  issued_at timestamptz,
  expires_at timestamptz
) AS $$
  SELECT
    CASE
      WHEN c.state = 'revoked' THEN 'revoked'
      WHEN c.expires_at IS NOT NULL AND c.expires_at < now() THEN 'expired'
      ELSE 'valid'
    END,
    c.learner_name,
    c.course_title,
    c.issuer,
    c.issued_at,
    c.expires_at
  FROM certificates c
  WHERE c.verification_token = p_token
  LIMIT 1
$$ LANGUAGE sql SECURITY DEFINER SET search_path = public, pg_temp;

REVOKE ALL ON FUNCTION certificate_verify(text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION certificate_verify(text) TO dexotic_app;

-- ---------------------------------------------------------------------------
-- RLS: tenant scope on every table. Notification and preference rows are
-- additionally filtered by user in the repository; the tenant policy is the
-- outer boundary.
-- ---------------------------------------------------------------------------
DO $$
DECLARE
  t text;
  tables text[] := ARRAY[
    'announcements', 'announcement_recipients', 'notifications',
    'notification_preferences', 'certificate_templates', 'certificates',
    'report_exports'
  ];
BEGIN
  FOREACH t IN ARRAY tables LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format('DROP POLICY IF EXISTS %I ON %I', t || '_tenant_access', t);
    EXECUTE format(
      'CREATE POLICY %I ON %I USING (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid) WITH CHECK (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid)',
      t || '_tenant_access', t);
  END LOOP;
END $$;

GRANT SELECT, INSERT, UPDATE, DELETE ON
  announcements, announcement_recipients, notifications,
  notification_preferences, certificate_templates, certificates,
  report_exports
TO dexotic_app;

GRANT SELECT ON
  engagement_calendar_events, engagement_certificate_candidates,
  report_completion_projection, report_score_projection
TO dexotic_app;

-- +goose StatementEnd
