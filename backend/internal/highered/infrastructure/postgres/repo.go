// Package postgres implements the WP10 higher-education repositories. Every
// write runs inside the caller's tenant-scoped transaction so RLS applies.
// Released results are read through the he_semester_results security-invoker
// projection; this package never writes learning or assessment tables.
package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	heApp "github.com/dexotic/dexotic-lms/backend/internal/highered/application"
	heDomain "github.com/dexotic/dexotic-lms/backend/internal/highered/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// Factory binds repositories to a scoped executor.
type Factory struct{}

// NewFactory builds the postgres repository factory.
func NewFactory() *Factory { return &Factory{} }

// For returns repositories bound to exec.
func (f *Factory) For(exec db.Executor) heApp.Repos { return &repos{exec: exec} }

type repos struct{ exec db.Executor }

func (r *repos) Programs() heApp.ProgramRepo      { return &ProgramRepo{exec: r.exec} }
func (r *repos) Curriculum() heApp.CurriculumRepo { return &CurriculumRepo{exec: r.exec} }
func (r *repos) Semesters() heApp.SemesterRepo    { return &SemesterRepo{exec: r.exec} }
func (r *repos) Offerings() heApp.OfferingRepo    { return &OfferingRepo{exec: r.exec} }
func (r *repos) KRS() heApp.KRSRepo               { return &KRSRepo{exec: r.exec} }
func (r *repos) Results() heApp.ResultRepo        { return &ResultRepo{exec: r.exec} }

func decodeScale(raw []byte) ([]heDomain.GradeBand, error) {
	if len(raw) == 0 {
		return []heDomain.GradeBand{}, nil
	}
	var bands []heDomain.GradeBand
	if err := json.Unmarshal(raw, &bands); err != nil {
		return nil, apperror.New(apperror.CodeInternal, "invalid grading scale stored for the semester")
	}
	if bands == nil {
		bands = []heDomain.GradeBand{}
	}
	return bands, nil
}

// ---------------------------------------------------------------------------
// Programs
// ---------------------------------------------------------------------------

// ProgramRepo persists study programs.
type ProgramRepo struct{ exec db.Executor }

const programCols = `id, tenant_id, branch_id, code, name, degree_level,
  total_credits, semester_count, state, created_at`

func scanProgram(row pgx.Row) (*heDomain.Program, error) {
	var p heDomain.Program
	if err := row.Scan(&p.ID, &p.TenantID, &p.BranchID, &p.Code, &p.Name, &p.DegreeLevel,
		&p.TotalCredits, &p.SemesterCount, &p.State, &p.CreatedAt); err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *ProgramRepo) List(ctx context.Context, tenantID uuid.UUID) ([]heDomain.Program, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+programCols+`
		FROM he_programs WHERE tenant_id = $1 ORDER BY code`, tenantID)
	if err != nil {
		return nil, db.MapError(err, "programs not found")
	}
	defer rows.Close()
	out := make([]heDomain.Program, 0)
	for rows.Next() {
		p, err := scanProgram(rows)
		if err != nil {
			return nil, db.MapError(err, "program row")
		}
		out = append(out, *p)
	}
	return out, db.MapError(rows.Err(), "programs")
}

func (r *ProgramRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*heDomain.Program, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+programCols+`
		FROM he_programs WHERE tenant_id = $1 AND id = $2`, tenantID, id)
	p, err := scanProgram(row)
	if err != nil {
		return nil, db.MapError(err, "program not found")
	}
	return p, nil
}

