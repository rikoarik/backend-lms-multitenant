// Package postgres implements the WP11 corporate repositories. Every write runs
// inside the caller's tenant-scoped transaction so RLS applies. Completion is
// read from the corporate_course_completion security-invoker projection; this
// package never writes learning tables.
package postgres

import (
	"context"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	corpApp "github.com/dexotic/dexotic-lms/backend/internal/corporate/application"
	corpDomain "github.com/dexotic/dexotic-lms/backend/internal/corporate/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// Factory binds repositories to a scoped executor.
type Factory struct{}

// NewFactory builds the postgres repository factory.
func NewFactory() *Factory { return &Factory{} }

// For returns repositories bound to exec.
func (f *Factory) For(exec db.Executor) corpApp.Repos { return &repos{exec: exec} }

type repos struct{ exec db.Executor }

func (r *repos) Programs() corpApp.ProgramRepo        { return &ProgramRepo{exec: r.exec} }
func (r *repos) Competencies() corpApp.CompetencyRepo { return &CompetencyRepo{exec: r.exec} }
func (r *repos) Paths() corpApp.PathRepo              { return &PathRepo{exec: r.exec} }
func (r *repos) Assignments() corpApp.AssignmentRepo  { return &AssignmentRepo{exec: r.exec} }
func (r *repos) Evidence() corpApp.EvidenceRepo       { return &EvidenceRepo{exec: r.exec} }
func (r *repos) Completion() corpApp.CompletionRepo   { return &CompletionRepo{exec: r.exec} }

// ---------------------------------------------------------------------------
// Programs
// ---------------------------------------------------------------------------

type ProgramRepo struct{ exec db.Executor }

const programCols = `id, tenant_id, name, description, state, created_at`

func scanProgram(row pgx.Row) (*corpDomain.Program, error) {
	var p corpDomain.Program
	if err := row.Scan(&p.ID, &p.TenantID, &p.Name, &p.Description, &p.State, &p.CreatedAt); err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *ProgramRepo) List(ctx context.Context, tenantID uuid.UUID) ([]corpDomain.Program, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+programCols+` FROM corporate_programs
		WHERE tenant_id = $1 ORDER BY name`, tenantID)
	if err != nil {
		return nil, db.MapError(err, "programs not found")
	}
	defer rows.Close()
	out := make([]corpDomain.Program, 0)
	for rows.Next() {
		p, err := scanProgram(rows)
		if err != nil {
			return nil, db.MapError(err, "program row")
		}
		out = append(out, *p)
	}
	return out, db.MapError(rows.Err(), "programs")
}

func (r *ProgramRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*corpDomain.Program, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+programCols+` FROM corporate_programs
		WHERE tenant_id = $1 AND id = $2`, tenantID, id)
	p, err := scanProgram(row)
	if err != nil {
		return nil, db.MapError(err, "program not found")
	}
	return p, nil
}

func (r *ProgramRepo) Create(ctx context.Context, p *corpDomain.Program) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO corporate_programs
		(id, tenant_id, name, description, state, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $6)`,
		p.ID, p.TenantID, p.Name, p.Description, p.State, p.CreatedAt)
	return db.MapError(err, "program")
}

func (r *ProgramRepo) Transition(ctx context.Context, tenantID, id uuid.UUID, from, to string, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE corporate_programs SET state = $4, updated_at = $5
		WHERE tenant_id = $1 AND id = $2 AND state = $3`, tenantID, id, from, to, at)
	if err != nil {
		return db.MapError(err, "program transition")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeConflict, "program state changed")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Competencies
// ---------------------------------------------------------------------------

type CompetencyRepo struct{ exec db.Executor }

const competencyCols = `id, tenant_id, code, name, description, scale_min, scale_max, created_at`

