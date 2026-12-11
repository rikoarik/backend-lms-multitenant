-- +goose Up
-- +goose StatementBegin
-- Existing offerings have no trustworthy historical version reference. Leave
-- them NULL for explicit reconciliation; learner content must fail closed.

ALTER TABLE course_offerings ADD COLUMN IF NOT EXISTS course_version_id uuid;
CREATE UNIQUE INDEX IF NOT EXISTS course_versions_tenant_course_id_unique
  ON course_versions (tenant_id, course_id, id);

ALTER TABLE course_offerings
  ADD CONSTRAINT course_offerings_version_scope_fk
  FOREIGN KEY (tenant_id, course_id, course_version_id)
  REFERENCES course_versions (tenant_id, course_id, id);

CREATE OR REPLACE FUNCTION protect_offering_version_pin() RETURNS trigger AS $$
BEGIN
  IF OLD.course_version_id IS NOT NULL AND NEW.course_version_id IS DISTINCT FROM OLD.course_version_id THEN
    RAISE EXCEPTION 'offering version pin is immutable';
  END IF;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER course_offering_version_pin_guard
  BEFORE UPDATE OF course_version_id ON course_offerings
  FOR EACH ROW EXECUTE FUNCTION protect_offering_version_pin();

CREATE OR REPLACE FUNCTION require_new_offering_version_pin() RETURNS trigger AS $$
BEGIN
  IF NEW.course_version_id IS NULL THEN
    RAISE EXCEPTION 'new offering requires a course version';
  END IF;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER course_offering_version_pin_required
  BEFORE INSERT ON course_offerings
  FOR EACH ROW EXECUTE FUNCTION require_new_offering_version_pin();

-- +goose StatementEnd