func (r *ProgramRepo) Create(ctx context.Context, p *heDomain.Program) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO he_programs
		(id, tenant_id, branch_id, code, name, degree_level, total_credits, semester_count, state, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)`,
		p.ID, p.TenantID, p.BranchID, p.Code, p.Name, p.DegreeLevel,
		p.TotalCredits, p.SemesterCount, p.State, p.CreatedAt)
	return db.MapError(err, "program")
}

// ---------------------------------------------------------------------------
// Curriculum
// ---------------------------------------------------------------------------

// CurriculumRepo persists curriculum courses.
type CurriculumRepo struct{ exec db.Executor }

const curriculumCols = `id, tenant_id, program_id, code, title, sks, semester_index,
  prerequisite, required, created_at`

func scanCurriculum(row pgx.Row) (*heDomain.CurriculumCourse, error) {
	var c heDomain.CurriculumCourse
	if err := row.Scan(&c.ID, &c.TenantID, &c.ProgramID, &c.Code, &c.Title, &c.SKS,
		&c.SemesterIndex, &c.Prerequisite, &c.Required, &c.CreatedAt); err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *CurriculumRepo) List(ctx context.Context, tenantID, programID uuid.UUID) ([]heDomain.CurriculumCourse, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+curriculumCols+`
		FROM he_curriculum_courses
		WHERE tenant_id = $1 AND program_id = $2
		ORDER BY semester_index, code`, tenantID, programID)
	if err != nil {
		return nil, db.MapError(err, "curriculum not found")
	}
	defer rows.Close()
	out := make([]heDomain.CurriculumCourse, 0)
	for rows.Next() {
		c, err := scanCurriculum(rows)
		if err != nil {
			return nil, db.MapError(err, "curriculum row")
		}
		out = append(out, *c)
	}
	return out, db.MapError(rows.Err(), "curriculum")
}

func (r *CurriculumRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*heDomain.CurriculumCourse, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+curriculumCols+`
		FROM he_curriculum_courses WHERE tenant_id = $1 AND id = $2`, tenantID, id)
	c, err := scanCurriculum(row)
	if err != nil {
		return nil, db.MapError(err, "curriculum course not found")
	}
	return c, nil
}

func (r *CurriculumRepo) Create(ctx context.Context, c *heDomain.CurriculumCourse) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO he_curriculum_courses
		(id, tenant_id, program_id, code, title, sks, semester_index, prerequisite, required, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		c.ID, c.TenantID, c.ProgramID, c.Code, c.Title, c.SKS,
		c.SemesterIndex, c.Prerequisite, c.Required, c.CreatedAt)
	return db.MapError(err, "curriculum course")
}

// ---------------------------------------------------------------------------
// Semesters
// ---------------------------------------------------------------------------

// SemesterRepo persists semesters.
type SemesterRepo struct{ exec db.Executor }

const semesterCols = `id, tenant_id, program_id, code, name, starts_at, ends_at,
  max_sks, grading_scale, state, reopened_reason, created_at`

func scanSemester(row pgx.Row) (*heDomain.Semester, error) {
	var s heDomain.Semester
	var scale []byte
	if err := row.Scan(&s.ID, &s.TenantID, &s.ProgramID, &s.Code, &s.Name,
		&s.StartsAt, &s.EndsAt, &s.MaxSKS, &scale, &s.State, &s.ReopenedReason, &s.CreatedAt); err != nil {
		return nil, err
	}
	bands, err := decodeScale(scale)
	if err != nil {
		return nil, err
	}
	s.GradingScale = bands
	return &s, nil
}

func (r *SemesterRepo) List(ctx context.Context, tenantID uuid.UUID, programID *uuid.UUID) ([]heDomain.Semester, error) {
	query := `SELECT ` + semesterCols + ` FROM he_semesters WHERE tenant_id = $1`
	args := []any{tenantID}
	if programID != nil {
		query += ` AND program_id = $2`
		args = append(args, *programID)
	}
	query += ` ORDER BY starts_at DESC`
	rows, err := r.exec.Query(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err, "semesters not found")
	}
	defer rows.Close()
	out := make([]heDomain.Semester, 0)
	for rows.Next() {
		s, err := scanSemester(rows)
		if err != nil {
			return nil, db.MapError(err, "semester row")
		}
		out = append(out, *s)
	}
	return out, db.MapError(rows.Err(), "semesters")
}

func (r *SemesterRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*heDomain.Semester, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+semesterCols+`
		FROM he_semesters WHERE tenant_id = $1 AND id = $2`, tenantID, id)
	s, err := scanSemester(row)
	if err != nil {
		return nil, db.MapError(err, "semester not found")
	}
	return s, nil
}

func (r *SemesterRepo) Create(ctx context.Context, s *heDomain.Semester) error {
	scale, err := json.Marshal(s.GradingScale)
	if err != nil {
		return apperror.New(apperror.CodeInternal, "encode grading scale")
	}
	_, err = r.exec.Exec(ctx, `INSERT INTO he_semesters
		(id, tenant_id, program_id, code, name, starts_at, ends_at, max_sks, grading_scale, state, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $11)`,
		s.ID, s.TenantID, s.ProgramID, s.Code, s.Name, s.StartsAt, s.EndsAt,
		s.MaxSKS, scale, s.State, s.CreatedAt)
	return db.MapError(err, "semester")
}

func (r *SemesterRepo) Transition(ctx context.Context, tenantID, id uuid.UUID, from, to, reason string, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE he_semesters
		SET state = $4, reopened_at = CASE WHEN $4 = 'open' THEN $5 ELSE reopened_at END,
		    reopened_reason = CASE WHEN $4 = 'open' THEN $6 ELSE reopened_reason END,
		    updated_at = $5
		WHERE tenant_id = $1 AND id = $2 AND state = $3`,
		tenantID, id, from, to, at, reason)
	if err != nil {
		return db.MapError(err, "semester transition")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeConflict, "semester state changed")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Offerings
