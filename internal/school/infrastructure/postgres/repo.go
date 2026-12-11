// Package postgres implements the WP10 school repositories. Every write runs
// inside the caller's tenant-scoped transaction so RLS applies. Released results
// are read through the academic_released_results security-invoker projection;
// this package never writes learning or assessment tables.
package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	schoolApp "github.com/dexotic/dexotic-lms/internal/school/application"
	schoolDomain "github.com/dexotic/dexotic-lms/internal/school/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
)

// Factory binds repositories to a scoped executor.
type Factory struct{}

// NewFactory builds the postgres repository factory.
func NewFactory() *Factory { return &Factory{} }

// For returns repositories bound to exec.
func (f *Factory) For(exec db.Executor) schoolApp.Repos { return &repos{exec: exec} }

type repos struct{ exec db.Executor }

func (r *repos) Guardians() schoolApp.GuardianRepo    { return &GuardianRepo{exec: r.exec} }
func (r *repos) Years() schoolApp.YearRepo            { return &YearRepo{exec: r.exec} }
func (r *repos) Terms() schoolApp.TermRepo            { return &TermRepo{exec: r.exec} }
func (r *repos) Classes() schoolApp.ClassRepo         { return &ClassRepo{exec: r.exec} }
func (r *repos) Roster() schoolApp.RosterRepo         { return &RosterRepo{exec: r.exec} }
func (r *repos) Attendance() schoolApp.AttendanceRepo { return &AttendanceRepo{exec: r.exec} }
func (r *repos) Reports() schoolApp.ReportRepo        { return &ReportRepo{exec: r.exec} }
func (r *repos) Results() schoolApp.ResultRepo        { return &ResultRepo{exec: r.exec} }
func (r *repos) Promotions() schoolApp.PromotionRepo  { return &PromotionRepo{exec: r.exec} }

func decodeScale(raw []byte) ([]schoolDomain.GradeBand, error) {
	if len(raw) == 0 {
		return []schoolDomain.GradeBand{}, nil
	}
	var bands []schoolDomain.GradeBand
	if err := json.Unmarshal(raw, &bands); err != nil {
		return nil, apperror.New(apperror.CodeInternal, "invalid grading scale stored for the period")
	}
	if bands == nil {
		bands = []schoolDomain.GradeBand{}
	}
	return bands, nil
}

// ---------------------------------------------------------------------------
// Guardians
// ---------------------------------------------------------------------------

// GuardianRepo persists the school-scoped guardian relationship and consent.
type GuardianRepo struct{ exec db.Executor }

const guardianCols = `g.id, g.guardian_user_id,
  COALESCE(NULLIF(gu.display_name, ''), gu.email::text, ''),
  g.learner_user_id,
  COALESCE(NULLIF(lu.display_name, ''), lu.email::text, ''),
  g.relationship, g.state, g.consent_state, g.consent_policy,
  g.consent_granted_at, g.verified_at, COALESCE(g.revoke_reason, ''), g.created_at`

func scanGuardian(row pgx.Row) (*schoolDomain.Guardian, error) {
	var g schoolDomain.Guardian
	if err := row.Scan(&g.ID, &g.GuardianUserID, &g.GuardianName, &g.LearnerUserID, &g.LearnerName,
		&g.Relationship, &g.State, &g.ConsentState, &g.ConsentPolicy,
		&g.ConsentGrantedAt, &g.VerifiedAt, &g.RevokedReason, &g.CreatedAt); err != nil {
		return nil, err
	}
	return &g, nil
}

func (r *GuardianRepo) List(ctx context.Context, tenantID uuid.UUID) ([]schoolDomain.Guardian, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+guardianCols+`
		FROM school_guardians g
		LEFT JOIN users gu ON gu.id = g.guardian_user_id
		LEFT JOIN users lu ON lu.id = g.learner_user_id
		WHERE g.tenant_id = $1
		ORDER BY lu.display_name, gu.display_name`, tenantID)
	if err != nil {
		return nil, db.MapError(err, "guardians not found")
	}
	defer rows.Close()
	out := make([]schoolDomain.Guardian, 0)
	for rows.Next() {
		g, err := scanGuardian(rows)
		if err != nil {
			return nil, db.MapError(err, "guardian row")
		}
		out = append(out, *g)
	}
	return out, db.MapError(rows.Err(), "guardians")
}

func (r *GuardianRepo) ListForGuardian(ctx context.Context, tenantID, guardianID uuid.UUID) ([]schoolDomain.Guardian, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+guardianCols+`
		FROM school_guardians g
		LEFT JOIN users gu ON gu.id = g.guardian_user_id
		LEFT JOIN users lu ON lu.id = g.learner_user_id
		WHERE g.tenant_id = $1 AND g.guardian_user_id = $2
		ORDER BY lu.display_name`, tenantID, guardianID)
	if err != nil {
		return nil, db.MapError(err, "guardian links not found")
	}
	defer rows.Close()
	out := make([]schoolDomain.Guardian, 0)
	for rows.Next() {
		g, err := scanGuardian(rows)
		if err != nil {
			return nil, db.MapError(err, "guardian row")
		}
		out = append(out, *g)
	}
	return out, db.MapError(rows.Err(), "guardian links")
}

