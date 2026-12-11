-- +goose Up
-- +goose StatementBegin
-- 000008_learning — WP04 core: course authoring with immutable published
-- versions, offerings/cohorts with capacity and waitlist, enrollment
-- lifecycle, and learner progress/bookmarks.
--
-- Published course versions are immutable at the database level (trigger), the
-- same guarantee WP02 applies to published plan versions. Pricing, checkout and
-- paid eligibility are WP07 and are not modelled here (ADR-006).


CREATE TABLE IF NOT EXISTS courses (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  branch_id uuid REFERENCES branches(id) ON DELETE SET NULL,
  title text NOT NULL,
  objective text NOT NULL DEFAULT '',
  locale text NOT NULL DEFAULT 'id',
  visibility text NOT NULL DEFAULT 'private'
    CHECK (visibility IN ('private', 'tenant', 'public')),
  prerequisite text NOT NULL DEFAULT '',
  completion_rule text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'draft'
    CHECK (status IN ('draft', 'published', 'archived')),
  owner_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
  current_version_id uuid,
  draft_revision integer NOT NULL DEFAULT 1 CHECK (draft_revision > 0),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  published_at timestamptz,
  archived_at timestamptz
);
CREATE INDEX IF NOT EXISTS courses_tenant_updated_idx ON courses (tenant_id, updated_at DESC);
CREATE INDEX IF NOT EXISTS courses_tenant_branch_idx ON courses (tenant_id, branch_id);

CREATE TABLE IF NOT EXISTS course_sections (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  course_id uuid NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
  position integer NOT NULL CHECK (position >= 0),
  title text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (course_id, position)
);
CREATE INDEX IF NOT EXISTS course_sections_course_idx ON course_sections (tenant_id, course_id, position);

CREATE TABLE IF NOT EXISTS course_lessons (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  course_id uuid NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
  section_id uuid NOT NULL REFERENCES course_sections(id) ON DELETE CASCADE,
  position integer NOT NULL CHECK (position >= 0),
  title text NOT NULL,
  kind text NOT NULL DEFAULT 'content'
    CHECK (kind IN ('content', 'quiz', 'assignment')),
  required boolean NOT NULL DEFAULT true,
  duration_seconds integer NOT NULL DEFAULT 0 CHECK (duration_seconds >= 0),
  note text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (section_id, position)
);
CREATE INDEX IF NOT EXISTS course_lessons_course_idx ON course_lessons (tenant_id, course_id);

CREATE TABLE IF NOT EXISTS lesson_blocks (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  course_id uuid NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
  lesson_id uuid NOT NULL REFERENCES course_lessons(id) ON DELETE CASCADE,
  position integer NOT NULL CHECK (position >= 0),
  kind text NOT NULL
    CHECK (kind IN ('heading', 'paragraph', 'image', 'video', 'pdf', 'audio', 'embed', 'quiz')),
  title text NOT NULL DEFAULT '',
  body text NOT NULL DEFAULT '',
  alt text NOT NULL DEFAULT '',
  captions text NOT NULL DEFAULT '',
  -- Deliberately no FK: media_assets is owned by the media module. The id is
  -- validated against the tenant through the media status port on save.
  media_asset_id uuid,
  embed_url text NOT NULL DEFAULT '',
  required boolean NOT NULL DEFAULT false,
  note text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (lesson_id, position)
);
CREATE INDEX IF NOT EXISTS lesson_blocks_lesson_idx ON lesson_blocks (tenant_id, lesson_id, position);

CREATE TABLE IF NOT EXISTS course_versions (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  course_id uuid NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
  version integer NOT NULL CHECK (version > 0),
  status text NOT NULL DEFAULT 'published'
    CHECK (status IN ('published', 'superseded')),
  author_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
  change_summary jsonb NOT NULL DEFAULT '[]'::jsonb,
  -- Immutable snapshot of sections/lessons/blocks at publish time.
  content jsonb NOT NULL,
  published_at timestamptz NOT NULL DEFAULT now(),
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (course_id, version)
);
CREATE INDEX IF NOT EXISTS course_versions_course_idx ON course_versions (tenant_id, course_id, version DESC);

ALTER TABLE courses
  DROP CONSTRAINT IF EXISTS courses_current_version_fk;
ALTER TABLE courses
  ADD CONSTRAINT courses_current_version_fk
  FOREIGN KEY (current_version_id) REFERENCES course_versions(id) ON DELETE SET NULL;