// ---------------------------------------------------------------------------

// OfferingRepo persists course offerings.
type OfferingRepo struct{ exec db.Executor }

const offeringCols = `id, tenant_id, semester_id, program_id, curriculum_course_id, course_id,
  code, title, sks, lecturer_user_id, capacity, state, created_at`

func scanOffering(row pgx.Row) (*heDomain.Offering, error) {
	var o heDomain.Offering
	if err := row.Scan(&o.ID, &o.TenantID, &o.SemesterID, &o.ProgramID, &o.CurriculumCourseID,
		&o.CourseID, &o.Code, &o.Title, &o.SKS, &o.LecturerUserID, &o.Capacity, &o.State, &o.CreatedAt); err != nil {
		return nil, err
	}
	return &o, nil
}

func (r *OfferingRepo) List(ctx context.Context, tenantID, semesterID uuid.UUID) ([]heDomain.Offering, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+offeringCols+`
		FROM he_offerings WHERE tenant_id = $1 AND semester_id = $2 ORDER BY code`, tenantID, semesterID)
	if err != nil {
		return nil, db.MapError(err, "offerings not found")
	}
	defer rows.Close()
	out := make([]heDomain.Offering, 0)
	for rows.Next() {
		o, err := scanOffering(rows)
		if err != nil {
			return nil, db.MapError(err, "offering row")
		}
		out = append(out, *o)
	}
	return out, db.MapError(rows.Err(), "offerings")
}

func (r *OfferingRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*heDomain.Offering, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+offeringCols+`
		FROM he_offerings WHERE tenant_id = $1 AND id = $2`, tenantID, id)
	o, err := scanOffering(row)
	if err != nil {
		return nil, db.MapError(err, "offering not found")
	}
	return o, nil
}

