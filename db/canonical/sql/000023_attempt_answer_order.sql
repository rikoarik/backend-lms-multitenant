-- +goose Up
-- +goose StatementBegin
-- Existing papers did not record their initial draw order. Preserve the order
-- the old reader used (created_at, id) for those rows; new papers store their
-- draw order explicitly. Deploy the matching API with this migration.

ALTER TABLE attempt_answers ADD COLUMN position integer;
WITH ranked AS (
  SELECT id, (row_number() OVER (PARTITION BY tenant_id, attempt_id ORDER BY created_at, id) - 1)::integer AS position
  FROM attempt_answers
)
UPDATE attempt_answers AS a SET position = ranked.position FROM ranked WHERE a.id = ranked.id;

ALTER TABLE attempt_answers ALTER COLUMN position SET NOT NULL;
ALTER TABLE attempt_answers ADD CONSTRAINT attempt_answers_position_nonnegative CHECK (position >= 0);
CREATE UNIQUE INDEX attempt_answers_attempt_position_unique ON attempt_answers (tenant_id, attempt_id, position);

CREATE FUNCTION protect_attempt_answer_position() RETURNS trigger AS $$
BEGIN
  IF NEW.position IS DISTINCT FROM OLD.position THEN
    RAISE EXCEPTION 'attempt answer position is immutable';
  END IF;
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER attempt_answer_position_guard
  BEFORE UPDATE OF position ON attempt_answers
  FOR EACH ROW EXECUTE FUNCTION protect_attempt_answer_position();

-- +goose StatementEnd
