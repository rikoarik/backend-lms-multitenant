// Package postgres provides pgx implementations for the learning module. Every
// write runs inside the caller's tenant-scoped transaction so RLS applies.
package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	learningApp "github.com/dexotic/dexotic-lms/backend/internal/learning/application"
	learningDomain "github.com/dexotic/dexotic-lms/backend/internal/learning/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// Factory binds repositories to a scoped executor.
type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (f *Factory) For(exec db.Executor) learningApp.Repos { return &repos{exec: exec} }

type repos struct{ exec db.Executor }

func (r *repos) Courses() learningApp.CourseRepo         { return &CourseRepo{exec: r.exec} }
func (r *repos) Versions() learningApp.VersionRepo       { return &VersionRepo{exec: r.exec} }
func (r *repos) Offerings() learningApp.OfferingRepo     { return &OfferingRepo{exec: r.exec} }
func (r *repos) Enrollments() learningApp.EnrollmentRepo { return &EnrollmentRepo{exec: r.exec} }
func (r *repos) Progress() learningApp.ProgressRepo      { return &ProgressRepo{exec: r.exec} }

func nullUUID(id *uuid.UUID) any {
	if id == nil || *id == uuid.Nil {
		return nil
	}
	return *id
}

func nullStr(s *string) any {
	if s == nil || *s == "" {
		return nil
	}
	return *s
}

func ptrUUID(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	v := id
	return &v
}

// ---------------------------------------------------------------------------
// Courses
// ---------------------------------------------------------------------------

type CourseRepo struct{ exec db.Executor }

const courseSelect = `
SELECT id, tenant_id, branch_id, title, objective, locale, visibility, prerequisite,
       completion_rule, status, owner_user_id, current_version_id, draft_revision,
       created_at, updated_at, published_at, archived_at
FROM courses`

func scanCourse(row interface{ Scan(dest ...any) error }) (*learningDomain.Course, error) {
	var c learningDomain.Course
	if err := row.Scan(
		&c.ID, &c.TenantID, &c.BranchID, &c.Title, &c.Objective, &c.Locale, &c.Visibility,
		&c.Prerequisite, &c.CompletionRule, &c.Status, &c.OwnerUserID, &c.CurrentVersionID,
		&c.DraftRevision, &c.CreatedAt, &c.UpdatedAt, &c.PublishedAt, &c.ArchivedAt,
	); err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *CourseRepo) Create(ctx context.Context, c *learningDomain.Course) error {
	_, err := r.exec.Exec(ctx, `
INSERT INTO courses (id, tenant_id, branch_id, title, objective, locale, visibility,
  prerequisite, completion_rule, status, owner_user_id, current_version_id, draft_revision,
  created_at, updated_at, published_at, archived_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`,
		c.ID, c.TenantID, nullUUID(c.BranchID), c.Title, c.Objective, c.Locale, c.Visibility,
		c.Prerequisite, c.CompletionRule, c.Status, nullUUID(c.OwnerUserID), nullUUID(c.CurrentVersionID),
		c.DraftRevision, c.CreatedAt, c.UpdatedAt, c.PublishedAt, c.ArchivedAt)
	return db.MapError(err, "course not found")
}

func (r *CourseRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*learningDomain.Course, error) {
	return r.get(ctx, tenantID, id, false)
}

func (r *CourseRepo) GetForUpdate(ctx context.Context, tenantID, id uuid.UUID) (*learningDomain.Course, error) {
	return r.get(ctx, tenantID, id, true)
}

func (r *CourseRepo) get(ctx context.Context, tenantID, id uuid.UUID, lock bool) (*learningDomain.Course, error) {
	query := courseSelect + ` WHERE tenant_id = $1 AND id = $2`
	if lock {
		query += ` FOR UPDATE`
	}
	c, err := scanCourse(r.exec.QueryRow(ctx, query, tenantID, id))
	if err != nil {
		return nil, db.MapError(err, "course not found")
	}
	if err := r.loadDraft(ctx, c); err != nil {
		return nil, err
	}
	if c.CurrentVersionID != nil {
		var number int
		err := r.exec.QueryRow(ctx, `
SELECT version FROM course_versions WHERE tenant_id = $1 AND id = $2`,
			c.TenantID, *c.CurrentVersionID).Scan(&number)
		if err != nil {
			return nil, db.MapError(err, "course version not found")
		}
		c.CurrentVersion = number
	}
	return c, nil
}

