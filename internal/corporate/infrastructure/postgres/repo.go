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

	corpApp "github.com/dexotic/dexotic-lms/internal/corporate/application"
	corpDomain "github.com/dexotic/dexotic-lms/internal/corporate/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
)

// Factory binds repositories to a scoped executor.
type Factory struct{}

// NewFactory builds the postgres repository factory.
func NewFactory() *Factory { return &Factory{} }

// For returns repositories bound to exec.
func (f *Factory) For(exec db.Executor) corpApp.Repos { return &repos{exec: exec} }

type repos struct{ exec db.Executor }

func (r *repos) Programs() corpApp.ProgramRepo        { return &ProgramRepo{exec: r.exec} }
func (r *repos) Groups() corpApp.GroupRepo            { return &GroupRepo{exec: r.exec} }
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

func (r *AssignmentRepo) CreateForGroup(ctx context.Context, tenantID, pathID, groupID uuid.UUID, dueAt time.Time,
	learnerIDs []uuid.UUID, actorID uuid.UUID, at time.Time) (int, error) {
	tag, err := r.exec.Exec(ctx, `INSERT INTO corporate_assignments
		(id, tenant_id, path_id, learner_user_id, group_id, due_at, state, assigned_by, created_at, updated_at)
		SELECT gen_random_uuid(), $1, $2, member, $3, $4, 'assigned', $5, $6, $6
		FROM unnest($7::uuid[]) AS member
		ON CONFLICT (tenant_id, path_id, learner_user_id) DO NOTHING`,
		tenantID, pathID, groupID, dueAt, actorID, at, learnerIDs)
	if err != nil {
		return 0, db.MapError(err, "group assignment")
	}
	return int(tag.RowsAffected()), nil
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

// ---------------------------------------------------------------------------
// Groups
// ---------------------------------------------------------------------------

type GroupRepo struct{ exec db.Executor }

const groupSelect = `SELECT g.id, g.tenant_id, g.branch_id, g.name, g.description, g.state, g.created_at,
	COALESCE((SELECT u.display_name FROM corporate_group_members m
		JOIN users u ON u.id = m.user_id
		JOIN memberships mm ON mm.tenant_id = m.tenant_id AND mm.user_id = m.user_id
		WHERE m.tenant_id = g.tenant_id AND m.group_id = g.id AND m.role = 'supervisor'
		  AND mm.status = 'active'
		ORDER BY m.created_at, u.display_name LIMIT 1), '') AS manager,
	(SELECT count(*)::int FROM corporate_group_members m
		JOIN memberships mm ON mm.tenant_id = m.tenant_id AND mm.user_id = m.user_id
		WHERE m.tenant_id = g.tenant_id AND m.group_id = g.id AND mm.status = 'active') AS headcount
	FROM corporate_groups g`

func scanGroup(row pgx.Row) (*corpDomain.Group, error) {
	var g corpDomain.Group
	if err := row.Scan(&g.ID, &g.TenantID, &g.BranchID, &g.Name, &g.Description,
		&g.State, &g.CreatedAt, &g.Manager, &g.Headcount); err != nil {
		return nil, err
	}
	return &g, nil
}

func (r *GroupRepo) List(ctx context.Context, tenantID uuid.UUID) ([]corpDomain.Group, error) {
	rows, err := r.exec.Query(ctx, groupSelect+` WHERE g.tenant_id = $1 ORDER BY g.name`, tenantID)
	if err != nil {
		return nil, db.MapError(err, "groups not found")
	}
	defer rows.Close()
	out := make([]corpDomain.Group, 0)
	for rows.Next() {
		g, err := scanGroup(rows)
		if err != nil {
			return nil, db.MapError(err, "group row")
		}
		out = append(out, *g)
	}
	return out, db.MapError(rows.Err(), "groups")
}

func (r *GroupRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*corpDomain.Group, error) {
	row := r.exec.QueryRow(ctx, groupSelect+` WHERE g.tenant_id = $1 AND g.id = $2`, tenantID, id)
	g, err := scanGroup(row)
	if err != nil {
		return nil, db.MapError(err, "group not found")
	}
	return g, nil
}

func (r *GroupRepo) Create(ctx context.Context, g *corpDomain.Group) error {
	tag, err := r.exec.Exec(ctx, `INSERT INTO corporate_groups
		(id, tenant_id, branch_id, name, description, state, created_at, updated_at)
		SELECT $1, $2, $3, $4, $5, $6, $7, $7
		WHERE ($3::uuid IS NULL OR EXISTS (SELECT FROM branches WHERE tenant_id=$2 AND id=$3))`,
		g.ID, g.TenantID, g.BranchID, g.Name, g.Description, g.State, g.CreatedAt)
	if err != nil {
		return db.MapError(err, "failed to create group")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "the branch is not in this workspace")
	}
	return nil
}

