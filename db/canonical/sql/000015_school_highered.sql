-- +goose Up
-- +goose StatementBegin
-- 000015_school_highered — WP10 school and higher-education sector tables.
--
-- School: verified school guardian access with consent, academic years/terms,
-- classes with subject/course mapping, roster, server-computed attendance and
-- report-card snapshots, promotion history. SPP invoices are NOT modelled here:
-- the commerce/InvoicePort owner (WP07/G1) has not shipped an adapter, so the
-- school application fails closed instead of inventing a price or a ledger.
--
-- Higher education: study programs, curriculum with SKS metadata, semesters
-- with a configurable maximum SKS policy, offerings/lecturers, KRS submission
-- and approval, and semester reports/transcript snapshots. No national SIAKAD
-- or PDDikti integration is claimed.
--
-- Released grades are read through a security-invoker projection over the
-- assessment module. This migration never writes learning/assessment rows.
-- Forward-only; no down migration by policy.


-- ---------------------------------------------------------------------------
-- School
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS school_academic_years (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  name text NOT NULL,
  starts_at date NOT NULL,
  ends_at date NOT NULL,
  state text NOT NULL DEFAULT 'draft' CHECK (state IN ('draft', 'open', 'closed')),
  -- grading_scale is tenant/period configured policy: [{ "min": 90, "label": "A" }].
  -- It is never hardcoded in the application.
  grading_scale jsonb NOT NULL DEFAULT '[]'::jsonb,
  created_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CHECK (ends_at >= starts_at)
);
CREATE INDEX IF NOT EXISTS school_academic_years_tenant_idx
  ON school_academic_years (tenant_id, starts_at DESC);

CREATE TABLE IF NOT EXISTS school_terms (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  academic_year_id uuid NOT NULL REFERENCES school_academic_years(id) ON DELETE CASCADE,
  name text NOT NULL,
  sequence integer NOT NULL CHECK (sequence BETWEEN 1 AND 20),
  starts_at date NOT NULL,
  ends_at date NOT NULL,
  state text NOT NULL DEFAULT 'planned' CHECK (state IN ('planned', 'active', 'closed')),
  grading_scale jsonb NOT NULL DEFAULT '[]'::jsonb,
  reopened_at timestamptz,
  reopened_reason text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CHECK (ends_at >= starts_at),
  UNIQUE (tenant_id, academic_year_id, sequence)
);
CREATE UNIQUE INDEX IF NOT EXISTS school_terms_one_active_idx
  ON school_terms (tenant_id, academic_year_id) WHERE state = 'active';
CREATE INDEX IF NOT EXISTS school_terms_tenant_idx ON school_terms (tenant_id, starts_at DESC);

CREATE TABLE IF NOT EXISTS school_classes (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  branch_id uuid REFERENCES branches(id) ON DELETE SET NULL,
  term_id uuid NOT NULL REFERENCES school_terms(id) ON DELETE CASCADE,
  name text NOT NULL,
  homeroom_teacher_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
  room text NOT NULL DEFAULT '',
  capacity integer NOT NULL DEFAULT 0 CHECK (capacity >= 0),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, term_id, name)
);
CREATE INDEX IF NOT EXISTS school_classes_tenant_term_idx ON school_classes (tenant_id, term_id);

CREATE TABLE IF NOT EXISTS school_class_subjects (
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  class_id uuid NOT NULL REFERENCES school_classes(id) ON DELETE CASCADE,
  subject_name text NOT NULL,
  -- course_id points at the learning module's course; no cross-module FK.
  course_id uuid,
  PRIMARY KEY (class_id, subject_name)
);

CREATE TABLE IF NOT EXISTS school_roster_members (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  class_id uuid NOT NULL REFERENCES school_classes(id) ON DELETE CASCADE,
  user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  member_role text NOT NULL CHECK (member_role IN ('teacher', 'learner')),
  state text NOT NULL DEFAULT 'active' CHECK (state IN ('active', 'pending', 'transferred')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, class_id, user_id)
);
CREATE INDEX IF NOT EXISTS school_roster_members_tenant_user_idx
  ON school_roster_members (tenant_id, user_id);

