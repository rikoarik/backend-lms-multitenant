-- +goose Up
-- +goose StatementBegin
-- 000010_assessment — WP05 evaluation: question bank and pools, assessments
-- with immutable published rules, server-timed attempts and answer snapshots,
-- assignments with rubrics and submissions, grade publication plus append-only
-- revision history, and CBT exam sessions/incidents/accommodations.
--
-- Published assessment rules are immutable at the database level (trigger), the
-- same guarantee WP02 applies to plan versions and WP04 to course versions.
-- Answer keys never live on the attempt row: only the reviewed attempt exposes
-- them, and only the grading application layer reads that projection.
-- Payment, certificates and reporting remain in later work packages.


CREATE TABLE IF NOT EXISTS question_pools (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  branch_id uuid REFERENCES branches(id) ON DELETE SET NULL,
  course_id uuid REFERENCES courses(id) ON DELETE SET NULL,
  title text NOT NULL,
  description text NOT NULL DEFAULT '',
  created_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS question_pools_tenant_course_idx ON question_pools (tenant_id, course_id);

CREATE TABLE IF NOT EXISTS question_bank_questions (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  branch_id uuid REFERENCES branches(id) ON DELETE SET NULL,
  course_id uuid REFERENCES courses(id) ON DELETE SET NULL,
  kind text NOT NULL
    CHECK (kind IN ('single_choice', 'multiple_choice', 'true_false', 'short_answer', 'essay')),
  prompt text NOT NULL,
  -- options is a JSON array of {"id","label"} documented by the OpenAPI schema.
  options jsonb NOT NULL DEFAULT '[]'::jsonb,
  -- correct_options holds option ids for choice kinds; acceptable_answers holds
  -- normalized strings for short_answer. Essay questions have neither.
  correct_options jsonb NOT NULL DEFAULT '[]'::jsonb,
  acceptable_answers jsonb NOT NULL DEFAULT '[]'::jsonb,
  points integer NOT NULL DEFAULT 1 CHECK (points > 0),
  subject text NOT NULL DEFAULT '',
  difficulty text NOT NULL DEFAULT 'medium'
    CHECK (difficulty IN ('easy', 'medium', 'hard')),
  status text NOT NULL DEFAULT 'draft'
    CHECK (status IN ('draft', 'approved', 'retired')),
  explanation text NOT NULL DEFAULT '',
  created_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS question_bank_tenant_course_idx ON question_bank_questions (tenant_id, course_id, status);

CREATE TABLE IF NOT EXISTS question_pool_members (
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  pool_id uuid NOT NULL REFERENCES question_pools(id) ON DELETE CASCADE,
  question_id uuid NOT NULL REFERENCES question_bank_questions(id) ON DELETE CASCADE,
  position integer NOT NULL DEFAULT 0 CHECK (position >= 0),
  PRIMARY KEY (pool_id, question_id)
);
CREATE INDEX IF NOT EXISTS question_pool_members_question_idx ON question_pool_members (tenant_id, question_id);

CREATE TABLE IF NOT EXISTS assessments (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  branch_id uuid REFERENCES branches(id) ON DELETE SET NULL,
  course_id uuid NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
  pool_id uuid REFERENCES question_pools(id) ON DELETE SET NULL,
  title text NOT NULL,
  status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published')),
  attempts_allowed integer NOT NULL DEFAULT 1 CHECK (attempts_allowed BETWEEN 1 AND 10),
  time_limit_minutes integer NOT NULL DEFAULT 30 CHECK (time_limit_minutes BETWEEN 1 AND 600),
  question_count integer NOT NULL DEFAULT 0 CHECK (question_count >= 0),
  randomize boolean NOT NULL DEFAULT false,
  pass_score integer NOT NULL DEFAULT 0 CHECK (pass_score >= 0),
  total_points integer NOT NULL DEFAULT 0 CHECK (total_points >= 0),
  release text NOT NULL DEFAULT 'manual'
    CHECK (release IN ('immediate', 'after_close', 'manual')),
  allowed_resources jsonb NOT NULL DEFAULT '[]'::jsonb,
  ai_restriction text NOT NULL DEFAULT 'disabled during an attempt',
  published_at timestamptz,
  created_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS assessments_tenant_course_idx ON assessments (tenant_id, course_id, status);

CREATE TABLE IF NOT EXISTS assessment_attempts (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  assessment_id uuid NOT NULL REFERENCES assessments(id) ON DELETE CASCADE,
  offering_id uuid REFERENCES course_offerings(id) ON DELETE SET NULL,
  learner_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  attempt_number integer NOT NULL CHECK (attempt_number > 0),
  state text NOT NULL DEFAULT 'in_progress'
    CHECK (state IN ('in_progress', 'submitted', 'graded', 'released', 'withheld', 'expired')),
  started_at timestamptz NOT NULL,
  deadline_at timestamptz,
  submitted_at timestamptz,
  autosaved_at timestamptz,
  objective_score integer NOT NULL DEFAULT 0 CHECK (objective_score >= 0),
  manual_score integer NOT NULL DEFAULT 0 CHECK (manual_score >= 0),
  total_score integer NOT NULL DEFAULT 0 CHECK (total_score >= 0),
  incident_flag boolean NOT NULL DEFAULT false,
  released_at timestamptz,
  released_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (assessment_id, learner_user_id, attempt_number)
);
CREATE INDEX IF NOT EXISTS assessment_attempts_tenant_learner_idx
  ON assessment_attempts (tenant_id, learner_user_id, assessment_id);
CREATE INDEX IF NOT EXISTS assessment_attempts_tenant_state_idx
  ON assessment_attempts (tenant_id, assessment_id, state, submitted_at);

CREATE TABLE IF NOT EXISTS attempt_answers (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  attempt_id uuid NOT NULL REFERENCES assessment_attempts(id) ON DELETE CASCADE,
  question_id uuid NOT NULL REFERENCES question_bank_questions(id) ON DELETE RESTRICT,
  -- Snapshots keep a submitted attempt stable even if the bank later changes.
  prompt_snapshot text NOT NULL,
  kind_snapshot text NOT NULL,
  options_snapshot jsonb NOT NULL DEFAULT '[]'::jsonb,
  correct_snapshot jsonb NOT NULL DEFAULT '[]'::jsonb,
  acceptable_snapshot jsonb NOT NULL DEFAULT '[]'::jsonb,
  max_points integer NOT NULL DEFAULT 1 CHECK (max_points > 0),
  answer jsonb NOT NULL DEFAULT '[]'::jsonb,
  flagged boolean NOT NULL DEFAULT false,
  awarded_points integer CHECK (awarded_points >= 0),
  feedback text NOT NULL DEFAULT '',
  graded_by uuid REFERENCES users(id) ON DELETE SET NULL,
  graded_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (attempt_id, question_id)
);

CREATE TABLE IF NOT EXISTS assignments (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  branch_id uuid REFERENCES branches(id) ON DELETE SET NULL,
  course_id uuid NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
  title text NOT NULL,
  instructions text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'open', 'closed')),
  due_at timestamptz,
  timezone text NOT NULL DEFAULT 'UTC',
  late_policy text NOT NULL DEFAULT '',
  feedback_mode text NOT NULL DEFAULT 'text',
  -- rubric is a JSON array of {"id","criterion","weight","levels":[...]}.
  rubric jsonb NOT NULL DEFAULT '[]'::jsonb,
  created_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS assignments_tenant_course_idx ON assignments (tenant_id, course_id, status);

CREATE TABLE IF NOT EXISTS assignment_submissions (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  assignment_id uuid NOT NULL REFERENCES assignments(id) ON DELETE CASCADE,
  learner_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  state text NOT NULL DEFAULT 'draft'
    CHECK (state IN ('draft', 'submitted', 'returned', 'resubmitted', 'late')),
  text_content text NOT NULL DEFAULT '',
  submitted_at timestamptz,
  grade_score integer CHECK (grade_score >= 0),
  grade_feedback text NOT NULL DEFAULT '',
  graded_by uuid REFERENCES users(id) ON DELETE SET NULL,
  graded_at timestamptz,
  grade_revision_reason text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (assignment_id, learner_user_id)
);
CREATE INDEX IF NOT EXISTS assignment_submissions_tenant_learner_idx
  ON assignment_submissions (tenant_id, learner_user_id);

CREATE TABLE IF NOT EXISTS grade_publications (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  assessment_id uuid NOT NULL REFERENCES assessments(id) ON DELETE CASCADE,
  learner_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  published_by uuid REFERENCES users(id) ON DELETE SET NULL,
  reason text NOT NULL,
  published_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (assessment_id, learner_user_id)
);

CREATE TABLE IF NOT EXISTS grade_revisions (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  assessment_id uuid REFERENCES assessments(id) ON DELETE SET NULL,
  assignment_id uuid REFERENCES assignments(id) ON DELETE SET NULL,
  attempt_id uuid REFERENCES assessment_attempts(id) ON DELETE SET NULL,
  submission_id uuid REFERENCES assignment_submissions(id) ON DELETE SET NULL,
  learner_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  actor_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
  previous_score integer,
  new_score integer,
  reason text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS grade_revisions_tenant_ref_idx ON grade_revisions (tenant_id, assessment_id, created_at DESC);

CREATE TABLE IF NOT EXISTS exam_sessions (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  branch_id uuid REFERENCES branches(id) ON DELETE SET NULL,
  course_id uuid NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
  offering_id uuid REFERENCES course_offerings(id) ON DELETE SET NULL,
  pool_id uuid REFERENCES question_pools(id) ON DELETE SET NULL,
  title text NOT NULL,
  question_count integer NOT NULL DEFAULT 0 CHECK (question_count >= 0),
  capacity integer NOT NULL DEFAULT 0 CHECK (capacity >= 0),
  window_start timestamptz NOT NULL,
  window_end timestamptz NOT NULL,
  timezone text NOT NULL DEFAULT 'UTC',
  state text NOT NULL DEFAULT 'scheduled'
    CHECK (state IN ('scheduled', 'live', 'closed', 'canceled')),
  eligibility_note text NOT NULL DEFAULT '',
  created_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CHECK (window_end > window_start)
);
CREATE INDEX IF NOT EXISTS exam_sessions_tenant_window_idx ON exam_sessions (tenant_id, window_start);

CREATE TABLE IF NOT EXISTS exam_registrations (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  session_id uuid NOT NULL REFERENCES exam_sessions(id) ON DELETE CASCADE,
  learner_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  state text NOT NULL DEFAULT 'registered'
    CHECK (state IN ('invited', 'registered', 'attended', 'absent')),
  accommodation_minutes integer NOT NULL DEFAULT 0 CHECK (accommodation_minutes >= 0),
  accommodation_expires_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (session_id, learner_user_id)
);

CREATE TABLE IF NOT EXISTS exam_incidents (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  session_id uuid NOT NULL REFERENCES exam_sessions(id) ON DELETE CASCADE,
  learner_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  signal text NOT NULL CHECK (signal IN ('connection_loss', 'focus_change', 'network_flap')),
  occurred_at timestamptz NOT NULL,
  duration_seconds integer NOT NULL DEFAULT 0 CHECK (duration_seconds >= 0),
  state text NOT NULL DEFAULT 'open' CHECK (state IN ('open', 'reviewed', 'dismissed')),
  accommodation_minutes integer NOT NULL DEFAULT 0 CHECK (accommodation_minutes >= 0),
  accommodation_granted_at timestamptz,
  accommodation_expires_at timestamptz,
  decision text CHECK (decision IN ('dismiss', 'uphold')),
  decision_reason text NOT NULL DEFAULT '',
  decided_by uuid REFERENCES users(id) ON DELETE SET NULL,
  decided_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS exam_incidents_tenant_state_idx ON exam_incidents (tenant_id, state, occurred_at DESC);

CREATE TABLE IF NOT EXISTS exam_incident_events (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  incident_id uuid NOT NULL REFERENCES exam_incidents(id) ON DELETE CASCADE,
  actor_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
  action text NOT NULL,
  detail text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS exam_incident_events_incident_idx ON exam_incident_events (tenant_id, incident_id, created_at);

-- ---------------------------------------------------------------------------
-- Immutability guards
-- ---------------------------------------------------------------------------
CREATE OR REPLACE FUNCTION assessment_rules_guard() RETURNS trigger AS $$
BEGIN
  IF OLD.status = 'published' THEN
    IF NEW.course_id IS DISTINCT FROM OLD.course_id
       OR NEW.title IS DISTINCT FROM OLD.title
       OR NEW.attempts_allowed IS DISTINCT FROM OLD.attempts_allowed
       OR NEW.time_limit_minutes IS DISTINCT FROM OLD.time_limit_minutes
       OR NEW.question_count IS DISTINCT FROM OLD.question_count
       OR NEW.randomize IS DISTINCT FROM OLD.randomize
       OR NEW.pass_score IS DISTINCT FROM OLD.pass_score
       OR NEW.total_points IS DISTINCT FROM OLD.total_points
       OR NEW.release IS DISTINCT FROM OLD.release
       OR NEW.allowed_resources IS DISTINCT FROM OLD.allowed_resources
       OR NEW.ai_restriction IS DISTINCT FROM OLD.ai_restriction
       OR NEW.pool_id IS DISTINCT FROM OLD.pool_id THEN
      RAISE EXCEPTION 'published assessment rules are immutable';
    END IF;
    IF NEW.status <> 'published' THEN
      RAISE EXCEPTION 'published assessments cannot be unpublished';
    END IF;
  END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS assessments_rules_guard ON assessments;
CREATE TRIGGER assessments_rules_guard
  BEFORE UPDATE ON assessments
  FOR EACH ROW EXECUTE FUNCTION assessment_rules_guard();

CREATE OR REPLACE FUNCTION grade_revision_guard() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION 'grade revisions are append-only';
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS grade_revisions_append_only ON grade_revisions;
CREATE TRIGGER grade_revisions_append_only
  BEFORE UPDATE OR DELETE ON grade_revisions
  FOR EACH ROW EXECUTE FUNCTION grade_revision_guard();

CREATE OR REPLACE FUNCTION exam_incident_event_guard() RETURNS trigger AS $$
BEGIN
  RAISE EXCEPTION 'exam incident history is append-only';
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS exam_incident_events_append_only ON exam_incident_events;
CREATE TRIGGER exam_incident_events_append_only
  BEFORE UPDATE OR DELETE ON exam_incident_events
  FOR EACH ROW EXECUTE FUNCTION exam_incident_event_guard();

-- ---------------------------------------------------------------------------
-- RLS: tenant scope on every table. Question banks and assessment content are
-- never publicly readable; a released grade is delivered through the
-- authenticated learner endpoints, not a public policy.
-- ---------------------------------------------------------------------------
DO $$
DECLARE
  t text;
  tables text[] := ARRAY[
    'question_pools', 'question_bank_questions', 'question_pool_members',
    'assessments', 'assessment_attempts', 'attempt_answers',
    'assignments', 'assignment_submissions',
    'grade_publications', 'grade_revisions',
    'exam_sessions', 'exam_registrations', 'exam_incidents', 'exam_incident_events'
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
  question_pools, question_bank_questions, question_pool_members,
  assessments, assessment_attempts, attempt_answers,
  assignments, assignment_submissions,
  grade_publications, grade_revisions,
  exam_sessions, exam_registrations, exam_incidents, exam_incident_events
TO dexotic_app;

-- +goose StatementEnd