func (r *GuardianRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*schoolDomain.Guardian, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+guardianCols+`
		FROM school_guardians g
		LEFT JOIN users gu ON gu.id = g.guardian_user_id
		LEFT JOIN users lu ON lu.id = g.learner_user_id
		WHERE g.tenant_id = $1 AND g.id = $2`, tenantID, id)
	g, err := scanGuardian(row)
	if err != nil {
		return nil, db.MapError(err, "guardian not found")
	}
	return g, nil
}

func (r *GuardianRepo) Insert(ctx context.Context, g *schoolDomain.Guardian) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO school_guardians
		(id, tenant_id, guardian_user_id, learner_user_id, relationship, state, consent_state, consent_policy, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)`,
		g.ID, g.TenantID, g.GuardianUserID, g.LearnerUserID, g.Relationship, g.State, g.ConsentState, g.ConsentPolicy, g.CreatedAt)
	return db.MapError(err, "guardian link")
}

func (r *GuardianRepo) Verify(ctx context.Context, tenantID, id uuid.UUID, actorID uuid.UUID, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE school_guardians
		SET state = $3, verified_at = $4, verified_by = $5, updated_at = $4
		WHERE tenant_id = $1 AND id = $2`, tenantID, id, schoolDomain.GuardianVerified, at, actorID)
	if err != nil {
		return db.MapError(err, "guardian verify")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "guardian not found")
	}
	return nil
}

func (r *GuardianRepo) SetConsent(ctx context.Context, tenantID, id uuid.UUID, consent string, at time.Time) error {
	var grantedAt *time.Time
	var revokedAt *time.Time
	if consent == schoolDomain.ConsentGranted {
		grantedAt = &at
	} else {
		revokedAt = &at
	}
	tag, err := r.exec.Exec(ctx, `UPDATE school_guardians
		SET consent_state = $3, consent_granted_at = $4, consent_revoked_at = $5, updated_at = $6
		WHERE tenant_id = $1 AND id = $2`, tenantID, id, consent, grantedAt, revokedAt, at)
	if err != nil {
		return db.MapError(err, "guardian consent")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "guardian not found")
	}
	return nil
}

func (r *GuardianRepo) Revoke(ctx context.Context, tenantID, id uuid.UUID, at time.Time, reason string) error {
	tag, err := r.exec.Exec(ctx, `UPDATE school_guardians
		SET state = $3, consent_state = $4, revoked_at = $5, revoke_reason = $6, updated_at = $5
		WHERE tenant_id = $1 AND id = $2`,
		tenantID, id, schoolDomain.GuardianRevoked, schoolDomain.ConsentRevoked, at, reason)
	if err != nil {
		return db.MapError(err, "guardian revoke")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "guardian not found")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Academic years
// ---------------------------------------------------------------------------

// YearRepo persists academic years.
type YearRepo struct{ exec db.Executor }

const yearCols = `id, name, starts_at, ends_at, state, grading_scale, created_at`

func scanYear(row pgx.Row) (*schoolDomain.AcademicYear, error) {
	var y schoolDomain.AcademicYear
	var raw []byte
	if err := row.Scan(&y.ID, &y.Name, &y.StartsAt, &y.EndsAt, &y.State, &raw, &y.CreatedAt); err != nil {
		return nil, err
	}
	scale, err := decodeScale(raw)
	if err != nil {
		return nil, err
	}
	y.GradingScale = scale
	return &y, nil
}

func (r *YearRepo) List(ctx context.Context, tenantID uuid.UUID) ([]schoolDomain.AcademicYear, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+yearCols+` FROM school_academic_years
		WHERE tenant_id = $1 ORDER BY starts_at DESC`, tenantID)
	if err != nil {
		return nil, db.MapError(err, "academic years not found")
	}
	defer rows.Close()
	out := make([]schoolDomain.AcademicYear, 0)
	for rows.Next() {
		y, err := scanYear(rows)
		if err != nil {
			return nil, db.MapError(err, "academic year row")
		}
		out = append(out, *y)
	}
	return out, db.MapError(rows.Err(), "academic years")
}

func (r *YearRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*schoolDomain.AcademicYear, error) {
	return r.get(ctx, tenantID, id, "")
}

func (r *YearRepo) GetForUpdate(ctx context.Context, tenantID, id uuid.UUID) (*schoolDomain.AcademicYear, error) {
	return r.get(ctx, tenantID, id, " FOR NO KEY UPDATE")
}

func (r *YearRepo) GetForShare(ctx context.Context, tenantID, id uuid.UUID) (*schoolDomain.AcademicYear, error) {
	return r.get(ctx, tenantID, id, " FOR SHARE")
}