CREATE TABLE IF NOT EXISTS course_offerings (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  course_id uuid NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
  branch_id uuid REFERENCES branches(id) ON DELETE SET NULL,
  mode text NOT NULL CHECK (mode IN ('instructor_led', 'self_paced', 'cohort')),
  cohort text,
  start_at timestamptz,
  end_at timestamptz,
  timezone text NOT NULL DEFAULT 'UTC',
  capacity integer NOT NULL DEFAULT 0 CHECK (capacity >= 0),
  enrollment_policy text NOT NULL DEFAULT 'invite'
    CHECK (enrollment_policy IN ('invite', 'open', 'approval')),
  access text NOT NULL DEFAULT 'invite'
    CHECK (access IN ('open', 'invite', 'paid')),
  access_duration text NOT NULL DEFAULT '',
  status text NOT NULL DEFAULT 'draft'
    CHECK (status IN ('draft', 'scheduled', 'active', 'full', 'canceled', 'closed')),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (tenant_id, course_id, cohort)
);
CREATE INDEX IF NOT EXISTS course_offerings_tenant_idx ON course_offerings (tenant_id, start_at);

CREATE TABLE IF NOT EXISTS course_enrollments (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  offering_id uuid NOT NULL REFERENCES course_offerings(id) ON DELETE CASCADE,
  learner_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
  learner_email text NOT NULL,
  state text NOT NULL DEFAULT 'invited'
    CHECK (state IN ('invited', 'waitlisted', 'enrolled', 'withdrawn', 'revoked', 'expired')),
  waitlist_position integer,
  note text NOT NULL DEFAULT '',
  invited_at timestamptz,
  enrolled_at timestamptz,
  ended_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (offering_id, learner_email)
);
CREATE INDEX IF NOT EXISTS course_enrollments_offering_idx ON course_enrollments (tenant_id, offering_id, state);
CREATE INDEX IF NOT EXISTS course_enrollments_learner_idx ON course_enrollments (tenant_id, learner_user_id);

CREATE TABLE IF NOT EXISTS lesson_progress (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  enrollment_id uuid NOT NULL REFERENCES course_enrollments(id) ON DELETE CASCADE,
  lesson_id uuid NOT NULL,
  state text NOT NULL DEFAULT 'in_progress'
    CHECK (state IN ('in_progress', 'completed')),
  seconds integer NOT NULL DEFAULT 0 CHECK (seconds >= 0),
  bookmarked boolean NOT NULL DEFAULT false,
  last_viewed_at timestamptz NOT NULL DEFAULT now(),
  completed_at timestamptz,
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (enrollment_id, lesson_id)
);
CREATE INDEX IF NOT EXISTS lesson_progress_enrollment_idx ON lesson_progress (tenant_id, enrollment_id);

-- ---------------------------------------------------------------------------
-- Published course versions are immutable. Only the status may move from
-- published to superseded when a newer version is published.
-- ---------------------------------------------------------------------------
CREATE OR REPLACE FUNCTION course_version_guard() RETURNS trigger AS $$
BEGIN
  IF TG_OP = 'DELETE' THEN
    RAISE EXCEPTION 'published course versions are immutable';
  END IF;
  IF NEW.content IS DISTINCT FROM OLD.content
     OR NEW.version IS DISTINCT FROM OLD.version
     OR NEW.course_id IS DISTINCT FROM OLD.course_id
     OR NEW.published_at IS DISTINCT FROM OLD.published_at
     OR NEW.change_summary IS DISTINCT FROM OLD.change_summary
     OR NEW.author_user_id IS DISTINCT FROM OLD.author_user_id THEN
    RAISE EXCEPTION 'published course versions are immutable';
  END IF;
  IF NEW.status NOT IN ('published', 'superseded') THEN
    RAISE EXCEPTION 'invalid course version status';
  END IF;
  RETURN NEW;
END $$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS course_versions_guard ON course_versions;
CREATE TRIGGER course_versions_guard
  BEFORE UPDATE OR DELETE ON course_versions
  FOR EACH ROW EXECUTE FUNCTION course_version_guard();

-- ---------------------------------------------------------------------------
-- RLS: tenant scope on every table, plus read-only public discovery for
-- published public courses and open offerings. The runtime role owns nothing.
-- ---------------------------------------------------------------------------
DO $$
DECLARE
  t text;
  tables text[] := ARRAY[
    'courses', 'course_sections', 'course_lessons', 'lesson_blocks',
    'course_versions', 'course_offerings', 'course_enrollments', 'lesson_progress'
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

DROP POLICY IF EXISTS courses_public_read ON courses;
CREATE POLICY courses_public_read ON courses FOR SELECT
  USING (visibility = 'public' AND status = 'published'
         AND nullif(current_setting('app.actor_id', true), '') <> '');

DROP POLICY IF EXISTS course_offerings_public_read ON course_offerings;
CREATE POLICY course_offerings_public_read ON course_offerings FOR SELECT
  USING (status IN ('scheduled', 'active', 'full') AND access <> 'invite'
         AND nullif(current_setting('app.actor_id', true), '') <> '');

GRANT SELECT, INSERT, UPDATE, DELETE ON
  courses, course_sections, course_lessons, lesson_blocks, course_versions,
  course_offerings, course_enrollments, lesson_progress
TO dexotic_app;

-- +goose StatementEnd