func (r *OfferingRepo) Create(ctx context.Context, o *heDomain.Offering) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO he_offerings
		(id, tenant_id, semester_id, program_id, curriculum_course_id, course_id,
		 code, title, sks, lecturer_user_id, capacity, state, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $13)`,
		o.ID, o.TenantID, o.SemesterID, o.ProgramID, o.CurriculumCourseID, o.CourseID,
		o.Code, o.Title, o.SKS, o.LecturerUserID, o.Capacity, o.State, o.CreatedAt)
	return db.MapError(err, "offering")
}

// ---------------------------------------------------------------------------
// KRS
// ---------------------------------------------------------------------------

// KRSRepo persists study plans and their items.
type KRSRepo struct{ exec db.Executor }

const krsCols = `k.id, k.tenant_id, k.semester_id, k.learner_user_id,
  COALESCE(NULLIF(u.display_name, ''), u.email::text, ''),
  k.state, k.total_sks, k.note, k.decision_reason, k.decided_at, k.created_at`

func (r *KRSRepo) get(ctx context.Context, where string, args ...any) (*heDomain.KRS, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+krsCols+`
		FROM he_krs k LEFT JOIN users u ON u.id = k.learner_user_id
		WHERE `+where, args...)
	var k heDomain.KRS
	if err := row.Scan(&k.ID, &k.TenantID, &k.SemesterID, &k.LearnerUserID, &k.LearnerName,
		&k.State, &k.TotalSKS, &k.Note, &k.DecisionReason, &k.DecidedAt, &k.CreatedAt); err != nil {
		return nil, db.MapError(err, "study plan not found")
	}
	items, err := r.items(ctx, k.TenantID, k.ID)
	if err != nil {
		return nil, err
	}
	k.Items = items
	return &k, nil
}

func (r *KRSRepo) items(ctx context.Context, tenantID, krsID uuid.UUID) ([]heDomain.KRSItem, error) {
	rows, err := r.exec.Query(ctx, `SELECT offering_id, sks FROM he_krs_items
		WHERE tenant_id = $1 AND krs_id = $2 ORDER BY offering_id`, tenantID, krsID)
	if err != nil {
		return nil, db.MapError(err, "study plan items")
	}
	defer rows.Close()
	out := make([]heDomain.KRSItem, 0)
	for rows.Next() {
		var item heDomain.KRSItem
		if err := rows.Scan(&item.OfferingID, &item.SKS); err != nil {
			return nil, db.MapError(err, "study plan item")
		}
		out = append(out, item)
	}
	return out, db.MapError(rows.Err(), "study plan items")
}

func (r *KRSRepo) ListBySemester(ctx context.Context, tenantID, semesterID uuid.UUID) ([]heDomain.KRS, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+krsCols+`
		FROM he_krs k LEFT JOIN users u ON u.id = k.learner_user_id
		WHERE k.tenant_id = $1 AND k.semester_id = $2
		ORDER BY u.display_name`, tenantID, semesterID)
	if err != nil {
		return nil, db.MapError(err, "study plans not found")
	}
	defer rows.Close()
	out := make([]heDomain.KRS, 0)
	for rows.Next() {
		var k heDomain.KRS
		if err := rows.Scan(&k.ID, &k.TenantID, &k.SemesterID, &k.LearnerUserID, &k.LearnerName,
			&k.State, &k.TotalSKS, &k.Note, &k.DecisionReason, &k.DecidedAt, &k.CreatedAt); err != nil {
			return nil, db.MapError(err, "study plan row")
		}
		out = append(out, k)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err, "study plans")
	}
	for i := range out {
		items, err := r.items(ctx, tenantID, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Items = items
	}
	return out, nil
}

func (r *KRSRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*heDomain.KRS, error) {
	return r.get(ctx, `k.tenant_id = $1 AND k.id = $2`, tenantID, id)
}

func (r *KRSRepo) GetForLearner(ctx context.Context, tenantID, semesterID, learnerID uuid.UUID) (*heDomain.KRS, error) {
	return r.get(ctx, `k.tenant_id = $1 AND k.semester_id = $2 AND k.learner_user_id = $3`,
		tenantID, semesterID, learnerID)
}

func (r *KRSRepo) Save(ctx context.Context, tenantID uuid.UUID, k *heDomain.KRS) error {
	if _, err := r.exec.Exec(ctx, `INSERT INTO he_krs
		(id, tenant_id, semester_id, learner_user_id, state, total_sks, note, decision_reason, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)
		ON CONFLICT (tenant_id, semester_id, learner_user_id) DO UPDATE
		SET total_sks = EXCLUDED.total_sks, note = EXCLUDED.note, updated_at = EXCLUDED.updated_at
		WHERE he_krs.state IN ('draft', 'rejected')`,
		k.ID, tenantID, k.SemesterID, k.LearnerUserID, k.State, k.TotalSKS, k.Note, k.DecisionReason, k.CreatedAt); err != nil {
		return db.MapError(err, "study plan")
	}
	// The upsert may have retained the existing row id when the learner already
	// had a plan; resolve the real id before replacing items.
	var id uuid.UUID
	if err := r.exec.QueryRow(ctx, `SELECT id FROM he_krs
		WHERE tenant_id = $1 AND semester_id = $2 AND learner_user_id = $3`,
		tenantID, k.SemesterID, k.LearnerUserID).Scan(&id); err != nil {
		return db.MapError(err, "study plan")
	}
	k.ID = id
	if _, err := r.exec.Exec(ctx, `DELETE FROM he_krs_items WHERE tenant_id = $1 AND krs_id = $2`, tenantID, id); err != nil {
		return db.MapError(err, "study plan items")
	}
	for _, item := range k.Items {
		if _, err := r.exec.Exec(ctx, `INSERT INTO he_krs_items (tenant_id, krs_id, offering_id, sks)
			VALUES ($1, $2, $3, $4)`, tenantID, id, item.OfferingID, item.SKS); err != nil {
			return db.MapError(err, "study plan item")
		}
	}
	return nil
}

func (r *KRSRepo) Transition(ctx context.Context, tenantID, id uuid.UUID, from, to string, actorID uuid.UUID, reason string, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE he_krs
		SET state = $4, decided_by = $5, decided_at = $6, decision_reason = $7, updated_at = $6
		WHERE tenant_id = $1 AND id = $2 AND state = $3`,
		tenantID, id, from, to, actorID, at, reason)
	if err != nil {
		return db.MapError(err, "study plan transition")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeConflict, "study plan state changed")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Results (read-only projections)