func (r *CourseRepo) loadDraft(ctx context.Context, c *learningDomain.Course) error {
	rows, err := r.exec.Query(ctx, `
SELECT id, tenant_id, course_id, position, title
FROM course_sections WHERE tenant_id = $1 AND course_id = $2 ORDER BY position`, c.TenantID, c.ID)
	if err != nil {
		return db.MapError(err, "course sections not found")
	}
	defer rows.Close()
	sectionIndex := map[uuid.UUID]int{}
	for rows.Next() {
		var s learningDomain.Section
		if err := rows.Scan(&s.ID, &s.TenantID, &s.CourseID, &s.Position, &s.Title); err != nil {
			return err
		}
		sectionIndex[s.ID] = len(c.Sections)
		c.Sections = append(c.Sections, s)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()

	lessonRows, err := r.exec.Query(ctx, `
SELECT id, tenant_id, course_id, section_id, position, title, kind, required, duration_seconds, note
FROM course_lessons WHERE tenant_id = $1 AND course_id = $2 ORDER BY section_id, position`, c.TenantID, c.ID)
	if err != nil {
		return db.MapError(err, "course lessons not found")
	}
	defer lessonRows.Close()
	lessonIndex := map[uuid.UUID]struct{ section, lesson int }{}
	for lessonRows.Next() {
		var l learningDomain.Lesson
		if err := lessonRows.Scan(&l.ID, &l.TenantID, &l.CourseID, &l.SectionID, &l.Position,
			&l.Title, &l.Kind, &l.Required, &l.DurationSeconds, &l.Note); err != nil {
			return err
		}
		si, ok := sectionIndex[l.SectionID]
		if !ok {
			continue
		}
		l.Blocks = []learningDomain.Block{}
		lessonIndex[l.ID] = struct{ section, lesson int }{si, len(c.Sections[si].Lessons)}
		c.Sections[si].Lessons = append(c.Sections[si].Lessons, l)
	}
	if err := lessonRows.Err(); err != nil {
		return err
	}
	lessonRows.Close()

	blockRows, err := r.exec.Query(ctx, `
SELECT id, tenant_id, course_id, lesson_id, position, kind, title, body, alt, captions,
       media_asset_id, embed_url, required, note
FROM lesson_blocks WHERE tenant_id = $1 AND course_id = $2 ORDER BY lesson_id, position`, c.TenantID, c.ID)
	if err != nil {
		return db.MapError(err, "lesson blocks not found")
	}
	defer blockRows.Close()
	for blockRows.Next() {
		var b learningDomain.Block
		if err := blockRows.Scan(&b.ID, &b.TenantID, &b.CourseID, &b.LessonID, &b.Position,
			&b.Kind, &b.Title, &b.Body, &b.Alt, &b.Captions, &b.MediaAssetID, &b.EmbedURL,
			&b.Required, &b.Note); err != nil {
			return err
		}
		idx, ok := lessonIndex[b.LessonID]
		if !ok {
			continue
		}
		c.Sections[idx.section].Lessons[idx.lesson].Blocks = append(
			c.Sections[idx.section].Lessons[idx.lesson].Blocks, b)
	}
	return blockRows.Err()
}

func (r *CourseRepo) List(ctx context.Context, tenantID uuid.UUID, branchID *uuid.UUID) ([]learningDomain.Course, error) {
	query := courseSelect + ` WHERE tenant_id = $1`
	args := []any{tenantID}
	if branchID != nil {
		query += ` AND (branch_id = $2 OR branch_id IS NULL)`
		args = append(args, *branchID)
	}
	query += ` ORDER BY updated_at DESC`
	rows, err := r.exec.Query(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err, "courses not found")
	}
	defer rows.Close()
	var out []learningDomain.Course
	for rows.Next() {
		c, err := scanCourse(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}
	// One aggregate query keeps list reads constant regardless of course count.
	ids := make([]uuid.UUID, 0, len(out))
	for _, c := range out {
		ids = append(ids, c.ID)
	}
	countRows, err := r.exec.Query(ctx, `
SELECT course_id,
       count(*) FILTER (WHERE kind = 'section') AS sections,
       count(*) FILTER (WHERE kind = 'lesson') AS lessons
FROM (
  SELECT course_id, 'section'::text AS kind FROM course_sections WHERE tenant_id = $1 AND course_id = ANY($2)
  UNION ALL
  SELECT course_id, 'lesson'::text AS kind FROM course_lessons WHERE tenant_id = $1 AND course_id = ANY($2)
) counts GROUP BY course_id`, tenantID, ids)
	if err != nil {
		return nil, db.MapError(err, "course counts unavailable")
	}
	defer countRows.Close()
	counts := map[uuid.UUID][2]int{}
	for countRows.Next() {
		var id uuid.UUID
		var sections, lessons int
		if err := countRows.Scan(&id, &sections, &lessons); err != nil {
			return nil, err
		}
		counts[id] = [2]int{sections, lessons}
	}
	for i := range out {
		if v, ok := counts[out[i].ID]; ok {
			out[i].SectionCount, out[i].LessonCount = v[0], v[1]
		}
	}
	if err := countRows.Err(); err != nil {
		return nil, err
	}
	// Resolve the published version number for the list read model in one
	// query; the draft revision is a separate counter and never substitutes.
	versionIDs := make([]uuid.UUID, 0, len(out))
	for i := range out {
		if out[i].CurrentVersionID != nil {
			versionIDs = append(versionIDs, *out[i].CurrentVersionID)
		}
	}
	if len(versionIDs) == 0 {
		return out, nil
	}
	versionRows, err := r.exec.Query(ctx, `
SELECT id, version FROM course_versions WHERE tenant_id = $1 AND id = ANY($2)`, tenantID, versionIDs)
	if err != nil {
		return nil, db.MapError(err, "course versions unavailable")
	}
	defer versionRows.Close()
	versions := map[uuid.UUID]int{}
	for versionRows.Next() {
		var id uuid.UUID
		var number int
		if err := versionRows.Scan(&id, &number); err != nil {
			return nil, err
		}
		versions[id] = number
	}
	if err := versionRows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		if out[i].CurrentVersionID != nil {
			out[i].CurrentVersion = versions[*out[i].CurrentVersionID]
		}
	}
	return out, nil
}