func (r *YearRepo) get(ctx context.Context, tenantID, id uuid.UUID, lock string) (*schoolDomain.AcademicYear, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+yearCols+` FROM school_academic_years
		WHERE tenant_id = $1 AND id = $2`+lock, tenantID, id)
	y, err := scanYear(row)
	if err != nil {
		return nil, db.MapError(err, "academic year not found")
	}
	return y, nil
}

func (r *YearRepo) Create(ctx context.Context, y *schoolDomain.AcademicYear) error {
	scale, err := json.Marshal(y.GradingScale)
	if err != nil {
		return apperror.New(apperror.CodeInternal, "failed to encode grading scale")
	}
	_, err = r.exec.Exec(ctx, `INSERT INTO school_academic_years
		(id, tenant_id, name, starts_at, ends_at, state, grading_scale, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)`,
		y.ID, y.TenantID, y.Name, y.StartsAt, y.EndsAt, y.State, scale, y.CreatedAt)
	return db.MapError(err, "academic year")
}

func (r *YearRepo) Transition(ctx context.Context, tenantID, id uuid.UUID, from, to string, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE school_academic_years
		SET state = $4, updated_at = $5
		WHERE tenant_id = $1 AND id = $2 AND state = $3`, tenantID, id, from, to, at)
	if err != nil {
		return db.MapError(err, "academic year transition")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeConflict, "academic year state changed; reload and retry")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Terms
// ---------------------------------------------------------------------------

// TermRepo persists terms.
type TermRepo struct{ exec db.Executor }

const termCols = `id, academic_year_id, name, sequence, starts_at, ends_at, state, grading_scale, reopened_reason, created_at`

func scanTerm(row pgx.Row) (*schoolDomain.Term, error) {
	var t schoolDomain.Term
	var raw []byte
	if err := row.Scan(&t.ID, &t.AcademicYearID, &t.Name, &t.Sequence, &t.StartsAt, &t.EndsAt,
		&t.State, &raw, &t.ReopenedReason, &t.CreatedAt); err != nil {
		return nil, err
	}
	scale, err := decodeScale(raw)
	if err != nil {
		return nil, err
	}
	t.GradingScale = scale
	return &t, nil
}

func (r *TermRepo) List(ctx context.Context, tenantID uuid.UUID, yearID *uuid.UUID) ([]schoolDomain.Term, error) {
	query := `SELECT ` + termCols + ` FROM school_terms WHERE tenant_id = $1`
	args := []any{tenantID}
	if yearID != nil {
		query += ` AND academic_year_id = $2`
		args = append(args, *yearID)
	}
	query += ` ORDER BY starts_at ASC, sequence ASC`
	rows, err := r.exec.Query(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err, "terms not found")
	}
	defer rows.Close()
	out := make([]schoolDomain.Term, 0)
	for rows.Next() {
		t, err := scanTerm(rows)
		if err != nil {
			return nil, db.MapError(err, "term row")
		}
		out = append(out, *t)
	}
	return out, db.MapError(rows.Err(), "terms")
}

func (r *TermRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*schoolDomain.Term, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+termCols+` FROM school_terms
		WHERE tenant_id = $1 AND id = $2`, tenantID, id)
	t, err := scanTerm(row)
	if err != nil {
		return nil, db.MapError(err, "term not found")
	}
	return t, nil
}

func (r *TermRepo) GetForAttendance(ctx context.Context, tenantID, id uuid.UUID) (*schoolDomain.Term, error) {
	t, err := scanTerm(r.exec.QueryRow(ctx, `SELECT `+termCols+` FROM school_terms
		WHERE tenant_id = $1 AND id = $2 FOR SHARE`, tenantID, id))
	if err != nil {
		return nil, db.MapError(err, "term not found")
	}
	return t, nil
}

func (r *TermRepo) Create(ctx context.Context, t *schoolDomain.Term) error {
	scale, err := json.Marshal(t.GradingScale)
	if err != nil {
		return apperror.New(apperror.CodeInternal, "failed to encode grading scale")
	}
	_, err = r.exec.Exec(ctx, `INSERT INTO school_terms
		(id, tenant_id, academic_year_id, name, sequence, starts_at, ends_at, state, grading_scale, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)`,
		t.ID, t.TenantID, t.AcademicYearID, t.Name, t.Sequence, t.StartsAt, t.EndsAt, t.State, scale, t.CreatedAt)
	return db.MapError(err, "term")
}

func (r *TermRepo) Transition(ctx context.Context, tenantID, id uuid.UUID, from, to, reason string, at time.Time) error {
	var reopenedAt *time.Time
	if from == schoolDomain.TermClosed && to == schoolDomain.TermActive {
		reopenedAt = &at
	}
	tag, err := r.exec.Exec(ctx, `UPDATE school_terms
		SET state = $4, reopened_at = COALESCE($5, reopened_at),
		    reopened_reason = CASE WHEN $5 IS NULL THEN reopened_reason ELSE $6 END,
		    updated_at = $7
		WHERE tenant_id = $1 AND id = $2 AND state = $3`, tenantID, id, from, to, reopenedAt, reason, at)
	if err != nil {
		return db.MapError(err, "term transition")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeConflict, "term state changed; reload and retry")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Classes
// ---------------------------------------------------------------------------

// ClassRepo persists classes and their subject mapping.
type ClassRepo struct{ exec db.Executor }

const classSelect = `SELECT c.id, c.tenant_id, c.branch_id, c.term_id, c.name, c.homeroom_teacher_user_id,
  COALESCE(NULLIF(u.display_name, ''), u.email::text, ''), c.room, c.capacity,
  (SELECT count(*) FROM school_roster_members rm
     WHERE rm.class_id = c.id AND rm.member_role = 'learner' AND rm.state = 'active'),
  c.created_at
  FROM school_classes c LEFT JOIN users u ON u.id = c.homeroom_teacher_user_id`

func (r *ClassRepo) List(ctx context.Context, tenantID uuid.UUID, termID *uuid.UUID) ([]schoolDomain.Class, error) {
	query := classSelect + ` WHERE c.tenant_id = $1`
	args := []any{tenantID}
	if termID != nil {
		query += ` AND c.term_id = $2`
		args = append(args, *termID)
	}
	query += ` ORDER BY c.name`
	rows, err := r.exec.Query(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err, "classes not found")
	}
	defer rows.Close()
	classes := make([]schoolDomain.Class, 0)
	for rows.Next() {
		c, err := scanClass(rows)
		if err != nil {
			return nil, db.MapError(err, "class row")
		}
		classes = append(classes, *c)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err, "classes")
	}
	for i := range classes {
		subjects, err := r.subjects(ctx, tenantID, classes[i].ID)
		if err != nil {
			return nil, err
		}
		classes[i].Subjects = subjects
	}
	return classes, nil
}

func (r *ClassRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*schoolDomain.Class, error) {
	row := r.exec.QueryRow(ctx, classSelect+` WHERE c.tenant_id = $1 AND c.id = $2`, tenantID, id)
	c, err := scanClass(row)
	if err != nil {
		return nil, db.MapError(err, "class not found")
	}
	subjects, err := r.subjects(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	c.Subjects = subjects
	return c, nil
}

func scanClass(row pgx.Row) (*schoolDomain.Class, error) {
	var c schoolDomain.Class
	if err := row.Scan(&c.ID, &c.TenantID, &c.BranchID, &c.TermID, &c.Name, &c.HomeroomTeacherID,
		&c.HomeroomTeacher, &c.Room, &c.Capacity, &c.LearnerCount, &c.CreatedAt); err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *ClassRepo) subjects(ctx context.Context, tenantID, classID uuid.UUID) ([]schoolDomain.Subject, error) {
	rows, err := r.exec.Query(ctx, `SELECT subject_name, course_id
		FROM school_class_subjects WHERE tenant_id = $1 AND class_id = $2
		ORDER BY subject_name`, tenantID, classID)
	if err != nil {
		return nil, db.MapError(err, "class subjects")
	}
	defer rows.Close()
	out := make([]schoolDomain.Subject, 0)
	for rows.Next() {
		var s schoolDomain.Subject
		if err := rows.Scan(&s.Name, &s.CourseID); err != nil {
			return nil, db.MapError(err, "class subject row")
		}
		out = append(out, s)
	}
	return out, db.MapError(rows.Err(), "class subjects")
}

func (r *ClassRepo) Create(ctx context.Context, c *schoolDomain.Class) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO school_classes
		(id, tenant_id, branch_id, term_id, name, homeroom_teacher_user_id, room, capacity, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)`,
		c.ID, c.TenantID, c.BranchID, c.TermID, c.Name, c.HomeroomTeacherID, c.Room, c.Capacity, c.CreatedAt)
	if err != nil {
		return db.MapError(err, "class")
	}
	for _, s := range c.Subjects {
		if _, err := r.exec.Exec(ctx, `INSERT INTO school_class_subjects
			(tenant_id, class_id, subject_name, course_id) VALUES ($1, $2, $3, $4)`,
			c.TenantID, c.ID, s.Name, s.CourseID); err != nil {
			return db.MapError(err, "class subject")
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Roster
// ---------------------------------------------------------------------------

// RosterRepo persists class placement without deleting history.
type RosterRepo struct{ exec db.Executor }

func (r *RosterRepo) List(ctx context.Context, tenantID, classID uuid.UUID) ([]schoolDomain.RosterMember, error) {
	rows, err := r.exec.Query(ctx, `SELECT user_id, COALESCE(display_name,''), COALESCE(email,''), member_role, state
		FROM school_class_roster_view
		WHERE tenant_id = $1 AND class_id = $2
		ORDER BY member_role DESC, display_name`, tenantID, classID)
	if err != nil {
		return nil, db.MapError(err, "roster not found")
	}
	defer rows.Close()
	out := make([]schoolDomain.RosterMember, 0)
	for rows.Next() {
		var m schoolDomain.RosterMember
		if err := rows.Scan(&m.UserID, &m.DisplayName, &m.Email, &m.Role, &m.State); err != nil {
			return nil, db.MapError(err, "roster row")
		}
		out = append(out, m)
	}
	return out, db.MapError(rows.Err(), "roster")
}

func (r *RosterRepo) LockAssignedTeacher(ctx context.Context, tenantID, classID, teacherID uuid.UUID) error {
	var userID uuid.UUID
	err := r.exec.QueryRow(ctx, `SELECT user_id FROM school_roster_members
		WHERE tenant_id = $1 AND class_id = $2 AND user_id = $3
		  AND member_role = 'teacher' AND state = 'active'
		FOR SHARE`, tenantID, classID, teacherID).Scan(&userID)
	if err == pgx.ErrNoRows {
		return apperror.New(apperror.CodeDenied, "the teacher is not assigned to this class")
	}
	return db.MapError(err, "class teacher")
}

func (r *RosterRepo) LockActiveLearner(ctx context.Context, tenantID, classID, learnerID uuid.UUID) error {
	var userID uuid.UUID
	err := r.exec.QueryRow(ctx, `SELECT user_id FROM school_roster_members
		WHERE tenant_id = $1 AND class_id = $2 AND user_id = $3
		  AND member_role = 'learner' AND state = 'active'
		FOR SHARE`, tenantID, classID, learnerID).Scan(&userID)
	if err == pgx.ErrNoRows {
		return apperror.New(apperror.CodeDenied, "the learner is not active in this class")
	}
	return db.MapError(err, "class learner")
}

func (r *RosterRepo) ListLearnersByTerm(ctx context.Context, tenantID, termID uuid.UUID) ([]schoolApp.LearnerPlacement, error) {
	rows, err := r.exec.Query(ctx, `SELECT rm.user_id,
		  COALESCE(NULLIF(u.display_name, ''), u.email::text, ''), c.id, c.name
		FROM school_roster_members rm
		JOIN school_classes c ON c.id = rm.class_id
		LEFT JOIN users u ON u.id = rm.user_id
		WHERE rm.tenant_id = $1 AND rm.member_role = 'learner' AND rm.state = 'active'
		  AND c.term_id = $2
		ORDER BY c.name, 2`, tenantID, termID)
	if err != nil {
		return nil, db.MapError(err, "term learners not found")
	}
	defer rows.Close()
	out := make([]schoolApp.LearnerPlacement, 0)
	for rows.Next() {
		var p schoolApp.LearnerPlacement
		if err := rows.Scan(&p.UserID, &p.DisplayName, &p.ClassID, &p.ClassName); err != nil {
			return nil, db.MapError(err, "term learner row")
		}
		out = append(out, p)
	}
	return out, db.MapError(rows.Err(), "term learners")
}

func (r *RosterRepo) CurrentPlacement(ctx context.Context, tenantID, learnerID uuid.UUID) (*schoolApp.LearnerPlacement, error) {
	row := r.exec.QueryRow(ctx, `SELECT rm.user_id,
		  COALESCE(NULLIF(u.display_name, ''), u.email::text, ''), c.id, c.name
		FROM school_roster_members rm
		JOIN school_classes c ON c.id = rm.class_id
		JOIN school_terms t ON t.id = c.term_id
		LEFT JOIN users u ON u.id = rm.user_id
		WHERE rm.tenant_id = $1 AND rm.user_id = $2 AND rm.member_role = 'learner'
		  AND rm.state = 'active'
		ORDER BY t.starts_at DESC, c.name
		LIMIT 1`, tenantID, learnerID)
	var p schoolApp.LearnerPlacement
	if err := row.Scan(&p.UserID, &p.DisplayName, &p.ClassID, &p.ClassName); err != nil {
		if err == pgx.ErrNoRows {
			return nil, apperror.New(apperror.CodeNotFound, "learner is not placed in an active class")
		}
		return nil, db.MapError(err, "placement")
	}
	return &p, nil
}

func (r *RosterRepo) Upsert(ctx context.Context, tenantID, classID uuid.UUID, m *schoolDomain.RosterMember) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO school_roster_members
		(id, tenant_id, class_id, user_id, member_role, state)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (tenant_id, class_id, user_id)
		DO UPDATE SET member_role = EXCLUDED.member_role, state = EXCLUDED.state, updated_at = now()`,
		uuid.New(), tenantID, classID, m.UserID, m.Role, m.State)
	return db.MapError(err, "roster member")
}

func (r *RosterRepo) SetState(ctx context.Context, tenantID, classID, userID uuid.UUID, state string, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE school_roster_members
		SET state = $4, updated_at = $5
		WHERE tenant_id = $1 AND class_id = $2 AND user_id = $3`, tenantID, classID, userID, state, at)
	if err != nil {
		return db.MapError(err, "roster state")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "roster member not found")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Attendance
// ---------------------------------------------------------------------------

// AttendanceRepo persists explicit attendance entries.
type AttendanceRepo struct{ exec db.Executor }

func (r *AttendanceRepo) List(ctx context.Context, tenantID, classID uuid.UUID, from, to time.Time) ([]schoolDomain.AttendanceRecord, error) {
	rows, err := r.exec.Query(ctx, `SELECT a.id, a.class_id, a.term_id, a.learner_user_id,
		  COALESCE(NULLIF(u.display_name, ''), u.email::text, ''),
		  a.session_date, a.state, a.source, a.minutes, a.correction_reason
		FROM school_attendance a
		LEFT JOIN users u ON u.id = a.learner_user_id
		WHERE a.tenant_id = $1 AND a.class_id = $2
		  AND a.session_date >= $3::date AND a.session_date <= $4::date
		ORDER BY a.session_date, 6`, tenantID, classID, from, to)
	if err != nil {
		return nil, db.MapError(err, "attendance not found")
	}
	defer rows.Close()
	out := make([]schoolDomain.AttendanceRecord, 0)
	for rows.Next() {
		var a schoolDomain.AttendanceRecord
		if err := rows.Scan(&a.ID, &a.ClassID, &a.TermID, &a.LearnerUserID, &a.LearnerName,
			&a.SessionDate, &a.State, &a.Source, &a.Minutes, &a.CorrectionReason); err != nil {
			return nil, db.MapError(err, "attendance row")
		}
		out = append(out, a)
	}
	return out, db.MapError(rows.Err(), "attendance")
}

func (r *AttendanceRepo) Insert(ctx context.Context, tenantID uuid.UUID, a *schoolDomain.AttendanceRecord, actorID uuid.UUID, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `INSERT INTO school_attendance
		(id, tenant_id, class_id, term_id, learner_user_id, session_date, state, source, minutes, correction_reason, recorded_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $12)
		ON CONFLICT (tenant_id, class_id, learner_user_id, session_date) DO NOTHING`,
		a.ID, tenantID, a.ClassID, a.TermID, a.LearnerUserID, a.SessionDate, a.State, a.Source,
		a.Minutes, a.CorrectionReason, actorID, at)
	if err != nil {
		return db.MapError(err, "attendance")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeConflict, "attendance already exists for this learner and date")
	}
	return nil
}