-- School-scoped guardian authority. The global identity guardian_links table is
-- owned by WP02 and has no application port in this build; the school context
-- therefore records the verified school relationship plus the consent basis it
-- relies on. Cross-context reconciliation is an explicit lead/G1 decision.
CREATE TABLE IF NOT EXISTS school_guardians (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  guardian_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  learner_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  relationship text NOT NULL DEFAULT '',
  state text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'verified', 'revoked')),
  consent_state text NOT NULL DEFAULT 'pending'
    CHECK (consent_state IN ('pending', 'granted', 'revoked', 'not_required')),
  consent_policy text NOT NULL DEFAULT '',
  consent_granted_at timestamptz,
  consent_revoked_at timestamptz,
  verified_at timestamptz,
  verified_by uuid REFERENCES users(id) ON DELETE SET NULL,
  revoked_at timestamptz,
  revoke_reason text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CHECK (guardian_user_id <> learner_user_id),
  UNIQUE (tenant_id, guardian_user_id, learner_user_id)
);
CREATE INDEX IF NOT EXISTS school_guardians_tenant_learner_idx
  ON school_guardians (tenant_id, learner_user_id, state);

CREATE TABLE IF NOT EXISTS school_attendance (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  class_id uuid NOT NULL REFERENCES school_classes(id) ON DELETE CASCADE,
  term_id uuid NOT NULL REFERENCES school_terms(id) ON DELETE CASCADE,
  learner_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  session_date date NOT NULL,
  state text NOT NULL CHECK (state IN ('present', 'absent', 'late', 'excused')),
  source text NOT NULL DEFAULT 'manual' CHECK (source IN ('manual', 'live')),
  minutes integer NOT NULL DEFAULT 0 CHECK (minutes >= 0),
  correction_reason text NOT NULL DEFAULT '',
  recorded_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, class_id, learner_user_id, session_date)
);
CREATE INDEX IF NOT EXISTS school_attendance_tenant_term_idx
  ON school_attendance (tenant_id, term_id, session_date);

CREATE TABLE IF NOT EXISTS school_report_cards (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  term_id uuid NOT NULL REFERENCES school_terms(id) ON DELETE CASCADE,
  learner_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  state text NOT NULL DEFAULT 'draft' CHECK (state IN ('draft', 'published', 'superseded')),
  -- snapshot is the frozen server-computed report card at publication time.
  snapshot jsonb NOT NULL DEFAULT '{}'::jsonb,
  revision integer NOT NULL DEFAULT 1 CHECK (revision > 0),
  computed_at timestamptz NOT NULL DEFAULT now(),
  published_at timestamptz,
  published_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, term_id, learner_user_id)
);

CREATE TABLE IF NOT EXISTS school_promotions (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  from_term_id uuid NOT NULL REFERENCES school_terms(id) ON DELETE RESTRICT,
  to_term_id uuid NOT NULL REFERENCES school_terms(id) ON DELETE RESTRICT,
  learner_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  from_class_id uuid REFERENCES school_classes(id) ON DELETE SET NULL,
  to_class_id uuid REFERENCES school_classes(id) ON DELETE SET NULL,
  state text NOT NULL CHECK (state IN ('promoted', 'retained', 'graduated')),
  reason text NOT NULL DEFAULT '',
  actor_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, from_term_id, learner_user_id)
);

-- ---------------------------------------------------------------------------
-- Higher education
-- ---------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS he_programs (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  branch_id uuid REFERENCES branches(id) ON DELETE SET NULL,
  code text NOT NULL,
  name text NOT NULL,
  degree_level text NOT NULL DEFAULT '',
  total_credits integer NOT NULL DEFAULT 0 CHECK (total_credits >= 0),
  semester_count integer NOT NULL DEFAULT 0 CHECK (semester_count >= 0),
  state text NOT NULL DEFAULT 'draft' CHECK (state IN ('draft', 'active', 'archived')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, code)
);