func (r *CourseRepo) Update(ctx context.Context, c *learningDomain.Course) error {
	tag, err := r.exec.Exec(ctx, `
UPDATE courses SET title=$3, objective=$4, locale=$5, visibility=$6, prerequisite=$7,
  completion_rule=$8, status=$9, owner_user_id=$10, current_version_id=$11,
  draft_revision=$12, updated_at=$13, published_at=$14, archived_at=$15
WHERE tenant_id=$1 AND id=$2`,
		c.TenantID, c.ID, c.Title, c.Objective, c.Locale, c.Visibility, c.Prerequisite,
		c.CompletionRule, c.Status, nullUUID(c.OwnerUserID), nullUUID(c.CurrentVersionID),
		c.DraftRevision, c.UpdatedAt, c.PublishedAt, c.ArchivedAt)
	if err != nil {
		return db.MapError(err, "course not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "course not found")
	}
	return nil
}

func (r *CourseRepo) UpdateMetadata(ctx context.Context, tenantID, courseID uuid.UUID, title, objective string, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE courses SET title=$3, objective=$4, draft_revision=draft_revision+1, updated_at=$5
WHERE tenant_id=$1 AND id=$2 AND status <> 'archived'`, tenantID, courseID, title, objective, at)
	if err != nil {
		return db.MapError(err, "course metadata not saved")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeConflict, "course is unavailable or archived")
	}
	return nil
}

func (r *CourseRepo) ReplaceDraft(ctx context.Context, tenantID, courseID uuid.UUID, sections []learningDomain.Section) error {
	if _, err := r.exec.Exec(ctx, `DELETE FROM course_sections WHERE tenant_id=$1 AND course_id=$2`, tenantID, courseID); err != nil {
		return db.MapError(err, "course draft not found")
	}
	for si := range sections {
		s := &sections[si]
		if _, err := r.exec.Exec(ctx, `
INSERT INTO course_sections (id, tenant_id, course_id, position, title, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,now(),now())`, s.ID, tenantID, courseID, si, s.Title); err != nil {
			return db.MapError(err, "course section not saved")
		}
		for li := range s.Lessons {
			l := &s.Lessons[li]
			if _, err := r.exec.Exec(ctx, `
INSERT INTO course_lessons (id, tenant_id, course_id, section_id, position, title, kind,
  required, duration_seconds, note, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,now(),now())`,
				l.ID, tenantID, courseID, s.ID, li, l.Title, l.Kind, l.Required,
				l.DurationSeconds, l.Note); err != nil {
				return db.MapError(err, "course lesson not saved")
			}
			for bi := range l.Blocks {
				b := &l.Blocks[bi]
				if _, err := r.exec.Exec(ctx, `
INSERT INTO lesson_blocks (id, tenant_id, course_id, lesson_id, position, kind, title, body,
  alt, captions, media_asset_id, embed_url, required, note, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,now(),now())`,
					b.ID, tenantID, courseID, l.ID, bi, b.Kind, b.Title, b.Body, b.Alt,
					b.Captions, nullUUID(b.MediaAssetID), b.EmbedURL, b.Required, b.Note); err != nil {
					return db.MapError(err, "lesson block not saved")
				}
			}
		}
	}
	return nil
}

func (r *CourseRepo) SetCurrentVersion(ctx context.Context, tenantID, courseID, versionID uuid.UUID, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `
UPDATE courses SET current_version_id=$3, status='published', published_at=COALESCE(published_at,$4),
  archived_at=NULL, updated_at=$4, draft_revision=draft_revision+1
WHERE tenant_id=$1 AND id=$2`, tenantID, courseID, versionID, at)
	if err != nil {
		return db.MapError(err, "course not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "course not found")
	}
	return nil
}

func (r *CourseRepo) Archive(ctx context.Context, tenantID, courseID uuid.UUID, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `
UPDATE courses SET status='archived', archived_at=$3, updated_at=$3
WHERE tenant_id=$1 AND id=$2 AND status <> 'archived'`, tenantID, courseID, at)
	if err != nil {
		return db.MapError(err, "course not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeConflict, "the course is already archived or missing")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Versions
// ---------------------------------------------------------------------------

type VersionRepo struct{ exec db.Executor }

const versionSelect = `
SELECT id, tenant_id, course_id, version, status, author_user_id, change_summary, content,
       published_at, created_at
FROM course_versions`

func scanVersion(row interface{ Scan(dest ...any) error }) (*learningDomain.Version, error) {
	var v learningDomain.Version
	var summaryRaw, contentRaw []byte
	if err := row.Scan(&v.ID, &v.TenantID, &v.CourseID, &v.Version, &v.Status,
		&v.AuthorUserID, &summaryRaw, &contentRaw, &v.PublishedAt, &v.CreatedAt); err != nil {
		return nil, err
	}
	if len(summaryRaw) > 0 {
		if err := json.Unmarshal(summaryRaw, &v.ChangeSummary); err != nil {
			return nil, err
		}
	}
	if len(contentRaw) > 0 {
		if err := json.Unmarshal(contentRaw, &v.Content); err != nil {
			return nil, err
		}
	}
	return &v, nil
}

func (r *VersionRepo) Create(ctx context.Context, v *learningDomain.Version) error {
	summary, err := json.Marshal(v.ChangeSummary)
	if err != nil {
		return apperror.New(apperror.CodeInternal, "could not encode change summary")
	}
	content, err := json.Marshal(v.Content)
	if err != nil {
		return apperror.New(apperror.CodeInternal, "could not encode version content")
	}
	_, err = r.exec.Exec(ctx, `
INSERT INTO course_versions (id, tenant_id, course_id, version, status, author_user_id,
  change_summary, content, published_at, created_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		v.ID, v.TenantID, v.CourseID, v.Version, v.Status, nullUUID(v.AuthorUserID),
		summary, content, v.PublishedAt, v.CreatedAt)
	return db.MapError(err, "course version not found")
}

func (r *VersionRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*learningDomain.Version, error) {
	row := r.exec.QueryRow(ctx, versionSelect+` WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	v, err := scanVersion(row)
	if err != nil {
		return nil, db.MapError(err, "course version not found")
	}
	return v, nil
}

func (r *VersionRepo) ListForCourse(ctx context.Context, tenantID, courseID uuid.UUID) ([]learningDomain.Version, error) {
	rows, err := r.exec.Query(ctx, versionSelect+` WHERE tenant_id=$1 AND course_id=$2 ORDER BY version DESC`, tenantID, courseID)
	if err != nil {
		return nil, db.MapError(err, "course versions not found")
	}
	defer rows.Close()
	var out []learningDomain.Version
	for rows.Next() {
		v, err := scanVersion(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *v)
	}
	return out, rows.Err()
}

func (r *VersionRepo) MaxVersion(ctx context.Context, tenantID, courseID uuid.UUID) (int, error) {
	var max int
	err := r.exec.QueryRow(ctx, `
SELECT COALESCE(max(version), 0) FROM course_versions WHERE tenant_id=$1 AND course_id=$2`,
		tenantID, courseID).Scan(&max)
	if err != nil && err != pgx.ErrNoRows {
		return 0, db.MapError(err, "course version not found")
	}
	return max, nil
}

func (r *VersionRepo) SupersedeOthers(ctx context.Context, tenantID, courseID, keepID uuid.UUID) error {
	_, err := r.exec.Exec(ctx, `
UPDATE course_versions SET status='superseded'
WHERE tenant_id=$1 AND course_id=$2 AND id<>$3 AND status='published'`,
		tenantID, courseID, keepID)
	return db.MapError(err, "course version not found")
}

// ---------------------------------------------------------------------------
// Offerings
// ---------------------------------------------------------------------------

type OfferingRepo struct{ exec db.Executor }

const offeringSelect = `
SELECT id, tenant_id, course_id, course_version_id, branch_id, mode, cohort, start_at, end_at, timezone,
       capacity, enrollment_policy, access, access_duration, status, created_at, updated_at
FROM course_offerings`

func scanOffering(row interface{ Scan(dest ...any) error }) (*learningDomain.Offering, error) {
	var o learningDomain.Offering
	if err := row.Scan(&o.ID, &o.TenantID, &o.CourseID, &o.CourseVersionID, &o.BranchID, &o.Mode, &o.Cohort,
		&o.StartAt, &o.EndAt, &o.Timezone, &o.Capacity, &o.EnrollmentPolicy, &o.Access,
		&o.AccessDuration, &o.Status, &o.CreatedAt, &o.UpdatedAt); err != nil {
		return nil, err
	}
	return &o, nil
}

func (r *OfferingRepo) Create(ctx context.Context, o *learningDomain.Offering) error {
	_, err := r.exec.Exec(ctx, `
INSERT INTO course_offerings (id, tenant_id, course_id, course_version_id, branch_id, mode, cohort, start_at,
  end_at, timezone, capacity, enrollment_policy, access, access_duration, status,
  created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`,
		o.ID, o.TenantID, o.CourseID, nullUUID(o.CourseVersionID), nullUUID(o.BranchID), o.Mode, nullStr(o.Cohort),
		o.StartAt, o.EndAt, o.Timezone, o.Capacity, o.EnrollmentPolicy, o.Access,
		o.AccessDuration, o.Status, o.CreatedAt, o.UpdatedAt)
	return db.MapError(err, "offering not found")
}

func (r *OfferingRepo) Update(ctx context.Context, o *learningDomain.Offering) error {
	tag, err := r.exec.Exec(ctx, `
UPDATE course_offerings SET mode=$3, cohort=$4, start_at=$5, end_at=$6, timezone=$7,
  capacity=$8, enrollment_policy=$9, access=$10, access_duration=$11, status=$12, updated_at=$13
WHERE tenant_id=$1 AND id=$2`,
		o.TenantID, o.ID, o.Mode, nullStr(o.Cohort), o.StartAt, o.EndAt, o.Timezone,
		o.Capacity, o.EnrollmentPolicy, o.Access, o.AccessDuration, o.Status, o.UpdatedAt)
	if err != nil {
		return db.MapError(err, "offering not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "offering not found")
	}
	return nil
}

func (r *OfferingRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*learningDomain.Offering, error) {
	row := r.exec.QueryRow(ctx, offeringSelect+` WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	o, err := scanOffering(row)
	if err != nil {
		return nil, db.MapError(err, "offering not found")
	}
	return o, nil
}

func (r *OfferingRepo) GetForUpdate(ctx context.Context, tenantID, id uuid.UUID) (*learningDomain.Offering, error) {
	row := r.exec.QueryRow(ctx, offeringSelect+` WHERE tenant_id=$1 AND id=$2 FOR UPDATE`, tenantID, id)
	o, err := scanOffering(row)
	if err != nil {
		return nil, db.MapError(err, "offering not found")
	}
	return o, nil
}

func (r *OfferingRepo) List(ctx context.Context, tenantID uuid.UUID, courseID *uuid.UUID) ([]learningDomain.Offering, error) {
	query := offeringSelect + ` WHERE tenant_id=$1`
	args := []any{tenantID}
	if courseID != nil {
		query += ` AND course_id=$2`
		args = append(args, *courseID)
	}
	query += ` ORDER BY start_at NULLS FIRST, created_at DESC`
	rows, err := r.exec.Query(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err, "offerings not found")
	}
	defer rows.Close()
	var out []learningDomain.Offering
	for rows.Next() {
		o, err := scanOffering(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *o)
	}
	return out, rows.Err()
}

func (r *OfferingRepo) ListForLearner(ctx context.Context, tenantID, learnerUserID uuid.UUID) ([]learningDomain.Offering, error) {
	rows, err := r.exec.Query(ctx, offeringSelect+`
WHERE tenant_id=$1 AND id IN (
  SELECT offering_id FROM course_enrollments
  WHERE tenant_id=$1 AND learner_user_id=$2 AND state IN ('enrolled','waitlisted','invited')
) ORDER BY start_at NULLS FIRST, created_at DESC`, tenantID, learnerUserID)
	if err != nil {
		return nil, db.MapError(err, "offerings not found")
	}
	defer rows.Close()
	var out []learningDomain.Offering
	for rows.Next() {
		o, err := scanOffering(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *o)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// Enrollments
// ---------------------------------------------------------------------------

type EnrollmentRepo struct{ exec db.Executor }

const enrollmentSelect = `
SELECT id, tenant_id, offering_id, learner_user_id, learner_email, state,
       waitlist_position, note, invited_at, enrolled_at, ended_at, created_at, updated_at
FROM course_enrollments`

func scanEnrollment(row interface{ Scan(dest ...any) error }) (*learningDomain.Enrollment, error) {
	var e learningDomain.Enrollment
	if err := row.Scan(&e.ID, &e.TenantID, &e.OfferingID, &e.LearnerUserID, &e.LearnerEmail,
		&e.State, &e.WaitlistPosition, &e.Note, &e.InvitedAt, &e.EnrolledAt, &e.EndedAt,
		&e.CreatedAt, &e.UpdatedAt); err != nil {
		return nil, err
	}
	return &e, nil
}

func (r *EnrollmentRepo) Create(ctx context.Context, e *learningDomain.Enrollment) error {
	_, err := r.exec.Exec(ctx, `
INSERT INTO course_enrollments (id, tenant_id, offering_id, learner_user_id, learner_email,
  state, waitlist_position, note, invited_at, enrolled_at, ended_at, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		e.ID, e.TenantID, e.OfferingID, nullUUID(e.LearnerUserID), e.LearnerEmail, e.State,
		e.WaitlistPosition, e.Note, e.InvitedAt, e.EnrolledAt, e.EndedAt, e.CreatedAt, e.UpdatedAt)
	return db.MapError(err, "enrollment not found")
}

func (r *EnrollmentRepo) Update(ctx context.Context, e *learningDomain.Enrollment) error {
	tag, err := r.exec.Exec(ctx, `
UPDATE course_enrollments SET learner_user_id=$3, state=$4, waitlist_position=$5, note=$6,
  enrolled_at=$7, ended_at=$8, updated_at=$9
WHERE tenant_id=$1 AND id=$2`,
		e.TenantID, e.ID, nullUUID(e.LearnerUserID), e.State, e.WaitlistPosition, e.Note,
		e.EnrolledAt, e.EndedAt, e.UpdatedAt)
	if err != nil {
		return db.MapError(err, "enrollment not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "enrollment not found")
	}
	return nil
}

func (r *EnrollmentRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*learningDomain.Enrollment, error) {
	row := r.exec.QueryRow(ctx, enrollmentSelect+` WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	e, err := scanEnrollment(row)
	if err != nil {
		return nil, db.MapError(err, "enrollment not found")
	}
	return e, nil
}

func (r *EnrollmentRepo) GetByOfferingEmail(ctx context.Context, tenantID, offeringID uuid.UUID, email string) (*learningDomain.Enrollment, error) {
	row := r.exec.QueryRow(ctx, enrollmentSelect+` WHERE tenant_id=$1 AND offering_id=$2 AND learner_email=$3`, tenantID, offeringID, email)
	e, err := scanEnrollment(row)
	if err != nil {
		return nil, db.MapError(err, "enrollment not found")
	}
	return e, nil
}

func (r *EnrollmentRepo) GetByOfferingLearner(ctx context.Context, tenantID, offeringID, learnerUserID uuid.UUID) (*learningDomain.Enrollment, error) {
	row := r.exec.QueryRow(ctx, enrollmentSelect+` WHERE tenant_id=$1 AND offering_id=$2 AND learner_user_id=$3`, tenantID, offeringID, learnerUserID)
	e, err := scanEnrollment(row)
	if err != nil {
		return nil, db.MapError(err, "enrollment not found")
	}
	return e, nil
}

func (r *EnrollmentRepo) ListForOffering(ctx context.Context, tenantID, offeringID uuid.UUID) ([]learningDomain.Enrollment, error) {
	rows, err := r.exec.Query(ctx, enrollmentSelect+`
WHERE tenant_id=$1 AND offering_id=$2 ORDER BY created_at`, tenantID, offeringID)
	if err != nil {
		return nil, db.MapError(err, "enrollments not found")
	}
	defer rows.Close()
	var out []learningDomain.Enrollment
	for rows.Next() {
		e, err := scanEnrollment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *e)
	}
	return out, rows.Err()
}

func (r *EnrollmentRepo) ListForLearner(ctx context.Context, tenantID, learnerUserID uuid.UUID) ([]learningDomain.Enrollment, error) {
	rows, err := r.exec.Query(ctx, enrollmentSelect+`
WHERE tenant_id=$1 AND learner_user_id=$2 ORDER BY updated_at DESC`, tenantID, learnerUserID)
	if err != nil {
		return nil, db.MapError(err, "enrollments not found")
	}
	defer rows.Close()
	var out []learningDomain.Enrollment
	for rows.Next() {
		e, err := scanEnrollment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *e)
	}
	return out, rows.Err()
}

func (r *EnrollmentRepo) CountByState(ctx context.Context, tenantID, offeringID uuid.UUID, state learningDomain.EnrollmentState) (int, error) {
	var n int
	err := r.exec.QueryRow(ctx, `
SELECT count(*) FROM course_enrollments WHERE tenant_id=$1 AND offering_id=$2 AND state=$3`,
		tenantID, offeringID, state).Scan(&n)
	if err != nil {
		return 0, db.MapError(err, "enrollments not found")
	}
	return n, nil
}

func (r *EnrollmentRepo) MaxWaitlistPosition(ctx context.Context, tenantID, offeringID uuid.UUID) (int, error) {
	var max int
	err := r.exec.QueryRow(ctx, `
SELECT COALESCE(max(waitlist_position), 0) FROM course_enrollments
WHERE tenant_id=$1 AND offering_id=$2`, tenantID, offeringID).Scan(&max)
	if err != nil {
		return 0, db.MapError(err, "enrollments not found")
	}
	return max, nil
}

// ---------------------------------------------------------------------------
// Progress
// ---------------------------------------------------------------------------

type ProgressRepo struct{ exec db.Executor }

func (r *ProgressRepo) Upsert(ctx context.Context, p *learningDomain.ProgressRecord) error {
	_, err := r.exec.Exec(ctx, `
INSERT INTO lesson_progress (id, tenant_id, enrollment_id, lesson_id, state, seconds,
  bookmarked, last_viewed_at, completed_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
ON CONFLICT (enrollment_id, lesson_id) DO UPDATE SET
  state=CASE WHEN lesson_progress.state = 'completed' THEN lesson_progress.state ELSE EXCLUDED.state END,
  seconds=GREATEST(lesson_progress.seconds, EXCLUDED.seconds),
  bookmarked=EXCLUDED.bookmarked, last_viewed_at=GREATEST(lesson_progress.last_viewed_at, EXCLUDED.last_viewed_at),
  completed_at=COALESCE(lesson_progress.completed_at, EXCLUDED.completed_at),
  updated_at=GREATEST(lesson_progress.updated_at, EXCLUDED.updated_at)`,
		p.ID, p.TenantID, p.EnrollmentID, p.LessonID, p.State, p.Seconds, p.Bookmarked,
		p.LastViewedAt, p.CompletedAt, p.UpdatedAt)
	return db.MapError(err, "progress not found")
}

func (r *ProgressRepo) Get(ctx context.Context, tenantID, enrollmentID, lessonID uuid.UUID) (*learningDomain.ProgressRecord, error) {
	var p learningDomain.ProgressRecord
	err := r.exec.QueryRow(ctx, `
SELECT id, tenant_id, enrollment_id, lesson_id, state, seconds, bookmarked,
       last_viewed_at, completed_at, updated_at
FROM lesson_progress WHERE tenant_id=$1 AND enrollment_id=$2 AND lesson_id=$3`,
		tenantID, enrollmentID, lessonID).Scan(&p.ID, &p.TenantID, &p.EnrollmentID, &p.LessonID,
		&p.State, &p.Seconds, &p.Bookmarked, &p.LastViewedAt, &p.CompletedAt, &p.UpdatedAt)
	if err != nil {
		return nil, db.MapError(err, "progress not found")
	}
	return &p, nil
}

func (r *ProgressRepo) ListForEnrollment(ctx context.Context, tenantID, enrollmentID uuid.UUID) ([]learningDomain.ProgressRecord, error) {
	rows, err := r.exec.Query(ctx, `
SELECT id, tenant_id, enrollment_id, lesson_id, state, seconds, bookmarked,
       last_viewed_at, completed_at, updated_at
FROM lesson_progress WHERE tenant_id=$1 AND enrollment_id=$2 ORDER BY last_viewed_at DESC`,
		tenantID, enrollmentID)
	if err != nil {
		return nil, db.MapError(err, "progress not found")
	}
	defer rows.Close()
	var out []learningDomain.ProgressRecord
	for rows.Next() {
		var p learningDomain.ProgressRecord
		if err := rows.Scan(&p.ID, &p.TenantID, &p.EnrollmentID, &p.LessonID, &p.State,
			&p.Seconds, &p.Bookmarked, &p.LastViewedAt, &p.CompletedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