func (r *AttendanceRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*schoolDomain.AttendanceRecord, error) {
	var a schoolDomain.AttendanceRecord
	err := r.exec.QueryRow(ctx, `SELECT a.id, a.class_id, a.term_id, a.learner_user_id,
		  COALESCE(NULLIF(u.display_name, ''), u.email::text, ''),
		  a.session_date, a.state, a.source, a.minutes, a.correction_reason
		FROM school_attendance a
		LEFT JOIN users u ON u.id = a.learner_user_id
		WHERE a.tenant_id = $1 AND a.id = $2`, tenantID, id).
		Scan(&a.ID, &a.ClassID, &a.TermID, &a.LearnerUserID, &a.LearnerName,
			&a.SessionDate, &a.State, &a.Source, &a.Minutes, &a.CorrectionReason)
	if err != nil {
		return nil, db.MapError(err, "attendance not found")
	}
	return &a, nil
}

// Correct updates the current entry and appends the previous snapshot to the
// append-only ledger. Both statements share the caller's transaction, so a
// failed revision insert rolls the update back.
func (r *AttendanceRepo) Correct(
	ctx context.Context, tenantID uuid.UUID, a *schoolDomain.AttendanceRecord,
	rev *schoolDomain.AttendanceRevision, at time.Time,
) error {
	tag, err := r.exec.Exec(ctx, `UPDATE school_attendance
		SET state = $3, source = $4, minutes = $5, correction_reason = $6, updated_at = $7
		WHERE tenant_id = $1 AND id = $2`,
		tenantID, a.ID, a.State, a.Source, a.Minutes, a.CorrectionReason, at)
	if err != nil {
		return db.MapError(err, "failed to correct attendance")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "attendance not found")
	}
	_, err = r.exec.Exec(ctx, `INSERT INTO school_attendance_revisions
		(id, tenant_id, attendance_id, class_id, learner_user_id, session_date,
		 previous_state, previous_minutes, previous_source, previous_reason,
		 state, minutes, source, reason, actor_user_id, occurred_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)`,
		rev.ID, tenantID, rev.AttendanceID, rev.ClassID, rev.LearnerUserID, rev.SessionDate,
		rev.PreviousState, rev.PreviousMinutes, rev.PreviousSource, rev.PreviousReason,
		rev.State, rev.Minutes, rev.Source, rev.Reason, rev.ActorUserID, rev.OccurredAt)
	if err != nil {
		return db.MapError(err, "failed to record the attendance revision")
	}
	return nil
}

