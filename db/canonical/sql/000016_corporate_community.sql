-- +goose Up
-- +goose StatementBegin
-- 000016_corporate_community — WP11 corporate and community sector tables.
--
-- Corporate: employee groups with supervisors, training programs, competency
-- frameworks, learning paths/items, assignments with due dates and completion
-- evidence, competency assessments. Completion is derived from the learning
-- module's progress projection; this migration never writes learning rows.
-- Compliance status and overdue are computed at read time, not stored.
--
-- Community: tenant/group-scoped groups, membership with expiry, feed posts and
-- replies, events and RSVP, reports/moderation actions/appeals, blocks,
-- deduplicated points and configured badges, and an opt-in leaderboard that is
-- off by default. Guardian consent is required for learner participation when
-- the tenant keeps the privacy-safe default; no private messaging is modelled.
-- Forward-only; no down migration by policy.


-- ---------------------------------------------------------------------------
-- Corporate
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS corporate_groups (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  branch_id uuid REFERENCES branches(id) ON DELETE SET NULL,
  name text NOT NULL,
  description text NOT NULL DEFAULT '',
  state text NOT NULL DEFAULT 'active' CHECK (state IN ('active', 'archived')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, name)
);

CREATE TABLE IF NOT EXISTS corporate_group_members (
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  group_id uuid NOT NULL REFERENCES corporate_groups(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  role text NOT NULL DEFAULT 'member' CHECK (role IN ('member', 'supervisor')),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (group_id, user_id)
);
CREATE INDEX IF NOT EXISTS corporate_group_members_user_idx
  ON corporate_group_members (tenant_id, user_id);

CREATE TABLE IF NOT EXISTS corporate_programs (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  name text NOT NULL,
  description text NOT NULL DEFAULT '',
  state text NOT NULL DEFAULT 'draft' CHECK (state IN ('draft', 'active', 'archived')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS corporate_competencies (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  code text NOT NULL,
  name text NOT NULL,
  description text NOT NULL DEFAULT '',
  scale_min integer NOT NULL DEFAULT 0,
  scale_max integer NOT NULL DEFAULT 100,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CHECK (scale_max > scale_min),
  UNIQUE (tenant_id, code)
);

CREATE TABLE IF NOT EXISTS corporate_paths (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  program_id uuid NOT NULL REFERENCES corporate_programs(id) ON DELETE CASCADE,
  name text NOT NULL,
  description text NOT NULL DEFAULT '',
  -- validity_days is the configured retraining window after completion.
  -- 0 means the institution has not configured an expiry.
  validity_days integer NOT NULL DEFAULT 0 CHECK (validity_days BETWEEN 0 AND 3650),
  state text NOT NULL DEFAULT 'draft' CHECK (state IN ('draft', 'active', 'archived')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, program_id, name)
);

CREATE TABLE IF NOT EXISTS corporate_path_items (
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  path_id uuid NOT NULL REFERENCES corporate_paths(id) ON DELETE CASCADE,
  sequence integer NOT NULL CHECK (sequence BETWEEN 1 AND 100),
  title text NOT NULL,
  -- course_id points at the learning module's course; no cross-module FK.
  course_id uuid,
  required boolean NOT NULL DEFAULT true,
  PRIMARY KEY (path_id, sequence)
);

CREATE TABLE IF NOT EXISTS corporate_assignments (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  path_id uuid NOT NULL REFERENCES corporate_paths(id) ON DELETE CASCADE,
  learner_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  group_id uuid REFERENCES corporate_groups(id) ON DELETE SET NULL,
  due_at timestamptz NOT NULL,
  -- state stores only explicit decisions. "overdue" and "compliance" are
  -- derived from due_at, completion and validity_days by the application.
  state text NOT NULL DEFAULT 'assigned'
    CHECK (state IN ('assigned', 'completed', 'waived', 'revoked')),
  completed_at timestamptz,
  assigned_by uuid REFERENCES users(id) ON DELETE SET NULL,
  extended_at timestamptz,
  extension_reason text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, path_id, learner_user_id)
);
CREATE INDEX IF NOT EXISTS corporate_assignments_tenant_group_idx
  ON corporate_assignments (tenant_id, group_id, state);

CREATE TABLE IF NOT EXISTS corporate_competency_evidence (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  competency_id uuid NOT NULL REFERENCES corporate_competencies(id) ON DELETE CASCADE,
  learner_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  score integer NOT NULL,
  -- source must say where the score came from (assessment, supervisor
  -- observation, external certificate). It is never inferred.
  source text NOT NULL,
  note text NOT NULL DEFAULT '',
  assessed_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS corporate_competency_evidence_learner_idx
  ON corporate_competency_evidence (tenant_id, learner_user_id, competency_id, created_at DESC);

-- Per-learner course completion derived from the learning module. Never written
-- by this module; security_invoker keeps the caller's RLS on base tables.
CREATE OR REPLACE VIEW corporate_course_completion
WITH (security_invoker = true) AS
  SELECT
    e.tenant_id,
    o.course_id,
    e.learner_user_id,
    e.state AS enrollment_state,
    COALESCE(req.total, 0) AS required_lessons,
    COALESCE(req.done, 0) AS completed_lessons,
    CASE WHEN COALESCE(req.total, 0) = 0 THEN 0
         ELSE LEAST(100, COALESCE(req.done, 0) * 100 / req.total) END AS completion_percent,
    req.completed_at
  FROM course_enrollments e
  JOIN course_offerings o ON o.id = e.offering_id AND o.tenant_id = e.tenant_id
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

-- ---------------------------------------------------------------------------
-- Community
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS community_settings (
  tenant_id uuid PRIMARY KEY REFERENCES tenants(id) ON DELETE CASCADE,
  leaderboard_opt_in_enabled boolean NOT NULL DEFAULT false,
  require_guardian_consent boolean NOT NULL DEFAULT true,
  max_post_length integer NOT NULL DEFAULT 2000 CHECK (max_post_length BETWEEN 200 AND 10000),
  posts_per_hour integer NOT NULL DEFAULT 30 CHECK (posts_per_hour BETWEEN 1 AND 600),
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS community_groups (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  name text NOT NULL,
  description text NOT NULL DEFAULT '',
  join_policy text NOT NULL DEFAULT 'request' CHECK (join_policy IN ('open', 'invite', 'request')),
  visibility text NOT NULL DEFAULT 'members' CHECK (visibility IN ('tenant', 'members')),
  state text NOT NULL DEFAULT 'active' CHECK (state IN ('active', 'archived')),
  created_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, name)
);

CREATE TABLE IF NOT EXISTS community_group_members (
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  group_id uuid NOT NULL REFERENCES community_groups(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  role text NOT NULL DEFAULT 'member' CHECK (role IN ('member', 'moderator')),
  state text NOT NULL DEFAULT 'active' CHECK (state IN ('active', 'pending', 'blocked', 'expired')),
  expires_at timestamptz,
  joined_at timestamptz NOT NULL DEFAULT now(),
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (group_id, user_id)
);
CREATE INDEX IF NOT EXISTS community_group_members_user_idx
  ON community_group_members (tenant_id, user_id, state);

CREATE TABLE IF NOT EXISTS community_posts (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  group_id uuid NOT NULL REFERENCES community_groups(id) ON DELETE CASCADE,
  author_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  parent_id uuid REFERENCES community_posts(id) ON DELETE CASCADE,
  body text NOT NULL,
  state text NOT NULL DEFAULT 'visible' CHECK (state IN ('visible', 'hidden', 'removed')),
  removed_reason text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS community_posts_group_idx
  ON community_posts (tenant_id, group_id, created_at DESC);
CREATE INDEX IF NOT EXISTS community_posts_author_idx
  ON community_posts (tenant_id, author_user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS community_events (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  group_id uuid NOT NULL REFERENCES community_groups(id) ON DELETE CASCADE,
  title text NOT NULL,
  description text NOT NULL DEFAULT '',
  starts_at timestamptz NOT NULL,
  ends_at timestamptz NOT NULL,
  location text NOT NULL DEFAULT '',
  state text NOT NULL DEFAULT 'scheduled' CHECK (state IN ('scheduled', 'cancelled', 'completed')),
  created_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CHECK (ends_at >= starts_at)
);

CREATE TABLE IF NOT EXISTS community_event_rsvps (
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  event_id uuid NOT NULL REFERENCES community_events(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  state text NOT NULL DEFAULT 'going' CHECK (state IN ('going', 'declined', 'attended')),
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (event_id, user_id)
);

CREATE TABLE IF NOT EXISTS community_reports (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  target_type text NOT NULL CHECK (target_type IN ('post', 'member', 'event')),
  target_id uuid NOT NULL,
  reporter_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  reason_code text NOT NULL,
  note text NOT NULL DEFAULT '',
  state text NOT NULL DEFAULT 'open' CHECK (state IN ('open', 'resolved', 'dismissed')),
  resolution_action text NOT NULL DEFAULT '',
  resolution_note text NOT NULL DEFAULT '',
  resolved_by uuid REFERENCES users(id) ON DELETE SET NULL,
  resolved_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS community_reports_queue_idx
  ON community_reports (tenant_id, state, created_at);
CREATE UNIQUE INDEX IF NOT EXISTS community_reports_dedup_idx
  ON community_reports (tenant_id, reporter_user_id, target_type, target_id)
  WHERE state = 'open';

CREATE TABLE IF NOT EXISTS community_moderation_actions (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  report_id uuid REFERENCES community_reports(id) ON DELETE SET NULL,
  target_type text NOT NULL CHECK (target_type IN ('post', 'member', 'event')),
  target_id uuid NOT NULL,
  action text NOT NULL CHECK (action IN ('hide', 'remove', 'restore', 'block', 'dismiss')),
  reason text NOT NULL DEFAULT '',
  actor_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS community_moderation_actions_tenant_idx
  ON community_moderation_actions (tenant_id, created_at DESC);

CREATE TABLE IF NOT EXISTS community_appeals (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  action_id uuid NOT NULL REFERENCES community_moderation_actions(id) ON DELETE CASCADE,
  author_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  reason text NOT NULL,
  state text NOT NULL DEFAULT 'open' CHECK (state IN ('open', 'upheld', 'reversed')),
  resolved_by uuid REFERENCES users(id) ON DELETE SET NULL,
  resolved_at timestamptz,
  resolution_note text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (action_id, author_user_id)
);

CREATE TABLE IF NOT EXISTS community_blocks (
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  blocker_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  blocked_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (blocker_user_id, blocked_user_id),
  CHECK (blocker_user_id <> blocked_user_id)
);

-- Guardian consent is recorded inside the community context. A learner may
-- participate only when the tenant requires consent and a granted record exists.
CREATE TABLE IF NOT EXISTS community_consents (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  policy text NOT NULL,
  granted boolean NOT NULL DEFAULT false,
  granted_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  revoked_at timestamptz
);
CREATE INDEX IF NOT EXISTS community_consents_user_idx
  ON community_consents (tenant_id, user_id, policy, created_at DESC);

CREATE TABLE IF NOT EXISTS community_points (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  -- event_key deduplicates eligible learning events so replay cannot inflate.
  event_key text NOT NULL,
  points integer NOT NULL CHECK (points BETWEEN -1000 AND 1000),
  source text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, user_id, event_key)
);

CREATE TABLE IF NOT EXISTS community_badges (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  key text NOT NULL,
  name text NOT NULL,
  description text NOT NULL DEFAULT '',
  threshold_points integer NOT NULL CHECK (threshold_points > 0),
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, key)
);

CREATE TABLE IF NOT EXISTS community_user_badges (
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  badge_id uuid NOT NULL REFERENCES community_badges(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  awarded_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (badge_id, user_id)
);

CREATE TABLE IF NOT EXISTS community_leaderboard_optins (
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  opted_in boolean NOT NULL DEFAULT false,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, user_id)
);

-- Membership roles resolved from tenancy, used only to apply child-privacy
-- defaults in the community application. Read-only projection.
CREATE OR REPLACE VIEW community_member_roles
WITH (security_invoker = true) AS
  SELECT m.tenant_id, m.user_id, m.role, m.status
  FROM memberships m;

-- ---------------------------------------------------------------------------
-- RLS and grants
-- ---------------------------------------------------------------------------

DO $$
DECLARE
  t text;
  tables text[] := ARRAY[
    'corporate_groups', 'corporate_group_members', 'corporate_programs',
    'corporate_competencies', 'corporate_paths', 'corporate_path_items',
    'corporate_assignments', 'corporate_competency_evidence',
    'community_settings', 'community_groups', 'community_group_members',
    'community_posts', 'community_events', 'community_event_rsvps',
    'community_reports', 'community_moderation_actions', 'community_appeals',
    'community_blocks', 'community_consents', 'community_points',
    'community_badges', 'community_user_badges', 'community_leaderboard_optins'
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
  corporate_groups, corporate_group_members, corporate_programs,
  corporate_competencies, corporate_paths, corporate_path_items,
  corporate_assignments, corporate_competency_evidence, community_settings,
  community_groups, community_group_members, community_posts,
  community_events, community_event_rsvps, community_reports,
  community_moderation_actions, community_appeals, community_blocks,
  community_consents, community_points, community_badges,
  community_user_badges, community_leaderboard_optins
TO dexotic_app;

GRANT SELECT ON corporate_course_completion, community_member_roles TO dexotic_app;

-- The runtime role receives ALL on new relations through the default
-- privileges in 000004, which also covers views. These projections are
-- read-only, so strip the write grants the default left behind.
REVOKE INSERT, UPDATE, DELETE ON
  corporate_course_completion, community_member_roles
FROM dexotic_app;

-- +goose StatementEnd