func scanCompetency(row pgx.Row) (*corpDomain.Competency, error) {
	var c corpDomain.Competency
	if err := row.Scan(&c.ID, &c.TenantID, &c.Code, &c.Name, &c.Description, &c.ScaleMin, &c.ScaleMax, &c.CreatedAt); err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *CompetencyRepo) List(ctx context.Context, tenantID uuid.UUID) ([]corpDomain.Competency, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+competencyCols+` FROM corporate_competencies
		WHERE tenant_id = $1 ORDER BY code`, tenantID)
	if err != nil {
		return nil, db.MapError(err, "competencies not found")
	}
	defer rows.Close()
	out := make([]corpDomain.Competency, 0)
	for rows.Next() {
		c, err := scanCompetency(rows)
		if err != nil {
			return nil, db.MapError(err, "competency row")
		}
		out = append(out, *c)
	}
	return out, db.MapError(rows.Err(), "competencies")
}

func (r *CompetencyRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*corpDomain.Competency, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+competencyCols+` FROM corporate_competencies
		WHERE tenant_id = $1 AND id = $2`, tenantID, id)
	c, err := scanCompetency(row)
	if err != nil {
		return nil, db.MapError(err, "competency not found")
	}
	return c, nil
}

func (r *CompetencyRepo) Create(ctx context.Context, c *corpDomain.Competency) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO corporate_competencies
		(id, tenant_id, code, name, description, scale_min, scale_max, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)`,
		c.ID, c.TenantID, c.Code, c.Name, c.Description, c.ScaleMin, c.ScaleMax, c.CreatedAt)
	return db.MapError(err, "competency")
}

// ---------------------------------------------------------------------------
// Paths
// ---------------------------------------------------------------------------

type PathRepo struct{ exec db.Executor }

const pathCols = `id, tenant_id, program_id, name, description, validity_days, state, created_at`

func scanPath(row pgx.Row) (*corpDomain.Path, error) {
	var p corpDomain.Path
	if err := row.Scan(&p.ID, &p.TenantID, &p.ProgramID, &p.Name, &p.Description,
		&p.ValidityDays, &p.State, &p.CreatedAt); err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *PathRepo) items(ctx context.Context, tenantID, pathID uuid.UUID) ([]corpDomain.PathItem, error) {
	rows, err := r.exec.Query(ctx, `SELECT sequence, title, course_id, required
		FROM corporate_path_items WHERE tenant_id = $1 AND path_id = $2 ORDER BY sequence`,
		tenantID, pathID)
	if err != nil {
		return nil, db.MapError(err, "path items")
	}
	defer rows.Close()
	out := make([]corpDomain.PathItem, 0)
	for rows.Next() {
		var item corpDomain.PathItem
		if err := rows.Scan(&item.Sequence, &item.Title, &item.CourseID, &item.Required); err != nil {
			return nil, db.MapError(err, "path item")
		}
		out = append(out, item)
	}
	return out, db.MapError(rows.Err(), "path items")
}

func (r *PathRepo) List(ctx context.Context, tenantID uuid.UUID, programID *uuid.UUID) ([]corpDomain.Path, error) {
	query := `SELECT ` + pathCols + ` FROM corporate_paths WHERE tenant_id = $1`
	args := []any{tenantID}
	if programID != nil {
		query += ` AND program_id = $2`
		args = append(args, *programID)
	}
	query += ` ORDER BY name`
	rows, err := r.exec.Query(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err, "paths not found")
	}
	defer rows.Close()
	out := make([]corpDomain.Path, 0)
	for rows.Next() {
		p, err := scanPath(rows)
		if err != nil {
			return nil, db.MapError(err, "path row")
		}
		out = append(out, *p)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err, "paths")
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

func (r *PathRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*corpDomain.Path, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+pathCols+` FROM corporate_paths
		WHERE tenant_id = $1 AND id = $2`, tenantID, id)
	p, err := scanPath(row)
	if err != nil {
		return nil, db.MapError(err, "path not found")
	}
	items, err := r.items(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	p.Items = items
	return p, nil
}

func (r *PathRepo) Create(ctx context.Context, p *corpDomain.Path) error {
	if _, err := r.exec.Exec(ctx, `INSERT INTO corporate_paths
		(id, tenant_id, program_id, name, description, validity_days, state, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)`,
		p.ID, p.TenantID, p.ProgramID, p.Name, p.Description, p.ValidityDays, p.State, p.CreatedAt); err != nil {
		return db.MapError(err, "path")
	}
	for _, item := range p.Items {
		if _, err := r.exec.Exec(ctx, `INSERT INTO corporate_path_items
			(tenant_id, path_id, sequence, title, course_id, required)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			p.TenantID, p.ID, item.Sequence, item.Title, item.CourseID, item.Required); err != nil {
			return db.MapError(err, "path item")
		}
	}
	return nil
}