func (r *AttendanceRepo) Revisions(
	ctx context.Context, tenantID, attendanceID uuid.UUID,
) ([]schoolDomain.AttendanceRevision, error) {
	rows, err := r.exec.Query(ctx, `SELECT rev.id, rev.attendance_id, rev.class_id, rev.learner_user_id,
		  rev.session_date, rev.previous_state, rev.previous_minutes, rev.previous_source,
		  rev.previous_reason, rev.state, rev.minutes, rev.source, rev.reason,
		  rev.actor_user_id, COALESCE(NULLIF(u.display_name, ''), u.email::text, ''), rev.occurred_at
		FROM school_attendance_revisions rev
		LEFT JOIN users u ON u.id = rev.actor_user_id
		WHERE rev.tenant_id = $1 AND rev.attendance_id = $2
		ORDER BY rev.occurred_at, rev.id`, tenantID, attendanceID)
	if err != nil {
		return nil, db.MapError(err, "attendance revisions not found")
	}
	defer rows.Close()
	out := make([]schoolDomain.AttendanceRevision, 0)
	for rows.Next() {
		var rev schoolDomain.AttendanceRevision
		if err := rows.Scan(&rev.ID, &rev.AttendanceID, &rev.ClassID, &rev.LearnerUserID,
			&rev.SessionDate, &rev.PreviousState, &rev.PreviousMinutes, &rev.PreviousSource,
			&rev.PreviousReason, &rev.State, &rev.Minutes, &rev.Source, &rev.Reason,
			&rev.ActorUserID, &rev.ActorName, &rev.OccurredAt); err != nil {
			return nil, db.MapError(err, "attendance revision row")
		}
		out = append(out, rev)
	}
	return out, db.MapError(rows.Err(), "attendance revisions")
}