CREATE TABLE IF NOT EXISTS he_curriculum_courses (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  program_id uuid NOT NULL REFERENCES he_programs(id) ON DELETE CASCADE,
  code text NOT NULL,
  title text NOT NULL,
  -- SKS = Indonesian credit unit. The value is academic metadata, set by the
  -- institution, never inferred from course duration.
  sks integer NOT NULL CHECK (sks BETWEEN 1 AND 12),
  semester_index integer NOT NULL DEFAULT 1 CHECK (semester_index BETWEEN 1 AND 20),
  prerequisite text NOT NULL DEFAULT '',
  required boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, program_id, code)
);

CREATE TABLE IF NOT EXISTS he_semesters (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  program_id uuid NOT NULL REFERENCES he_programs(id) ON DELETE CASCADE,
  code text NOT NULL,
  name text NOT NULL,
  starts_at date NOT NULL,
  ends_at date NOT NULL,
  -- max_sks is the approved study-plan limit for this period. It is configured
  -- per semester by the institution; the application never hardcodes a limit.
  max_sks integer NOT NULL CHECK (max_sks BETWEEN 1 AND 40),
  grading_scale jsonb NOT NULL DEFAULT '[]'::jsonb,
  state text NOT NULL DEFAULT 'draft' CHECK (state IN ('draft', 'open', 'closed')),
  reopened_at timestamptz,
  reopened_reason text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CHECK (ends_at >= starts_at),
  UNIQUE (tenant_id, program_id, code)
);
CREATE UNIQUE INDEX IF NOT EXISTS he_semesters_one_open_idx
  ON he_semesters (tenant_id, program_id) WHERE state = 'open';

CREATE TABLE IF NOT EXISTS he_offerings (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  semester_id uuid NOT NULL REFERENCES he_semesters(id) ON DELETE CASCADE,
  program_id uuid NOT NULL REFERENCES he_programs(id) ON DELETE CASCADE,
  curriculum_course_id uuid REFERENCES he_curriculum_courses(id) ON DELETE SET NULL,
  -- course_id points at the learning module's course; no cross-module FK.
  course_id uuid,
  code text NOT NULL,
  title text NOT NULL,
  sks integer NOT NULL CHECK (sks BETWEEN 1 AND 12),
  lecturer_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
  capacity integer NOT NULL DEFAULT 0 CHECK (capacity >= 0),
  state text NOT NULL DEFAULT 'draft' CHECK (state IN ('draft', 'open', 'closed')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, semester_id, code)
);

CREATE TABLE IF NOT EXISTS he_krs (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  semester_id uuid NOT NULL REFERENCES he_semesters(id) ON DELETE CASCADE,
  learner_user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  state text NOT NULL DEFAULT 'draft'
    CHECK (state IN ('draft', 'submitted', 'approved', 'rejected')),
  total_sks integer NOT NULL DEFAULT 0 CHECK (total_sks >= 0),
  note text NOT NULL DEFAULT '',
  decided_by uuid REFERENCES users(id) ON DELETE SET NULL,
  decided_at timestamptz,
  decision_reason text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, semester_id, learner_user_id)
);

CREATE TABLE IF NOT EXISTS he_krs_items (
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  krs_id uuid NOT NULL REFERENCES he_krs(id) ON DELETE CASCADE,
  offering_id uuid NOT NULL REFERENCES he_offerings(id) ON DELETE CASCADE,
  sks integer NOT NULL CHECK (sks BETWEEN 1 AND 12),
  PRIMARY KEY (krs_id, offering_id)
);