func (r *PathRepo) Transition(ctx context.Context, tenantID, id uuid.UUID, from, to string, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE corporate_paths SET state = $4, updated_at = $5
		WHERE tenant_id = $1 AND id = $2 AND state = $3`, tenantID, id, from, to, at)
	if err != nil {
		return db.MapError(err, "path transition")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeConflict, "path state changed")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Assignments
// ---------------------------------------------------------------------------

type AssignmentRepo struct{ exec db.Executor }

const assignmentCols = `a.id, a.tenant_id, a.path_id, a.learner_user_id,
  COALESCE(NULLIF(u.display_name, ''), u.email::text, ''),
  a.group_id, a.due_at, a.state, a.completed_at, a.extended_at, a.extension_reason, a.created_at`

func scanAssignment(row pgx.Row) (*corpDomain.Assignment, error) {
	var a corpDomain.Assignment
	if err := row.Scan(&a.ID, &a.TenantID, &a.PathID, &a.LearnerUserID, &a.LearnerName,
		&a.GroupID, &a.DueAt, &a.State, &a.CompletedAt, &a.ExtendedAt, &a.ExtensionReason, &a.CreatedAt); err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *AssignmentRepo) List(ctx context.Context, tenantID uuid.UUID, pathID, groupID *uuid.UUID) ([]corpDomain.Assignment, error) {
	query := `SELECT ` + assignmentCols + `
		FROM corporate_assignments a LEFT JOIN users u ON u.id = a.learner_user_id
		WHERE a.tenant_id = $1`
	args := []any{tenantID}
	if pathID != nil {
		args = append(args, *pathID)
		query += ` AND a.path_id = $` + strconv.Itoa(len(args))
	}
	if groupID != nil {
		args = append(args, *groupID)
		query += ` AND a.group_id = $` + strconv.Itoa(len(args))
	}
	query += ` ORDER BY a.due_at, u.display_name`
	rows, err := r.exec.Query(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err, "assignments not found")
	}
	defer rows.Close()
	out := make([]corpDomain.Assignment, 0)
	for rows.Next() {
		a, err := scanAssignment(rows)
		if err != nil {
			return nil, db.MapError(err, "assignment row")
		}
		out = append(out, *a)
	}
	return out, db.MapError(rows.Err(), "assignments")
}

func (r *AssignmentRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*corpDomain.Assignment, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+assignmentCols+`
		FROM corporate_assignments a LEFT JOIN users u ON u.id = a.learner_user_id
		WHERE a.tenant_id = $1 AND a.id = $2`, tenantID, id)
	a, err := scanAssignment(row)
	if err != nil {
		return nil, db.MapError(err, "assignment not found")
	}
	return a, nil
}

func (r *AssignmentRepo) Create(ctx context.Context, a *corpDomain.Assignment, actorID uuid.UUID) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO corporate_assignments
		(id, tenant_id, path_id, learner_user_id, group_id, due_at, state, assigned_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)`,
		a.ID, a.TenantID, a.PathID, a.LearnerUserID, a.GroupID, a.DueAt, a.State, actorID, a.CreatedAt)
	return db.MapError(err, "assignment")
}

func (r *AssignmentRepo) Extend(ctx context.Context, tenantID, id uuid.UUID, dueAt time.Time, reason string, actorID uuid.UUID, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE corporate_assignments
		SET due_at = $3, extended_at = $4, extension_reason = $5, updated_at = $4
		WHERE tenant_id = $1 AND id = $2 AND state = 'assigned'`,
		tenantID, id, dueAt, at, reason)
	if err != nil {
		return db.MapError(err, "assignment extension")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeConflict, "assignment state changed")
	}
	return nil
}

func (r *AssignmentRepo) MarkCompleted(ctx context.Context, tenantID, id uuid.UUID, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE corporate_assignments
		SET state = 'completed', completed_at = $3, updated_at = $3
		WHERE tenant_id = $1 AND id = $2 AND state = 'assigned'`, tenantID, id, at)
	if err != nil {
		return db.MapError(err, "assignment completion")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeConflict, "assignment state changed")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Competency evidence
