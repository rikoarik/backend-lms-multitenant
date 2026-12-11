// Package postgres provides pgx implementations for the assessment module.
// Every query is tenant-qualified and runs inside the caller's scoped
// transaction so RLS applies.
package postgres

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	assessmentApp "github.com/dexotic/dexotic-lms/backend/internal/assessment/application"
	assessmentDomain "github.com/dexotic/dexotic-lms/backend/internal/assessment/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// Factory binds repositories to a scoped executor.
type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (f *Factory) For(exec db.Executor) assessmentApp.Repos { return &repos{exec: exec} }

type repos struct{ exec db.Executor }

func (r *repos) Questions() assessmentApp.QuestionRepo     { return &QuestionRepo{exec: r.exec} }
func (r *repos) Pools() assessmentApp.PoolRepo             { return &PoolRepo{exec: r.exec} }
func (r *repos) Assessments() assessmentApp.AssessmentRepo { return &AssessmentRepo{exec: r.exec} }
func (r *repos) Attempts() assessmentApp.AttemptRepo       { return &AttemptRepo{exec: r.exec} }
func (r *repos) Assignments() assessmentApp.AssignmentRepo { return &AssignmentRepo{exec: r.exec} }
func (r *repos) Submissions() assessmentApp.SubmissionRepo { return &SubmissionRepo{exec: r.exec} }
func (r *repos) Grades() assessmentApp.GradeRepo           { return &GradeRepo{exec: r.exec} }
func (r *repos) Exams() assessmentApp.ExamRepo             { return &ExamRepo{exec: r.exec} }

func nullUUID(id *uuid.UUID) any {
	if id == nil || *id == uuid.Nil {
		return nil
	}
	return *id
}

func nullTime(t interface{ IsZero() bool }) any {
	if t.IsZero() {
		return nil
	}
	return t
}

// nullText maps an unset string to SQL NULL. It is used for the nullable
// incident decision, whose column rejects the empty string.
func nullText(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

func encodeJSON(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, apperror.New(apperror.CodeInternal, "could not encode a value")
	}
	return raw, nil
}

func decodeJSON[T any](raw []byte, fallback T) T {
	if len(raw) == 0 {
		return fallback
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		return fallback
	}
	return out
}

// ---------------------------------------------------------------------------
// Question bank
// ---------------------------------------------------------------------------

type QuestionRepo struct{ exec db.Executor }

const questionSelect = `
SELECT id, tenant_id, branch_id, course_id, kind, prompt,
       options, correct_options, acceptable_answers, points, subject, difficulty,
       status, explanation, created_by, created_at, updated_at
FROM question_bank_questions`

func scanQuestion(row interface{ Scan(dest ...any) error }) (*assessmentDomain.Question, error) {
	var (
		q          assessmentDomain.Question
		options    []byte
		correct    []byte
		acceptable []byte
	)
	if err := row.Scan(&q.ID, &q.TenantID, &q.BranchID, &q.CourseID, &q.Kind, &q.Prompt,
		&options, &correct, &acceptable, &q.Points, &q.Subject, &q.Difficulty,
		&q.Status, &q.Explanation, &q.CreatedBy, &q.CreatedAt, &q.UpdatedAt); err != nil {
		return nil, err
	}
	q.Options = decodeJSON(options, []assessmentDomain.QuestionOption{})
	q.CorrectOptions = decodeJSON(correct, []string{})
	q.AcceptableAnswers = decodeJSON(acceptable, []string{})
	return &q, nil
}

func (r *QuestionRepo) Create(ctx context.Context, q *assessmentDomain.Question) error {
	options, err := encodeJSON(orEmptyOptions(q.Options))
	if err != nil {
		return err
	}
	correct, err := encodeJSON(orEmptyStrings(q.CorrectOptions))
	if err != nil {
		return err
	}
	acceptable, err := encodeJSON(orEmptyStrings(q.AcceptableAnswers))
	if err != nil {
		return err
	}
	_, err = r.exec.Exec(ctx, `
INSERT INTO question_bank_questions (id, tenant_id, branch_id, course_id, kind, prompt,
  options, correct_options, acceptable_answers, points, subject, difficulty, status,
  explanation, created_by, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`,
		q.ID, q.TenantID, nullUUID(q.BranchID), nullUUID(q.CourseID), q.Kind, q.Prompt,
		options, correct, acceptable, q.Points, q.Subject, q.Difficulty, q.Status,
		q.Explanation, nullUUID(q.CreatedBy), q.CreatedAt, q.UpdatedAt)
	return db.MapError(err, "question not found")
}