func (r *AttendanceRepo) Summary(ctx context.Context, tenantID, termID, learnerID uuid.UUID) (schoolDomain.AttendanceSummary, error) {
	var s schoolDomain.AttendanceSummary
	err := r.exec.QueryRow(ctx, `SELECT
		  count(*) FILTER (WHERE state = 'present'),
		  count(*) FILTER (WHERE state = 'absent'),
		  count(*) FILTER (WHERE state = 'late'),
		  count(*) FILTER (WHERE state = 'excused'),
		  count(*)
		FROM school_attendance
		WHERE tenant_id = $1 AND term_id = $2 AND learner_user_id = $3`,
		tenantID, termID, learnerID).Scan(&s.Present, &s.Absent, &s.Late, &s.Excused, &s.Total)
	if err != nil {
		return schoolDomain.AttendanceSummary{}, db.MapError(err, "attendance summary")
	}
	return s, nil
}

// ---------------------------------------------------------------------------
// Report cards
// ---------------------------------------------------------------------------

// ReportRepo persists server-computed report cards and frozen snapshots.
type ReportRepo struct{ exec db.Executor }

func (r *ReportRepo) Get(ctx context.Context, tenantID, termID, learnerID uuid.UUID) (*schoolDomain.ReportCard, error) {
	row := r.exec.QueryRow(ctx, `SELECT id, term_id, learner_user_id, state, snapshot, revision,
		  computed_at, published_at
		FROM school_report_cards
		WHERE tenant_id = $1 AND term_id = $2 AND learner_user_id = $3`, tenantID, termID, learnerID)
	var (
		id, term, learner uuid.UUID
		state             string
		raw               []byte
		revision          int
		computedAt        time.Time
		publishedAt       *time.Time
	)
	if err := row.Scan(&id, &term, &learner, &state, &raw, &revision, &computedAt, &publishedAt); err != nil {
		return nil, db.MapError(err, "report card not found")
	}
	var card schoolDomain.ReportCard
	if err := json.Unmarshal(raw, &card); err != nil {
		return nil, apperror.New(apperror.CodeInternal, "stored report card snapshot is invalid")
	}
	card.ID = id
	card.TermID = term
	card.LearnerID = learner
	card.State = state
	card.Revision = revision
	card.ComputedAt = computedAt
	card.PublishedAt = publishedAt
	return &card, nil
}