// ---------------------------------------------------------------------------

// ResultRepo reads released results; it only ever selects.
type ResultRepo struct{ exec db.Executor }

func (r *ResultRepo) SemesterResults(ctx context.Context, tenantID, semesterID, learnerID uuid.UUID) ([]heDomain.SemesterResult, error) {
	rows, err := r.exec.Query(ctx, `SELECT offering_id, code, title, sks, score_percent
		FROM he_semester_results
		WHERE tenant_id = $1 AND semester_id = $2 AND learner_user_id = $3
		ORDER BY code`, tenantID, semesterID, learnerID)
	if err != nil {
		return nil, db.MapError(err, "semester results")
	}
	defer rows.Close()
	out := make([]heDomain.SemesterResult, 0)
	for rows.Next() {
		var line heDomain.SemesterResult
		if err := rows.Scan(&line.OfferingID, &line.Code, &line.Title, &line.SKS, &line.ScorePercent); err != nil {
			return nil, db.MapError(err, "semester result")
		}
		out = append(out, line)
	}
	return out, db.MapError(rows.Err(), "semester results")
}

func (r *ResultRepo) TranscriptRows(ctx context.Context, tenantID, programID, learnerID uuid.UUID) ([]heDomain.TranscriptRow, error) {
	rows, err := r.exec.Query(ctx, `SELECT s.code, s.name, s.id, s.grading_scale
		FROM he_semesters s
		JOIN he_krs k ON k.semester_id = s.id AND k.tenant_id = s.tenant_id
		WHERE s.tenant_id = $1 AND s.program_id = $2 AND k.learner_user_id = $3
		  AND k.state = 'approved'
		ORDER BY s.starts_at`, tenantID, programID, learnerID)
	if err != nil {
		return nil, db.MapError(err, "transcript")
	}
	type semesterRow struct {
		code, name string
		id         uuid.UUID
		scale      []byte
	}
	var semesters []semesterRow
	for rows.Next() {
		var sr semesterRow
		if err := rows.Scan(&sr.code, &sr.name, &sr.id, &sr.scale); err != nil {
			rows.Close()
			return nil, db.MapError(err, "transcript semester")
		}
		semesters = append(semesters, sr)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, db.MapError(err, "transcript")
	}
	rows.Close()

	out := make([]heDomain.TranscriptRow, 0, len(semesters))
	for _, sr := range semesters {
		results, err := r.SemesterResults(ctx, tenantID, sr.id, learnerID)
		if err != nil {
			return nil, err
		}
		total := 0
		for _, line := range results {
			total += line.SKS
		}
		scale, err := decodeScale(sr.scale)
		if err != nil {
			return nil, err
		}
		out = append(out, heDomain.TranscriptRow{
			SemesterCode: sr.code, SemesterName: sr.name, TotalSKS: total, Results: results, Scale: scale,
		})
	}
	return out, nil
}

func (r *ResultRepo) LearnerName(ctx context.Context, tenantID, learnerID uuid.UUID) (string, error) {
	var name string
	if err := r.exec.QueryRow(ctx, `SELECT COALESCE(NULLIF(display_name, ''), email::text, '')
		FROM users WHERE id = $1`, learnerID).Scan(&name); err != nil {
		if err == pgx.ErrNoRows {
			return "", nil
		}
		return "", db.MapError(err, "learner")
	}
	return name, nil
}