func (r *QuestionRepo) Update(ctx context.Context, q *assessmentDomain.Question) error {
	options, err := encodeJSON(orEmptyOptions(q.Options))
	if err != nil {
		return err
	}
	correct, err := encodeJSON(orEmptyStrings(q.CorrectOptions))
	if err != nil {
		return err
	}
	acceptable, err := encodeJSON(orEmptyStrings(q.AcceptableAnswers))
	if err != nil {
		return err
	}
	tag, err := r.exec.Exec(ctx, `
UPDATE question_bank_questions SET branch_id=$3, course_id=$4, kind=$5, prompt=$6,
  options=$7, correct_options=$8, acceptable_answers=$9, points=$10, subject=$11,
  difficulty=$12, status=$13, explanation=$14, updated_at=$15
WHERE tenant_id=$1 AND id=$2`,
		q.TenantID, q.ID, nullUUID(q.BranchID), nullUUID(q.CourseID), q.Kind, q.Prompt,
		options, correct, acceptable, q.Points, q.Subject, q.Difficulty, q.Status,
		q.Explanation, q.UpdatedAt)
	if err != nil {
		return db.MapError(err, "question not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "question not found")
	}
	return nil
}

func (r *QuestionRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*assessmentDomain.Question, error) {
	row := r.exec.QueryRow(ctx, questionSelect+` WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	q, err := scanQuestion(row)
	if err != nil {
		return nil, db.MapError(err, "question not found")
	}
	return q, nil
}

func (r *QuestionRepo) List(ctx context.Context, tenantID uuid.UUID, courseID *uuid.UUID) ([]assessmentDomain.Question, error) {
	query := questionSelect + ` WHERE tenant_id=$1`
	args := []any{tenantID}
	if courseID != nil {
		query += ` AND course_id=$2`
		args = append(args, *courseID)
	}
	query += ` ORDER BY created_at DESC`
	rows, err := r.exec.Query(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err, "questions not found")
	}
	defer rows.Close()
	var out []assessmentDomain.Question
	for rows.Next() {
		q, err := scanQuestion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *q)
	}
	return out, rows.Err()
}

func (r *QuestionRepo) ListByPool(ctx context.Context, tenantID, poolID uuid.UUID) ([]assessmentDomain.Question, error) {
	rows, err := r.exec.Query(ctx, `
SELECT q.id, q.tenant_id, q.branch_id, q.course_id, q.kind, q.prompt,
       q.options, q.correct_options, q.acceptable_answers, q.points, q.subject,
       q.difficulty, q.status, q.explanation, q.created_by, q.created_at, q.updated_at
FROM question_pool_members m
JOIN question_bank_questions q
  ON q.tenant_id = m.tenant_id AND q.id = m.question_id
WHERE m.tenant_id=$1 AND m.pool_id=$2
ORDER BY m.position, q.created_at`, tenantID, poolID)
	if err != nil {
		return nil, db.MapError(err, "pool questions not found")
	}
	defer rows.Close()
	var out []assessmentDomain.Question
	for rows.Next() {
		q, err := scanQuestion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *q)
	}
	return out, rows.Err()
}

func (r *QuestionRepo) PoolsForQuestions(ctx context.Context, tenantID uuid.UUID, questionIDs []uuid.UUID) (map[uuid.UUID][]uuid.UUID, error) {
	out := make(map[uuid.UUID][]uuid.UUID, len(questionIDs))
	if len(questionIDs) == 0 {
		return out, nil
	}
	rows, err := r.exec.Query(ctx, `
SELECT question_id, pool_id FROM question_pool_members
WHERE tenant_id=$1 AND question_id = ANY($2)`, tenantID, questionIDs)
	if err != nil {
		return nil, db.MapError(err, "pool membership not found")
	}
	defer rows.Close()
	for rows.Next() {
		var questionID, poolID uuid.UUID
		if err := rows.Scan(&questionID, &poolID); err != nil {
			return nil, err
		}
		out[questionID] = append(out[questionID], poolID)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// Pools
// ---------------------------------------------------------------------------

type PoolRepo struct{ exec db.Executor }

const poolSelect = `
SELECT id, tenant_id, branch_id, course_id, title, description, created_by, created_at, updated_at
FROM question_pools`

func scanPool(row interface{ Scan(dest ...any) error }) (*assessmentDomain.Pool, error) {
	var p assessmentDomain.Pool
	if err := row.Scan(&p.ID, &p.TenantID, &p.BranchID, &p.CourseID, &p.Title,
		&p.Description, &p.CreatedBy, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *PoolRepo) Create(ctx context.Context, p *assessmentDomain.Pool) error {
	_, err := r.exec.Exec(ctx, `
INSERT INTO question_pools (id, tenant_id, branch_id, course_id, title, description,
  created_by, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		p.ID, p.TenantID, nullUUID(p.BranchID), nullUUID(p.CourseID), p.Title,
		p.Description, nullUUID(p.CreatedBy), p.CreatedAt, p.UpdatedAt)
	return db.MapError(err, "pool not found")
}

func (r *PoolRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*assessmentDomain.Pool, error) {
	row := r.exec.QueryRow(ctx, poolSelect+` WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	p, err := scanPool(row)
	if err != nil {
		return nil, db.MapError(err, "pool not found")
	}
	return p, nil
}

func (r *PoolRepo) List(ctx context.Context, tenantID uuid.UUID, courseID *uuid.UUID) ([]assessmentDomain.Pool, error) {
	query := poolSelect + ` WHERE tenant_id=$1`
	args := []any{tenantID}
	if courseID != nil {
		query += ` AND course_id=$2`
		args = append(args, *courseID)
	}
	query += ` ORDER BY created_at DESC`
	rows, err := r.exec.Query(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err, "pools not found")
	}
	defer rows.Close()
	var out []assessmentDomain.Pool
	for rows.Next() {
		p, err := scanPool(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

func (r *PoolRepo) ReplaceMembers(ctx context.Context, tenantID, poolID uuid.UUID, questionIDs []uuid.UUID) error {
	if _, err := r.exec.Exec(ctx, `DELETE FROM question_pool_members WHERE tenant_id=$1 AND pool_id=$2`, tenantID, poolID); err != nil {
		return db.MapError(err, "pool members not found")
	}
	for i, questionID := range questionIDs {
		if _, err := r.exec.Exec(ctx, `
INSERT INTO question_pool_members (tenant_id, pool_id, question_id, position)
VALUES ($1,$2,$3,$4)`, tenantID, poolID, questionID, i); err != nil {
			return db.MapError(err, "pool member not found")
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Assessments
// ---------------------------------------------------------------------------

type AssessmentRepo struct{ exec db.Executor }

const assessmentSelect = `
SELECT id, tenant_id, branch_id, course_id, pool_id, title, status, attempts_allowed,
       time_limit_minutes, question_count, randomize, pass_score, total_points, release,
       allowed_resources, ai_restriction, published_at, created_by, created_at, updated_at
FROM assessments`

func scanAssessment(row interface{ Scan(dest ...any) error }) (*assessmentDomain.Assessment, error) {
	var (
		a         assessmentDomain.Assessment
		resources []byte
	)
	if err := row.Scan(&a.ID, &a.TenantID, &a.BranchID, &a.CourseID, &a.PoolID, &a.Title,
		&a.Status, &a.AttemptsAllowed, &a.TimeLimitMinutes, &a.QuestionCount, &a.Randomize,
		&a.PassScore, &a.TotalPoints, &a.Release, &resources, &a.AIRestriction,
		&a.PublishedAt, &a.CreatedBy, &a.CreatedAt, &a.UpdatedAt); err != nil {
		return nil, err
	}
	a.AllowedResources = decodeJSON(resources, []string{})
	return &a, nil
}

func (r *AssessmentRepo) Create(ctx context.Context, a *assessmentDomain.Assessment) error {
	resources, err := encodeJSON(orEmptyStrings(a.AllowedResources))
	if err != nil {
		return err
	}
	_, err = r.exec.Exec(ctx, `
INSERT INTO assessments (id, tenant_id, branch_id, course_id, pool_id, title, status,
  attempts_allowed, time_limit_minutes, question_count, randomize, pass_score, total_points,
  release, allowed_resources, ai_restriction, published_at, created_by, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)`,
		a.ID, a.TenantID, nullUUID(a.BranchID), a.CourseID, nullUUID(a.PoolID), a.Title,
		a.Status, a.AttemptsAllowed, a.TimeLimitMinutes, a.QuestionCount, a.Randomize,
		a.PassScore, a.TotalPoints, a.Release, resources, a.AIRestriction,
		a.PublishedAt, nullUUID(a.CreatedBy), a.CreatedAt, a.UpdatedAt)
	return db.MapError(err, "assessment not found")
}

func (r *AssessmentRepo) Update(ctx context.Context, a *assessmentDomain.Assessment) error {
	resources, err := encodeJSON(orEmptyStrings(a.AllowedResources))
	if err != nil {
		return err
	}
	tag, err := r.exec.Exec(ctx, `
UPDATE assessments SET branch_id=$3, course_id=$4, pool_id=$5, title=$6, status=$7,
  attempts_allowed=$8, time_limit_minutes=$9, question_count=$10, randomize=$11,
  pass_score=$12, total_points=$13, release=$14, allowed_resources=$15,
  ai_restriction=$16, published_at=$17, updated_at=$18
WHERE tenant_id=$1 AND id=$2`,
		a.TenantID, a.ID, nullUUID(a.BranchID), a.CourseID, nullUUID(a.PoolID), a.Title,
		a.Status, a.AttemptsAllowed, a.TimeLimitMinutes, a.QuestionCount, a.Randomize,
		a.PassScore, a.TotalPoints, a.Release, resources, a.AIRestriction,
		a.PublishedAt, a.UpdatedAt)
	if err != nil {
		return db.MapError(err, "assessment not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "assessment not found")
	}
	return nil
}

func (r *AssessmentRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*assessmentDomain.Assessment, error) {
	row := r.exec.QueryRow(ctx, assessmentSelect+` WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	a, err := scanAssessment(row)
	if err != nil {
		return nil, db.MapError(err, "assessment not found")
	}
	return a, nil
}

// GetForUpdate serializes starts for this assessment until the transaction ends.
func (r *AssessmentRepo) GetForUpdate(ctx context.Context, tenantID, id uuid.UUID) (*assessmentDomain.Assessment, error) {
	row := r.exec.QueryRow(ctx, assessmentSelect+` WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenantID, id)
	a, err := scanAssessment(row)
	if err != nil {
		return nil, db.MapError(err, "assessment not found")
	}
	return a, nil
}

func (r *AssessmentRepo) List(ctx context.Context, tenantID uuid.UUID, courseID *uuid.UUID) ([]assessmentDomain.Assessment, error) {
	query := assessmentSelect + ` WHERE tenant_id=$1`
	args := []any{tenantID}
	if courseID != nil {
		query += ` AND course_id=$2`
		args = append(args, *courseID)
	}
	query += ` ORDER BY created_at DESC`
	rows, err := r.exec.Query(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err, "assessments not found")
	}
	defer rows.Close()
	var out []assessmentDomain.Assessment
	for rows.Next() {
		a, err := scanAssessment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// Attempts
// ---------------------------------------------------------------------------

type AttemptRepo struct{ exec db.Executor }

const attemptSelect = `
SELECT id, tenant_id, assessment_id, offering_id, learner_user_id, attempt_number, state,
       started_at, deadline_at, submitted_at, autosaved_at, objective_score, manual_score,
       total_score, incident_flag, released_at, released_by, created_at, updated_at
FROM assessment_attempts`

func scanAttempt(row interface{ Scan(dest ...any) error }) (*assessmentDomain.Attempt, error) {
	var a assessmentDomain.Attempt
	if err := row.Scan(&a.ID, &a.TenantID, &a.AssessmentID, &a.OfferingID, &a.LearnerUserID,
		&a.AttemptNumber, &a.State, &a.StartedAt, &a.DeadlineAt, &a.SubmittedAt,
		&a.AutosavedAt, &a.ObjectiveScore, &a.ManualScore, &a.TotalScore, &a.IncidentFlag,
		&a.ReleasedAt, &a.ReleasedBy, &a.CreatedAt, &a.UpdatedAt); err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *AttemptRepo) Create(ctx context.Context, a *assessmentDomain.Attempt) error {
	_, err := r.exec.Exec(ctx, `
INSERT INTO assessment_attempts (id, tenant_id, assessment_id, offering_id, learner_user_id,
  attempt_number, state, started_at, deadline_at, submitted_at, autosaved_at, objective_score,
  manual_score, total_score, incident_flag, released_at, released_by, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)`,
		a.ID, a.TenantID, a.AssessmentID, nullUUID(a.OfferingID), a.LearnerUserID,
		a.AttemptNumber, a.State, a.StartedAt, a.DeadlineAt, a.SubmittedAt, a.AutosavedAt,
		a.ObjectiveScore, a.ManualScore, a.TotalScore, a.IncidentFlag, a.ReleasedAt,
		nullUUID(a.ReleasedBy), a.CreatedAt, a.UpdatedAt)
	return db.MapError(err, "attempt not found")
}

func (r *AttemptRepo) Update(ctx context.Context, a *assessmentDomain.Attempt) error {
	tag, err := r.exec.Exec(ctx, `
UPDATE assessment_attempts SET state=$3, deadline_at=$4, submitted_at=$5, autosaved_at=$6,
  objective_score=$7, manual_score=$8, total_score=$9, incident_flag=$10, released_at=$11,
  released_by=$12, updated_at=$13
WHERE tenant_id=$1 AND id=$2`,
		a.TenantID, a.ID, a.State, a.DeadlineAt, a.SubmittedAt, a.AutosavedAt,
		a.ObjectiveScore, a.ManualScore, a.TotalScore, a.IncidentFlag, a.ReleasedAt,
		nullUUID(a.ReleasedBy), a.UpdatedAt)
	if err != nil {
		return db.MapError(err, "attempt not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "attempt not found")
	}
	return nil
}

func (r *AttemptRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*assessmentDomain.Attempt, error) {
	row := r.exec.QueryRow(ctx, attemptSelect+` WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	a, err := scanAttempt(row)
	if err != nil {
		return nil, db.MapError(err, "attempt not found")
	}
	answers, err := r.ListAnswers(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	a.Answers = answers
	return a, nil
}

// GetForUpdate serializes state and answer changes for one attempt.
func (r *AttemptRepo) GetForUpdate(ctx context.Context, tenantID, id uuid.UUID) (*assessmentDomain.Attempt, error) {
	row := r.exec.QueryRow(ctx, attemptSelect+` WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenantID, id)
	a, err := scanAttempt(row)
	if err != nil {
		return nil, db.MapError(err, "attempt not found")
	}
	answers, err := r.ListAnswers(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	a.Answers = answers
	return a, nil
}

func (r *AttemptRepo) Latest(ctx context.Context, tenantID, assessmentID, learnerID uuid.UUID) (*assessmentDomain.Attempt, error) {
	row := r.exec.QueryRow(ctx, attemptSelect+`
WHERE tenant_id=$1 AND assessment_id=$2 AND learner_user_id=$3
ORDER BY attempt_number DESC LIMIT 1`, tenantID, assessmentID, learnerID)
	a, err := scanAttempt(row)
	if err != nil {
		return nil, db.MapError(err, "attempt not found")
	}
	answers, err := r.ListAnswers(ctx, tenantID, a.ID)
	if err != nil {
		return nil, err
	}
	a.Answers = answers
	return a, nil
}

func (r *AttemptRepo) ListForAssessment(ctx context.Context, tenantID, assessmentID uuid.UUID) ([]assessmentDomain.Attempt, error) {
	rows, err := r.exec.Query(ctx, attemptSelect+`
WHERE tenant_id=$1 AND assessment_id=$2 ORDER BY submitted_at NULLS LAST, created_at`, tenantID, assessmentID)
	if err != nil {
		return nil, db.MapError(err, "attempts not found")
	}
	defer rows.Close()
	out, err := collectAttempts(rows)
	if err != nil {
		return nil, err
	}
	for i := range out {
		answers, err := r.ListAnswers(ctx, tenantID, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Answers = answers
	}
	return out, nil
}

func (r *AttemptRepo) ListForLearner(ctx context.Context, tenantID, learnerID uuid.UUID) ([]assessmentDomain.Attempt, error) {
	rows, err := r.exec.Query(ctx, attemptSelect+`
WHERE tenant_id=$1 AND learner_user_id=$2 ORDER BY created_at DESC`, tenantID, learnerID)
	if err != nil {
		return nil, db.MapError(err, "attempts not found")
	}
	defer rows.Close()
	return collectAttempts(rows)
}

func collectAttempts(rows pgx.Rows) ([]assessmentDomain.Attempt, error) {
	var out []assessmentDomain.Attempt
	for rows.Next() {
		a, err := scanAttempt(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

func (r *AttemptRepo) CountForLearner(ctx context.Context, tenantID, assessmentID, learnerID uuid.UUID) (int, error) {
	var count int
	err := r.exec.QueryRow(ctx, `
SELECT count(*) FROM assessment_attempts
WHERE tenant_id=$1 AND assessment_id=$2 AND learner_user_id=$3`,
		tenantID, assessmentID, learnerID).Scan(&count)
	if err != nil && err != pgx.ErrNoRows {
		return 0, db.MapError(err, "attempts not found")
	}
	return count, nil
}

func (r *AttemptRepo) MaxAttemptNumber(ctx context.Context, tenantID, assessmentID, learnerID uuid.UUID) (int, error) {
	var max int
	err := r.exec.QueryRow(ctx, `
SELECT COALESCE(max(attempt_number), 0) FROM assessment_attempts
WHERE tenant_id=$1 AND assessment_id=$2 AND learner_user_id=$3`,
		tenantID, assessmentID, learnerID).Scan(&max)
	if err != nil && err != pgx.ErrNoRows {
		return 0, db.MapError(err, "attempts not found")
	}
	return max, nil
}

func (r *AttemptRepo) ReplaceAnswers(ctx context.Context, tenantID, attemptID uuid.UUID, answers []assessmentDomain.Answer) error {
	for i := range answers {
		a := &answers[i]
		options, err := encodeJSON(orEmptyOptions(a.OptionsSnapshot))
		if err != nil {
			return err
		}
		correct, err := encodeJSON(orEmptyStrings(a.CorrectSnapshot))
		if err != nil {
			return err
		}
		acceptable, err := encodeJSON(orEmptyStrings(a.AcceptableSnapshot))
		if err != nil {
			return err
		}
		answer, err := encodeJSON(orEmptyStrings(a.Answer))
		if err != nil {
			return err
		}
		if _, err := r.exec.Exec(ctx, `
INSERT INTO attempt_answers (id, tenant_id, attempt_id, question_id, prompt_snapshot,
  kind_snapshot, options_snapshot, correct_snapshot, acceptable_snapshot, max_points,
  answer, flagged, awarded_points, feedback, graded_by, graded_at, created_at, updated_at, position)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19)
ON CONFLICT (attempt_id, question_id) DO UPDATE SET
  answer=excluded.answer, flagged=excluded.flagged, updated_at=excluded.updated_at`,
			a.ID, tenantID, attemptID, a.QuestionID, a.PromptSnapshot, a.KindSnapshot,
			options, correct, acceptable, a.MaxPoints, answer, a.Flagged, a.AwardedPoints,
			a.Feedback, nullUUID(a.GradedBy), a.GradedAt, a.CreatedAt, a.UpdatedAt, i); err != nil {
			return db.MapError(err, "attempt answer not found")
		}
	}
	return nil
}

func (r *AttemptRepo) ListAnswers(ctx context.Context, tenantID, attemptID uuid.UUID) ([]assessmentDomain.Answer, error) {
	rows, err := r.exec.Query(ctx, `
SELECT id, tenant_id, attempt_id, question_id, prompt_snapshot, kind_snapshot,
       options_snapshot, correct_snapshot, acceptable_snapshot, max_points, answer,
       flagged, awarded_points, feedback, graded_by, graded_at, created_at, updated_at
FROM attempt_answers WHERE tenant_id=$1 AND attempt_id=$2
ORDER BY position`, tenantID, attemptID)
	if err != nil {
		return nil, db.MapError(err, "attempt answers not found")
	}
	defer rows.Close()
	var out []assessmentDomain.Answer
	for rows.Next() {
		var (
			a          assessmentDomain.Answer
			options    []byte
			correct    []byte
			acceptable []byte
			answer     []byte
		)
		if err := rows.Scan(&a.ID, &a.TenantID, &a.AttemptID, &a.QuestionID, &a.PromptSnapshot,
			&a.KindSnapshot, &options, &correct, &acceptable, &a.MaxPoints, &answer,
			&a.Flagged, &a.AwardedPoints, &a.Feedback, &a.GradedBy, &a.GradedAt,
			&a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		a.OptionsSnapshot = decodeJSON(options, []assessmentDomain.QuestionOption{})
		a.CorrectSnapshot = decodeJSON(correct, []string{})
		a.AcceptableSnapshot = decodeJSON(acceptable, []string{})
		a.Answer = decodeJSON(answer, []string{})
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *AttemptRepo) UpdateAnswer(ctx context.Context, a *assessmentDomain.Answer) error {
	answer, err := encodeJSON(orEmptyStrings(a.Answer))
	if err != nil {
		return err
	}
	tag, err := r.exec.Exec(ctx, `
UPDATE attempt_answers SET answer=$3, flagged=$4, awarded_points=$5, feedback=$6,
  graded_by=$7, graded_at=$8, updated_at=$9
WHERE tenant_id=$1 AND id=$2`,
		a.TenantID, a.ID, answer, a.Flagged, a.AwardedPoints, a.Feedback,
		nullUUID(a.GradedBy), a.GradedAt, a.UpdatedAt)
	if err != nil {
		return db.MapError(err, "attempt answer not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "attempt answer not found")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Assignments and submissions
// ---------------------------------------------------------------------------

type AssignmentRepo struct{ exec db.Executor }

const assignmentSelect = `
SELECT id, tenant_id, branch_id, course_id, title, instructions, status, due_at,
       timezone, late_policy, feedback_mode, rubric, created_by, created_at, updated_at
FROM assignments`

func scanAssignment(row interface{ Scan(dest ...any) error }) (*assessmentDomain.Assignment, error) {
	var (
		a      assessmentDomain.Assignment
		rubric []byte
	)
	if err := row.Scan(&a.ID, &a.TenantID, &a.BranchID, &a.CourseID, &a.Title,
		&a.Instructions, &a.Status, &a.DueAt, &a.Timezone, &a.LatePolicy, &a.FeedbackMode,
		&rubric, &a.CreatedBy, &a.CreatedAt, &a.UpdatedAt); err != nil {
		return nil, err
	}
	a.Rubric = decodeJSON(rubric, []assessmentDomain.RubricRow{})
	return &a, nil
}

func (r *AssignmentRepo) Create(ctx context.Context, a *assessmentDomain.Assignment) error {
	rubric, err := encodeJSON(orEmptyRubric(a.Rubric))
	if err != nil {
		return err
	}
	_, err = r.exec.Exec(ctx, `
INSERT INTO assignments (id, tenant_id, branch_id, course_id, title, instructions, status,
  due_at, timezone, late_policy, feedback_mode, rubric, created_by, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		a.ID, a.TenantID, nullUUID(a.BranchID), a.CourseID, a.Title, a.Instructions,
		a.Status, a.DueAt, a.Timezone, a.LatePolicy, a.FeedbackMode, rubric,
		nullUUID(a.CreatedBy), a.CreatedAt, a.UpdatedAt)
	return db.MapError(err, "assignment not found")
}

func (r *AssignmentRepo) Update(ctx context.Context, a *assessmentDomain.Assignment) error {
	rubric, err := encodeJSON(orEmptyRubric(a.Rubric))
	if err != nil {
		return err
	}
	tag, err := r.exec.Exec(ctx, `
UPDATE assignments SET branch_id=$3, course_id=$4, title=$5, instructions=$6, status=$7,
  due_at=$8, timezone=$9, late_policy=$10, feedback_mode=$11, rubric=$12, updated_at=$13
WHERE tenant_id=$1 AND id=$2`,
		a.TenantID, a.ID, nullUUID(a.BranchID), a.CourseID, a.Title, a.Instructions,
		a.Status, a.DueAt, a.Timezone, a.LatePolicy, a.FeedbackMode, rubric, a.UpdatedAt)
	if err != nil {
		return db.MapError(err, "assignment not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "assignment not found")
	}
	return nil
}

func (r *AssignmentRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*assessmentDomain.Assignment, error) {
	row := r.exec.QueryRow(ctx, assignmentSelect+` WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	a, err := scanAssignment(row)
	if err != nil {
		return nil, db.MapError(err, "assignment not found")
	}
	return a, nil
}

func (r *AssignmentRepo) List(ctx context.Context, tenantID uuid.UUID, courseID *uuid.UUID) ([]assessmentDomain.Assignment, error) {
	query := assignmentSelect + ` WHERE tenant_id=$1`
	args := []any{tenantID}
	if courseID != nil {
		query += ` AND course_id=$2`
		args = append(args, *courseID)
	}
	query += ` ORDER BY created_at DESC`
	rows, err := r.exec.Query(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err, "assignments not found")
	}
	defer rows.Close()
	var out []assessmentDomain.Assignment
	for rows.Next() {
		a, err := scanAssignment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

type SubmissionRepo struct{ exec db.Executor }

const submissionSelect = `
SELECT id, tenant_id, assignment_id, learner_user_id, state, text_content, submitted_at,
       grade_score, grade_feedback, graded_by, graded_at, grade_revision_reason,
       created_at, updated_at
FROM assignment_submissions`

func scanSubmission(row interface{ Scan(dest ...any) error }) (*assessmentDomain.Submission, error) {
	var s assessmentDomain.Submission
	if err := row.Scan(&s.ID, &s.TenantID, &s.AssignmentID, &s.LearnerUserID, &s.State,
		&s.TextContent, &s.SubmittedAt, &s.GradeScore, &s.GradeFeedback, &s.GradedBy,
		&s.GradedAt, &s.GradeRevisionReason, &s.CreatedAt, &s.UpdatedAt); err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *SubmissionRepo) Upsert(ctx context.Context, s *assessmentDomain.Submission) error {
	tag, err := r.exec.Exec(ctx, `
INSERT INTO assignment_submissions (id, tenant_id, assignment_id, learner_user_id, state,
  text_content, submitted_at, grade_score, grade_feedback, graded_by, graded_at,
  grade_revision_reason, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)
ON CONFLICT (assignment_id, learner_user_id) DO UPDATE SET
  state=excluded.state, text_content=excluded.text_content, submitted_at=excluded.submitted_at,
  updated_at=excluded.updated_at
WHERE assignment_submissions.graded_at IS NULL`,
		s.ID, s.TenantID, s.AssignmentID, s.LearnerUserID, s.State, s.TextContent,
		s.SubmittedAt, s.GradeScore, s.GradeFeedback, nullUUID(s.GradedBy), s.GradedAt,
		s.GradeRevisionReason, s.CreatedAt, s.UpdatedAt)
	if err != nil {
		return db.MapError(err, "submission not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeConflict, "a graded submission cannot be overwritten")
	}
	return nil
}

func (r *SubmissionRepo) Update(ctx context.Context, s *assessmentDomain.Submission) error {
	tag, err := r.exec.Exec(ctx, `
UPDATE assignment_submissions SET state=$3, text_content=$4, submitted_at=$5,
  grade_score=$6, grade_feedback=$7, graded_by=$8, graded_at=$9,
  grade_revision_reason=$10, updated_at=$11
WHERE tenant_id=$1 AND id=$2`,
		s.TenantID, s.ID, s.State, s.TextContent, s.SubmittedAt, s.GradeScore,
		s.GradeFeedback, nullUUID(s.GradedBy), s.GradedAt, s.GradeRevisionReason, s.UpdatedAt)
	if err != nil {
		return db.MapError(err, "submission not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "submission not found")
	}
	return nil
}

func (r *SubmissionRepo) Get(ctx context.Context, tenantID, assignmentID, learnerID uuid.UUID) (*assessmentDomain.Submission, error) {
	row := r.exec.QueryRow(ctx, submissionSelect+`
WHERE tenant_id=$1 AND assignment_id=$2 AND learner_user_id=$3`, tenantID, assignmentID, learnerID)
	s, err := scanSubmission(row)
	if err != nil {
		return nil, db.MapError(err, "submission not found")
	}
	return s, nil
}

func (r *SubmissionRepo) GetByID(ctx context.Context, tenantID, id uuid.UUID) (*assessmentDomain.Submission, error) {
	row := r.exec.QueryRow(ctx, submissionSelect+` WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	s, err := scanSubmission(row)
	if err != nil {
		return nil, db.MapError(err, "submission not found")
	}
	return s, nil
}

func (r *SubmissionRepo) ListForAssignment(ctx context.Context, tenantID, assignmentID uuid.UUID) ([]assessmentDomain.Submission, error) {
	rows, err := r.exec.Query(ctx, submissionSelect+`
WHERE tenant_id=$1 AND assignment_id=$2 ORDER BY submitted_at NULLS LAST, created_at`,
		tenantID, assignmentID)
	if err != nil {
		return nil, db.MapError(err, "submissions not found")
	}
	defer rows.Close()
	var out []assessmentDomain.Submission
	for rows.Next() {
		s, err := scanSubmission(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *s)
	}
	return out, rows.Err()
}

func (r *SubmissionRepo) CountForAssignment(ctx context.Context, tenantID, assignmentID uuid.UUID) (int, int, error) {
	var submitted, graded int
	err := r.exec.QueryRow(ctx, `
SELECT
  count(*) FILTER (WHERE submitted_at IS NOT NULL),
  count(*) FILTER (WHERE graded_at IS NOT NULL)
FROM assignment_submissions WHERE tenant_id=$1 AND assignment_id=$2`,
		tenantID, assignmentID).Scan(&submitted, &graded)
	if err != nil && err != pgx.ErrNoRows {
		return 0, 0, db.MapError(err, "submissions not found")
	}
	return submitted, graded, nil
}

// ---------------------------------------------------------------------------
// Grades
// ---------------------------------------------------------------------------

type GradeRepo struct{ exec db.Executor }

func (r *GradeRepo) CreatePublication(ctx context.Context, p *assessmentDomain.GradePublication) error {
	tag, err := r.exec.Exec(ctx, `
INSERT INTO grade_publications (id, tenant_id, assessment_id, learner_user_id, published_by,
  reason, published_at)
VALUES ($1,$2,$3,$4,$5,$6,$7)
ON CONFLICT (assessment_id, learner_user_id) DO NOTHING`,
		p.ID, p.TenantID, p.AssessmentID, p.LearnerUserID, nullUUID(p.PublishedBy),
		p.Reason, p.PublishedAt)
	if err != nil {
		return db.MapError(err, "grade publication not found")
	}
	if tag.RowsAffected() != 1 {
		return apperror.New(apperror.CodeConflict, "a publication already exists; republication requires reconciliation")
	}
	return nil
}

// UpdatePublication refreshes the single publication marker when a revised,
// previously released grade is released again. The row identity is stable;
// the revision history remains in grade_revisions.
func (r *GradeRepo) UpdatePublication(ctx context.Context, p *assessmentDomain.GradePublication) error {
	tag, err := r.exec.Exec(ctx, `
UPDATE grade_publications
SET published_by = $4, reason = $5, published_at = $6
WHERE tenant_id = $1 AND assessment_id = $2 AND learner_user_id = $3`,
		p.TenantID, p.AssessmentID, p.LearnerUserID, nullUUID(p.PublishedBy),
		p.Reason, p.PublishedAt)
	if err != nil {
		return db.MapError(err, "grade publication not found")
	}
	if tag.RowsAffected() != 1 {
		return apperror.New(apperror.CodeConflict,
			"a publication already exists; republication requires reconciliation")
	}
	return nil
}

func (r *GradeRepo) PublicationExists(ctx context.Context, tenantID, assessmentID, learnerID uuid.UUID) (bool, error) {
	var exists bool
	err := r.exec.QueryRow(ctx, `
SELECT EXISTS (SELECT 1 FROM grade_publications
  WHERE tenant_id=$1 AND assessment_id=$2 AND learner_user_id=$3)`,
		tenantID, assessmentID, learnerID).Scan(&exists)
	if err != nil {
		return false, db.MapError(err, "grade publication not found")
	}
	return exists, nil
}

func (r *GradeRepo) CreateRevision(ctx context.Context, rev *assessmentDomain.GradeRevision) error {
	_, err := r.exec.Exec(ctx, `
INSERT INTO grade_revisions (id, tenant_id, assessment_id, assignment_id, attempt_id,
  submission_id, learner_user_id, actor_user_id, previous_score, new_score, reason, created_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		rev.ID, rev.TenantID, nullUUID(rev.AssessmentID), nullUUID(rev.AssignmentID),
		nullUUID(rev.AttemptID), nullUUID(rev.SubmissionID), rev.LearnerUserID,
		nullUUID(rev.ActorUserID), rev.PreviousScore, rev.NewScore, rev.Reason, rev.CreatedAt)
	return db.MapError(err, "grade revision not found")
}

func (r *GradeRepo) ListRevisions(ctx context.Context, tenantID uuid.UUID, limit int) ([]assessmentDomain.GradeRevision, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := r.exec.Query(ctx, `
SELECT id, tenant_id, assessment_id, assignment_id, attempt_id, submission_id,
       learner_user_id, actor_user_id, previous_score, new_score, reason, created_at
FROM grade_revisions WHERE tenant_id=$1 ORDER BY created_at DESC LIMIT $2`,
		tenantID, limit)
	if err != nil {
		return nil, db.MapError(err, "grade revisions not found")
	}
	defer rows.Close()
	var out []assessmentDomain.GradeRevision
	for rows.Next() {
		var rev assessmentDomain.GradeRevision
		if err := rows.Scan(&rev.ID, &rev.TenantID, &rev.AssessmentID, &rev.AssignmentID,
			&rev.AttemptID, &rev.SubmissionID, &rev.LearnerUserID, &rev.ActorUserID,
			&rev.PreviousScore, &rev.NewScore, &rev.Reason, &rev.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, rev)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// CBT exams
// ---------------------------------------------------------------------------

type ExamRepo struct{ exec db.Executor }

const sessionSelect = `
SELECT id, tenant_id, branch_id, course_id, offering_id, pool_id, title, question_count,
       capacity, window_start, window_end, timezone, state, eligibility_note, created_by,
       created_at, updated_at
FROM exam_sessions`

func scanSession(row interface{ Scan(dest ...any) error }) (*assessmentDomain.ExamSession, error) {
	var s assessmentDomain.ExamSession
	if err := row.Scan(&s.ID, &s.TenantID, &s.BranchID, &s.CourseID, &s.OfferingID,
		&s.PoolID, &s.Title, &s.QuestionCount, &s.Capacity, &s.WindowStart, &s.WindowEnd,
		&s.Timezone, &s.State, &s.EligibilityNote, &s.CreatedBy, &s.CreatedAt, &s.UpdatedAt); err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *ExamRepo) CreateSession(ctx context.Context, s *assessmentDomain.ExamSession) error {
	_, err := r.exec.Exec(ctx, `
INSERT INTO exam_sessions (id, tenant_id, branch_id, course_id, offering_id, pool_id, title,
  question_count, capacity, window_start, window_end, timezone, state, eligibility_note,
  created_by, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`,
		s.ID, s.TenantID, nullUUID(s.BranchID), s.CourseID, nullUUID(s.OfferingID),
		nullUUID(s.PoolID), s.Title, s.QuestionCount, s.Capacity, s.WindowStart, s.WindowEnd,
		s.Timezone, s.State, s.EligibilityNote, nullUUID(s.CreatedBy), s.CreatedAt, s.UpdatedAt)
	return db.MapError(err, "exam session not found")
}

func (r *ExamRepo) UpdateSession(ctx context.Context, s *assessmentDomain.ExamSession) error {
	tag, err := r.exec.Exec(ctx, `
UPDATE exam_sessions SET branch_id=$3, course_id=$4, offering_id=$5, pool_id=$6, title=$7,
  question_count=$8, capacity=$9, window_start=$10, window_end=$11, timezone=$12, state=$13,
  eligibility_note=$14, updated_at=$15
WHERE tenant_id=$1 AND id=$2`,
		s.TenantID, s.ID, nullUUID(s.BranchID), s.CourseID, nullUUID(s.OfferingID),
		nullUUID(s.PoolID), s.Title, s.QuestionCount, s.Capacity, s.WindowStart, s.WindowEnd,
		s.Timezone, s.State, s.EligibilityNote, s.UpdatedAt)
	if err != nil {
		return db.MapError(err, "exam session not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "exam session not found")
	}
	return nil
}

func (r *ExamRepo) GetSession(ctx context.Context, tenantID, id uuid.UUID) (*assessmentDomain.ExamSession, error) {
	row := r.exec.QueryRow(ctx, sessionSelect+` WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	s, err := scanSession(row)
	if err != nil {
		return nil, db.MapError(err, "exam session not found")
	}
	return s, nil
}

func (r *ExamRepo) ListSessions(ctx context.Context, tenantID uuid.UUID) ([]assessmentDomain.ExamSession, error) {
	rows, err := r.exec.Query(ctx, sessionSelect+`
WHERE tenant_id=$1 ORDER BY window_start DESC`, tenantID)
	if err != nil {
		return nil, db.MapError(err, "exam sessions not found")
	}
	defer rows.Close()
	var out []assessmentDomain.ExamSession
	for rows.Next() {
		s, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *s)
	}
	return out, rows.Err()
}

func (r *ExamRepo) CountRegistrations(ctx context.Context, tenantID, sessionID uuid.UUID) (int, error) {
	var count int
	err := r.exec.QueryRow(ctx, `
SELECT count(*) FROM exam_registrations WHERE tenant_id=$1 AND session_id=$2`,
		tenantID, sessionID).Scan(&count)
	if err != nil && err != pgx.ErrNoRows {
		return 0, db.MapError(err, "exam registrations not found")
	}
	return count, nil
}

const incidentSelect = `
SELECT id, tenant_id, session_id, learner_user_id, signal, occurred_at, duration_seconds,
       state, accommodation_minutes, accommodation_granted_at, accommodation_expires_at,
       COALESCE(decision, ''), decision_reason, decided_by, decided_at, created_at, updated_at
FROM exam_incidents`

func scanIncident(row interface{ Scan(dest ...any) error }) (*assessmentDomain.ExamIncident, error) {
	var i assessmentDomain.ExamIncident
	if err := row.Scan(&i.ID, &i.TenantID, &i.SessionID, &i.LearnerUserID, &i.Signal,
		&i.OccurredAt, &i.DurationSeconds, &i.State, &i.AccommodationMinutes,
		&i.AccommodationGrantedAt, &i.AccommodationExpiresAt, &i.Decision,
		&i.DecisionReason, &i.DecidedBy, &i.DecidedAt, &i.CreatedAt, &i.UpdatedAt); err != nil {
		return nil, err
	}
	return &i, nil
}

func (r *ExamRepo) CreateIncident(ctx context.Context, i *assessmentDomain.ExamIncident) error {
	_, err := r.exec.Exec(ctx, `
INSERT INTO exam_incidents (id, tenant_id, session_id, learner_user_id, signal, occurred_at,
  duration_seconds, state, accommodation_minutes, accommodation_granted_at,
  accommodation_expires_at, decision, decision_reason, decided_by, decided_at,
  created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`,
		i.ID, i.TenantID, i.SessionID, i.LearnerUserID, i.Signal, i.OccurredAt,
		i.DurationSeconds, i.State, i.AccommodationMinutes, i.AccommodationGrantedAt,
		i.AccommodationExpiresAt, nullText(i.Decision), i.DecisionReason, nullUUID(i.DecidedBy),
		i.DecidedAt, i.CreatedAt, i.UpdatedAt)
	return db.MapError(err, "exam incident not found")
}

func (r *ExamRepo) UpdateIncident(ctx context.Context, i *assessmentDomain.ExamIncident) error {
	tag, err := r.exec.Exec(ctx, `
UPDATE exam_incidents SET state=$3, accommodation_minutes=$4, accommodation_granted_at=$5,
  accommodation_expires_at=$6, decision=$7, decision_reason=$8, decided_by=$9,
  decided_at=$10, updated_at=$11
WHERE tenant_id=$1 AND id=$2`,
		i.TenantID, i.ID, i.State, i.AccommodationMinutes, i.AccommodationGrantedAt,
		i.AccommodationExpiresAt, nullText(i.Decision), i.DecisionReason, nullUUID(i.DecidedBy),
		i.DecidedAt, i.UpdatedAt)
	if err != nil {
		return db.MapError(err, "exam incident not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "exam incident not found")
	}
	return nil
}

func (r *ExamRepo) GetIncident(ctx context.Context, tenantID, id uuid.UUID) (*assessmentDomain.ExamIncident, error) {
	row := r.exec.QueryRow(ctx, incidentSelect+` WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	i, err := scanIncident(row)
	if err != nil {
		return nil, db.MapError(err, "exam incident not found")
	}
	return i, nil
}

func (r *ExamRepo) ListIncidents(ctx context.Context, tenantID uuid.UUID) ([]assessmentDomain.ExamIncident, error) {
	rows, err := r.exec.Query(ctx, incidentSelect+`
WHERE tenant_id=$1 ORDER BY occurred_at DESC`, tenantID)
	if err != nil {
		return nil, db.MapError(err, "exam incidents not found")
	}
	defer rows.Close()
	var out []assessmentDomain.ExamIncident
	for rows.Next() {
		i, err := scanIncident(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *i)
	}
	return out, rows.Err()
}

func (r *ExamRepo) CreateIncidentEvent(ctx context.Context, e *assessmentDomain.IncidentEvent) error {
	_, err := r.exec.Exec(ctx, `
INSERT INTO exam_incident_events (id, tenant_id, incident_id, actor_user_id, action, detail, created_at)
VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		e.ID, e.TenantID, e.IncidentID, nullUUID(e.ActorUserID), e.Action, e.Detail, e.CreatedAt)
	return db.MapError(err, "incident event not found")
}

func (r *ExamRepo) ListIncidentEvents(ctx context.Context, tenantID, incidentID uuid.UUID) ([]assessmentDomain.IncidentEvent, error) {
	rows, err := r.exec.Query(ctx, `
SELECT id, tenant_id, incident_id, actor_user_id, action, detail, created_at
FROM exam_incident_events WHERE tenant_id=$1 AND incident_id=$2 ORDER BY created_at`,
		tenantID, incidentID)
	if err != nil {
		return nil, db.MapError(err, "incident events not found")
	}
	defer rows.Close()
	var out []assessmentDomain.IncidentEvent
	for rows.Next() {
		var e assessmentDomain.IncidentEvent
		if err := rows.Scan(&e.ID, &e.TenantID, &e.IncidentID, &e.ActorUserID,
			&e.Action, &e.Detail, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// Small JSON helpers
// ---------------------------------------------------------------------------

func orEmptyOptions(values []assessmentDomain.QuestionOption) []assessmentDomain.QuestionOption {
	if values == nil {
		return []assessmentDomain.QuestionOption{}
	}
	return values
}

func orEmptyStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func orEmptyRubric(values []assessmentDomain.RubricRow) []assessmentDomain.RubricRow {
	if values == nil {
		return []assessmentDomain.RubricRow{}
	}
	return values
}