// ---------------------------------------------------------------------------

type EvidenceRepo struct{ exec db.Executor }

const evidenceCols = `e.id, e.tenant_id, e.competency_id, e.learner_user_id,
  COALESCE(NULLIF(u.display_name, ''), u.email::text, ''),
  e.score, e.source, e.note, e.assessed_by, e.created_at`

func scanEvidence(row pgx.Row) (*corpDomain.Evidence, error) {
	var e corpDomain.Evidence
	if err := row.Scan(&e.ID, &e.TenantID, &e.CompetencyID, &e.LearnerID, &e.LearnerName,
		&e.Score, &e.Source, &e.Note, &e.AssessedBy, &e.CreatedAt); err != nil {
		return nil, err
	}
	return &e, nil
}

func (r *EvidenceRepo) List(ctx context.Context, tenantID uuid.UUID, learnerID, competencyID *uuid.UUID) ([]corpDomain.Evidence, error) {
	query := `SELECT ` + evidenceCols + `
		FROM corporate_competency_evidence e LEFT JOIN users u ON u.id = e.learner_user_id
		WHERE e.tenant_id = $1`
	args := []any{tenantID}
	if learnerID != nil {
		args = append(args, *learnerID)
		query += ` AND e.learner_user_id = $` + strconv.Itoa(len(args))
	}
	if competencyID != nil {
		args = append(args, *competencyID)
		query += ` AND e.competency_id = $` + strconv.Itoa(len(args))
	}
	query += ` ORDER BY e.created_at DESC`
	rows, err := r.exec.Query(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err, "evidence not found")
	}
	defer rows.Close()
	out := make([]corpDomain.Evidence, 0)
	for rows.Next() {
		e, err := scanEvidence(rows)
		if err != nil {
			return nil, db.MapError(err, "evidence row")
		}
		out = append(out, *e)
	}
	return out, db.MapError(rows.Err(), "evidence")
}

func (r *EvidenceRepo) Create(ctx context.Context, e *corpDomain.Evidence) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO corporate_competency_evidence
		(id, tenant_id, competency_id, learner_user_id, score, source, note, assessed_by, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		e.ID, e.TenantID, e.CompetencyID, e.LearnerID, e.Score, e.Source, e.Note, e.AssessedBy, e.CreatedAt)
	return db.MapError(err, "evidence")
}

// ---------------------------------------------------------------------------
// Completion projection
// ---------------------------------------------------------------------------

type CompletionRepo struct{ exec db.Executor }

func (r *CompletionRepo) ByCourse(ctx context.Context, tenantID, learnerID uuid.UUID, courseIDs []uuid.UUID) (map[uuid.UUID]corpDomain.Completion, error) {
	out := map[uuid.UUID]corpDomain.Completion{}
	if len(courseIDs) == 0 {
		return out, nil
	}
	rows, err := r.exec.Query(ctx, `SELECT course_id, required_lessons, completed_lessons, completion_percent, completed_at
		FROM corporate_course_completion
		WHERE tenant_id = $1 AND learner_user_id = $2 AND course_id = ANY($3)`,
		tenantID, learnerID, courseIDs)
	if err != nil {
		return nil, db.MapError(err, "completion not found")
	}
	defer rows.Close()
	for rows.Next() {
		var c corpDomain.Completion
		if err := rows.Scan(&c.CourseID, &c.RequiredLessons, &c.CompletedLessons, &c.Percent, &c.CompletedAt); err != nil {
			return nil, db.MapError(err, "completion row")
		}
		out[c.CourseID] = c
	}
	return out, db.MapError(rows.Err(), "completion")
}