func (r *GroupRepo) SetState(ctx context.Context, tenantID, id uuid.UUID, state string, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE corporate_groups SET state = $3, updated_at = $4
		WHERE tenant_id = $1 AND id = $2`, tenantID, id, state, at)
	if err != nil {
		return db.MapError(err, "failed to update group")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "group not found")
	}
	return nil
}

func (r *GroupRepo) Members(ctx context.Context, tenantID, groupID uuid.UUID) ([]corpDomain.GroupMember, error) {
	rows, err := r.exec.Query(ctx, `SELECT m.group_id, m.user_id, m.role, COALESCE(u.display_name, ''), m.created_at
		FROM corporate_group_members m LEFT JOIN users u ON u.id = m.user_id
		WHERE m.tenant_id = $1 AND m.group_id = $2
		ORDER BY m.role DESC, u.display_name`, tenantID, groupID)
	if err != nil {
		return nil, db.MapError(err, "group members not found")
	}
	defer rows.Close()
	out := make([]corpDomain.GroupMember, 0)
	for rows.Next() {
		var m corpDomain.GroupMember
		if err := rows.Scan(&m.GroupID, &m.UserID, &m.Role, &m.DisplayName, &m.CreatedAt); err != nil {
			return nil, db.MapError(err, "group member row")
		}
		out = append(out, m)
	}
	return out, db.MapError(rows.Err(), "group members")
}

func (r *GroupRepo) AddMember(
	ctx context.Context, tenantID, groupID, userID uuid.UUID, role string, at time.Time,
) error {
	tag, err := r.exec.Exec(ctx, `INSERT INTO corporate_group_members (tenant_id, group_id, user_id, role, created_at)
		SELECT $1, $2, $3, $4, $5 FROM memberships mm
		WHERE mm.tenant_id = $1 AND mm.user_id = $3 AND mm.status = 'active'
		ON CONFLICT (group_id, user_id) DO UPDATE SET role = EXCLUDED.role`,
		tenantID, groupID, userID, role, at)
	if err != nil {
		return db.MapError(err, "failed to add group member")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "active workspace member not found")
	}
	return nil
}

func (r *GroupRepo) RemoveMember(ctx context.Context, tenantID, groupID, userID uuid.UUID) error {
	tag, err := r.exec.Exec(ctx, `DELETE FROM corporate_group_members
		WHERE tenant_id = $1 AND group_id = $2 AND user_id = $3`, tenantID, groupID, userID)
	if err != nil {
		return db.MapError(err, "failed to remove group member")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "group member not found")
	}
	return nil
}

func (r *GroupRepo) Supervises(ctx context.Context, tenantID, groupID, userID uuid.UUID) (bool, error) {
	var ok bool
	err := r.exec.QueryRow(ctx, `SELECT EXISTS(
		SELECT FROM corporate_group_members m
		JOIN memberships mm ON mm.tenant_id = m.tenant_id AND mm.user_id = m.user_id
		WHERE m.tenant_id = $1 AND m.group_id = $2 AND m.user_id = $3
		  AND m.role = 'supervisor' AND mm.status = 'active')`, tenantID, groupID, userID).Scan(&ok)
	if err != nil {
		return false, db.MapError(err, "group supervisor check")
	}
	return ok, nil
}

func (r *GroupRepo) ActiveMemberIDs(ctx context.Context, tenantID, groupID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := r.exec.Query(ctx, `SELECT m.user_id FROM corporate_group_members m
		JOIN memberships mm ON mm.tenant_id = m.tenant_id AND mm.user_id = m.user_id
		WHERE m.tenant_id = $1 AND m.group_id = $2 AND mm.status = 'active'
		ORDER BY m.created_at`, tenantID, groupID)
	if err != nil {
		return nil, db.MapError(err, "group members not found")
	}
	defer rows.Close()
	out := make([]uuid.UUID, 0)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, db.MapError(err, "group member id")
		}
		out = append(out, id)
	}
	return out, db.MapError(rows.Err(), "group members")
}