func (r *ReportRepo) ListByTerm(ctx context.Context, tenantID, termID uuid.UUID) ([]schoolDomain.ReportCard, error) {
	rows, err := r.exec.Query(ctx, `SELECT id, term_id, learner_user_id, state, snapshot, revision,
		  computed_at, published_at
		FROM school_report_cards
		WHERE tenant_id = $1 AND term_id = $2
		ORDER BY learner_user_id`, tenantID, termID)
	if err != nil {
		return nil, db.MapError(err, "report cards not found")
	}
	defer rows.Close()
	out := make([]schoolDomain.ReportCard, 0)
	for rows.Next() {
		var (
			id, term, learner uuid.UUID
			state             string
			raw               []byte
			revision          int
			computedAt        time.Time
			publishedAt       *time.Time
		)
		if err := rows.Scan(&id, &term, &learner, &state, &raw, &revision, &computedAt, &publishedAt); err != nil {
			return nil, db.MapError(err, "report card row")
		}
		var card schoolDomain.ReportCard
		if err := json.Unmarshal(raw, &card); err != nil {
			return nil, apperror.New(apperror.CodeInternal, "stored report card snapshot is invalid")
		}
		card.ID = id
		card.TermID = term
		card.LearnerID = learner
		card.State = state
		card.Revision = revision
		card.ComputedAt = computedAt
		card.PublishedAt = publishedAt
		out = append(out, card)
	}
	return out, db.MapError(rows.Err(), "report cards")
}