-- ---------------------------------------------------------------------------
-- Read-only projections (security_invoker keeps the caller's RLS).
-- ---------------------------------------------------------------------------

-- Latest released result per learner/course. The school maps subjects to a
-- course; higher education maps approved KRS offerings to a course.
CREATE OR REPLACE VIEW academic_released_results
WITH (security_invoker = true) AS
  SELECT
    gp.tenant_id,
    gp.learner_user_id,
    a.course_id,
    a.id AS assessment_id,
    a.title AS assessment_title,
    at.total_score,
    a.total_points,
    CASE WHEN a.total_points > 0 THEN LEAST(100, at.total_score * 100 / a.total_points)
         ELSE 0 END AS score_percent,
    COALESCE(at.released_at, at.submitted_at, gp.published_at) AS released_at
  FROM grade_publications gp
  JOIN assessments a ON a.id = gp.assessment_id AND a.tenant_id = gp.tenant_id
  JOIN LATERAL (
    SELECT total_score, released_at, submitted_at
    FROM assessment_attempts
    WHERE tenant_id = gp.tenant_id AND assessment_id = gp.assessment_id
      AND learner_user_id = gp.learner_user_id
    ORDER BY submitted_at DESC NULLS LAST
    LIMIT 1
  ) at ON true;

CREATE OR REPLACE VIEW school_class_roster_view
WITH (security_invoker = true) AS
  SELECT
    r.tenant_id,
    r.class_id,
    r.user_id,
    r.member_role,
    r.state,
    COALESCE(NULLIF(u.display_name, ''), u.email::text, '') AS display_name,
    u.email::text AS email
  FROM school_roster_members r
  LEFT JOIN users u ON u.id = r.user_id;

-- HE semester results: approved KRS items joined to released results. A missing
-- result stays missing (NULL), never a fabricated zero.
CREATE OR REPLACE VIEW he_semester_results
WITH (security_invoker = true) AS
  SELECT
    k.tenant_id,
    k.semester_id,
    k.learner_user_id,
    o.id AS offering_id,
    o.code,
    o.title,
    o.sks,
    rr.score_percent,
    rr.released_at
  FROM he_krs k
  JOIN he_krs_items i ON i.krs_id = k.id AND i.tenant_id = k.tenant_id
  JOIN he_offerings o ON o.id = i.offering_id AND o.tenant_id = k.tenant_id
  LEFT JOIN LATERAL (
    SELECT score_percent, released_at
    FROM academic_released_results rr
    WHERE rr.tenant_id = k.tenant_id AND rr.learner_user_id = k.learner_user_id
      AND rr.course_id = o.course_id
    ORDER BY released_at DESC NULLS LAST
    LIMIT 1
  ) rr ON true
  WHERE k.state = 'approved' AND o.course_id IS NOT NULL;

-- ---------------------------------------------------------------------------
-- RLS and grants
-- ---------------------------------------------------------------------------

DO $$
DECLARE
  t text;
  tables text[] := ARRAY[
    'school_academic_years', 'school_terms', 'school_classes',
    'school_class_subjects', 'school_roster_members', 'school_guardians',
    'school_attendance', 'school_report_cards', 'school_promotions',
    'he_programs', 'he_curriculum_courses', 'he_semesters', 'he_offerings',
    'he_krs', 'he_krs_items'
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
  school_academic_years, school_terms, school_classes, school_class_subjects,
  school_roster_members, school_guardians, school_attendance,
  school_report_cards, school_promotions, he_programs, he_curriculum_courses,
  he_semesters, he_offerings, he_krs, he_krs_items
TO dexotic_app;

GRANT SELECT ON
  academic_released_results, school_class_roster_view, he_semester_results
TO dexotic_app;

-- The runtime role receives ALL on new relations through the default
-- privileges in 000004, which also covers views. These projections are
-- read-only, so strip the write grants the default left behind.
REVOKE INSERT, UPDATE, DELETE ON
  academic_released_results, school_class_roster_view, he_semester_results
FROM dexotic_app;

-- +goose StatementEnd
