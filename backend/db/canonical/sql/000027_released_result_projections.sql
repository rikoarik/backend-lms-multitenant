-- +goose Up
-- +goose StatementBegin
-- Conservative disclosure: select the latest attempt before checking release.
-- grade_publications remains a learner/assessment marker, not an attempt binding.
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
    SELECT total_score, state, released_at
    FROM assessment_attempts
    WHERE tenant_id = gp.tenant_id AND assessment_id = gp.assessment_id
      AND learner_user_id = gp.learner_user_id
    ORDER BY attempt_number DESC
    LIMIT 1
  ) at ON at.state = 'released' AND at.released_at IS NOT NULL
  JOIN LATERAL (
    SELECT o2.branch_id
    FROM course_enrollments e
    JOIN course_offerings o2 ON o2.id = e.offering_id AND o2.tenant_id = e.tenant_id
    WHERE e.tenant_id = gp.tenant_id AND e.learner_user_id = gp.learner_user_id
      AND o2.course_id = a.course_id AND e.state = 'enrolled'
    LIMIT 1
  ) o ON true;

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
    at.released_at AS released_at
  FROM grade_publications gp
  JOIN assessments a ON a.id = gp.assessment_id AND a.tenant_id = gp.tenant_id
  JOIN LATERAL (
    SELECT total_score, state, released_at
    FROM assessment_attempts
    WHERE tenant_id = gp.tenant_id AND assessment_id = gp.assessment_id
      AND learner_user_id = gp.learner_user_id
    ORDER BY attempt_number DESC
    LIMIT 1
  ) at ON at.state = 'released' AND at.released_at IS NOT NULL;
-- +goose StatementEnd