func (r *ReportRepo) Publish(ctx context.Context, tenantID uuid.UUID, card *schoolDomain.ReportCard, snapshot []byte, actorID uuid.UUID, at time.Time) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO school_report_cards
		(id, tenant_id, term_id, learner_user_id, state, snapshot, revision, computed_at, published_at, published_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $11)
		ON CONFLICT (tenant_id, term_id, learner_user_id)
		DO UPDATE SET state = EXCLUDED.state, snapshot = EXCLUDED.snapshot,
		  revision = school_report_cards.revision + 1, computed_at = EXCLUDED.computed_at,
		  published_at = EXCLUDED.published_at, published_by = EXCLUDED.published_by,
		  updated_at = EXCLUDED.updated_at`,
		uuid.New(), tenantID, card.TermID, card.LearnerID, card.State, snapshot, card.Revision, at, at, actorID, at)
	return db.MapError(err, "report card publish")
}

// ---------------------------------------------------------------------------
// Released results
// ---------------------------------------------------------------------------

// ResultRepo reads released results through the security-invoker projection.
type ResultRepo struct{ exec db.Executor }

func (r *ResultRepo) Scores(ctx context.Context, tenantID, learnerID uuid.UUID) (map[uuid.UUID]int, error) {
	rows, err := r.exec.Query(ctx, `SELECT DISTINCT ON (course_id) course_id, score_percent
		FROM academic_released_results
		WHERE tenant_id = $1 AND learner_user_id = $2 AND course_id IS NOT NULL
		ORDER BY course_id, released_at DESC NULLS LAST`, tenantID, learnerID)
	if err != nil {
		return nil, db.MapError(err, "released results not found")
	}
	defer rows.Close()
	out := make(map[uuid.UUID]int)
	for rows.Next() {
		var course uuid.UUID
		var score int
		if err := rows.Scan(&course, &score); err != nil {
			return nil, db.MapError(err, "released result row")
		}
		out[course] = score
	}
	return out, db.MapError(rows.Err(), "released results")
}

// ---------------------------------------------------------------------------
// Promotions
// ---------------------------------------------------------------------------

// PromotionRepo records promotion history.
type PromotionRepo struct{ exec db.Executor }

func (r *PromotionRepo) Insert(ctx context.Context, tenantID, fromTermID, toTermID, learnerID uuid.UUID, fromClassID, toClassID *uuid.UUID, state, reason string, actorID uuid.UUID, at time.Time) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO school_promotions
		(id, tenant_id, from_term_id, to_term_id, learner_user_id, from_class_id, to_class_id, state, reason, actor_user_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (tenant_id, from_term_id, learner_user_id)
		DO UPDATE SET to_term_id = EXCLUDED.to_term_id, to_class_id = EXCLUDED.to_class_id,
		  state = EXCLUDED.state, reason = EXCLUDED.reason, actor_user_id = EXCLUDED.actor_user_id`,
		uuid.New(), tenantID, fromTermID, toTermID, learnerID, fromClassID, toClassID, state, reason, actorID, at)
	return db.MapError(err, "promotion")
}

func (r *PromotionRepo) List(ctx context.Context, tenantID, fromTermID uuid.UUID) ([]schoolApp.Promotion, error) {
	rows, err := r.exec.Query(ctx, `SELECT learner_user_id, state, from_class_id, to_class_id, reason
		FROM school_promotions
		WHERE tenant_id = $1 AND from_term_id = $2
		ORDER BY learner_user_id`, tenantID, fromTermID)
	if err != nil {
		return nil, db.MapError(err, "promotions not found")
	}
	defer rows.Close()
	out := make([]schoolApp.Promotion, 0)
	for rows.Next() {
		var p schoolApp.Promotion
		if err := rows.Scan(&p.LearnerID, &p.State, &p.FromClassID, &p.ToClassID, &p.Reason); err != nil {
			return nil, db.MapError(err, "promotion row")
		}
		out = append(out, p)
	}
	return out, db.MapError(rows.Err(), "promotions")
}
