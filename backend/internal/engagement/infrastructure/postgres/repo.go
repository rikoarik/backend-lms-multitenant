// Package postgres provides pgx implementations for the engagement module.
// Every write runs inside the caller's tenant-scoped transaction so RLS applies.
// Calendar and report reads go through security-invoker projections; they never
// write into another module's tables.
package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	engagementApp "github.com/dexotic/dexotic-lms/backend/internal/engagement/application"
	engagementDomain "github.com/dexotic/dexotic-lms/backend/internal/engagement/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// Factory binds repositories to a scoped executor.
type Factory struct{}

// NewFactory builds the postgres repository factory.
func NewFactory() *Factory { return &Factory{} }

// For returns repositories bound to exec.
func (f *Factory) For(exec db.Executor) engagementApp.Repos { return &repos{exec: exec} }

type repos struct{ exec db.Executor }

func (r *repos) Calendar() engagementApp.CalendarRepo { return &CalendarRepo{exec: r.exec} }
func (r *repos) Announcements() engagementApp.AnnouncementRepo {
	return &AnnouncementRepo{exec: r.exec}
}
func (r *repos) Notifications() engagementApp.NotificationRepo {
	return &NotificationRepo{exec: r.exec}
}
func (r *repos) Certificates() engagementApp.CertificateRepo { return &CertificateRepo{exec: r.exec} }
func (r *repos) Reports() engagementApp.ReportRepo           { return &ReportRepo{exec: r.exec} }
func (r *repos) Members() engagementApp.MemberRepo           { return &MemberRepo{exec: r.exec} }

// ---------------------------------------------------------------------------
// Calendar
// ---------------------------------------------------------------------------

// CalendarRepo reads the derived schedule projection.
type CalendarRepo struct{ exec db.Executor }

// Events returns schedule rows in the window, optionally branch-scoped.
func (r *CalendarRepo) Events(ctx context.Context, tenantID uuid.UUID, branchID *uuid.UUID, from, to time.Time) ([]engagementApp.CalendarEvent, error) {
	query := `SELECT id, title, event_type, starts_at, ends_at, timezone, status,
	                 COALESCE(course_title, ''), COALESCE(note, '')
	          FROM engagement_calendar_events
	          WHERE tenant_id = $1 AND starts_at >= $2 AND starts_at <= $3`
	args := []any{tenantID, from, to}
	if branchID != nil {
		query += ` AND branch_id = $4`
		args = append(args, *branchID)
	}
	query += ` ORDER BY starts_at ASC, title ASC`
	rows, err := r.exec.Query(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err, "calendar not found")
	}
	defer rows.Close()
	out := make([]engagementApp.CalendarEvent, 0)
	for rows.Next() {
		var event engagementApp.CalendarEvent
		if err := rows.Scan(&event.ID, &event.Title, &event.Type, &event.StartsAt, &event.EndsAt,
			&event.Timezone, &event.Status, &event.CourseTitle, &event.Note); err != nil {
			return nil, db.MapError(err, "calendar row")
		}
		out = append(out, event)
	}
	return out, db.MapError(rows.Err(), "calendar")
}

// ---------------------------------------------------------------------------
// Announcements
// ---------------------------------------------------------------------------

// AnnouncementRepo persists drafts and delivery recipients.
type AnnouncementRepo struct{ exec db.Executor }

const announcementCols = `id, tenant_id, subject, body, audience, status, scheduled_at, published_at, created_by, created_at, updated_at`

func scanAnnouncement(row pgx.Row) (*engagementDomain.Announcement, error) {
	var a engagementDomain.Announcement
	if err := row.Scan(&a.ID, &a.TenantID, &a.Subject, &a.Body, &a.Audience, &a.Status, &a.ScheduledAt,
		&a.PublishedAt, &a.CreatedBy, &a.CreatedAt, &a.UpdatedAt); err != nil {
		return nil, err
	}
	return &a, nil
}

// CreateDraft inserts a draft announcement.
func (r *AnnouncementRepo) CreateDraft(ctx context.Context, a *engagementDomain.Announcement) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO announcements (tenant_id, id, subject, body, audience, status, scheduled_at, published_at, created_by, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		a.TenantID, a.ID, a.Subject, a.Body, a.Audience, a.Status, a.ScheduledAt, a.PublishedAt, a.CreatedBy, a.CreatedAt, a.UpdatedAt)
	return db.MapError(err, "announcement not found")
}

// LatestDraft returns the most recent draft, if any.
func (r *AnnouncementRepo) LatestDraft(ctx context.Context, tenantID uuid.UUID) (*engagementDomain.Announcement, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+announcementCols+` FROM announcements WHERE tenant_id=$1 AND status='draft' ORDER BY created_at DESC LIMIT 1`, tenantID)
	a, err := scanAnnouncement(row)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, db.MapError(err, "announcement not found")
	}
	return a, nil
}

// Get returns one announcement in the tenant.
func (r *AnnouncementRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*engagementDomain.Announcement, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+announcementCols+` FROM announcements WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	a, err := scanAnnouncement(row)
	if err != nil {
		return nil, db.MapError(err, "announcement not found")
	}
	return a, nil
}

// MarkPublished marks a draft published exactly once.
func (r *AnnouncementRepo) MarkPublished(ctx context.Context, tenantID, id uuid.UUID, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE announcements SET status='published', published_at=$3, updated_at=$3
		WHERE tenant_id=$1 AND id=$2 AND status='draft'`, tenantID, id, at)
	if err != nil {
		return db.MapError(err, "announcement not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeConflict, "announcement was already published")
	}
	return nil
}

// InsertRecipients records the resolved fan-out set, deduplicated by primary key.
func (r *AnnouncementRepo) InsertRecipients(ctx context.Context, tenantID, announcementID uuid.UUID, userIDs []uuid.UUID) error {
	for _, userID := range userIDs {
		if _, err := r.exec.Exec(ctx, `INSERT INTO announcement_recipients (tenant_id, announcement_id, user_id)
			VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`, tenantID, announcementID, userID); err != nil {
			return db.MapError(err, "announcement recipient")
		}
	}
	return nil
}

// ---------------------------------------------------------------------------
// Notifications
// ---------------------------------------------------------------------------

// NotificationRepo persists in-app messages and preferences.
type NotificationRepo struct{ exec db.Executor }

// Deliver inserts one notification unless the dedup key already exists.
func (r *NotificationRepo) Deliver(ctx context.Context, n *engagementDomain.Notification) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO notifications (id, tenant_id, user_id, category, title, body, href, dedup_key, read_at, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (tenant_id, user_id, dedup_key) DO NOTHING`,
		n.ID, n.TenantID, n.UserID, n.Category, n.Title, n.Body, n.Href, n.DedupKey, n.ReadAt, n.CreatedAt)
	return db.MapError(err, "notification not found")
}

// ListForUser returns the newest messages for one recipient.
func (r *NotificationRepo) ListForUser(ctx context.Context, tenantID, userID uuid.UUID) ([]engagementDomain.Notification, error) {
	rows, err := r.exec.Query(ctx, `SELECT id, tenant_id, user_id, category, title, body, href, dedup_key, read_at, created_at
		FROM notifications WHERE tenant_id=$1 AND user_id=$2 ORDER BY created_at DESC LIMIT 100`, tenantID, userID)
	if err != nil {
		return nil, db.MapError(err, "notifications not found")
	}
	defer rows.Close()
	out := make([]engagementDomain.Notification, 0)
	for rows.Next() {
		var n engagementDomain.Notification
		if err := rows.Scan(&n.ID, &n.TenantID, &n.UserID, &n.Category, &n.Title, &n.Body,
			&n.Href, &n.DedupKey, &n.ReadAt, &n.CreatedAt); err != nil {
			return nil, db.MapError(err, "notification row")
		}
		out = append(out, n)
	}
	return out, db.MapError(rows.Err(), "notifications")
}

// MarkRead marks only the caller's own row; it reports whether a row matched.
func (r *NotificationRepo) MarkRead(ctx context.Context, tenantID, userID, id uuid.UUID, at time.Time) (bool, error) {
	tag, err := r.exec.Exec(ctx, `UPDATE notifications SET read_at=COALESCE(read_at,$4)
		WHERE tenant_id=$1 AND user_id=$2 AND id=$3`, tenantID, userID, id, at)
	if err != nil {
		return false, db.MapError(err, "notification not found")
	}
	return tag.RowsAffected() > 0, nil
}

// Preferences returns stored channel choices for one user.
func (r *NotificationRepo) Preferences(ctx context.Context, tenantID, userID uuid.UUID) ([]engagementDomain.NotificationPreference, error) {
	rows, err := r.exec.Query(ctx, `SELECT tenant_id, user_id, category, in_app, email, updated_at
		FROM notification_preferences WHERE tenant_id=$1 AND user_id=$2`, tenantID, userID)
	if err != nil {
		return nil, db.MapError(err, "preferences not found")
	}
	defer rows.Close()
	out := make([]engagementDomain.NotificationPreference, 0)
	for rows.Next() {
		var p engagementDomain.NotificationPreference
		if err := rows.Scan(&p.TenantID, &p.UserID, &p.Category, &p.InApp, &p.Email, &p.UpdatedAt); err != nil {
			return nil, db.MapError(err, "preference row")
		}
		out = append(out, p)
	}
	return out, db.MapError(rows.Err(), "preferences")
}

// UpsertPreference stores the caller's channel choice.
func (r *NotificationRepo) UpsertPreference(ctx context.Context, p *engagementDomain.NotificationPreference) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO notification_preferences (tenant_id, user_id, category, in_app, email, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (tenant_id, user_id, category)
		DO UPDATE SET in_app=EXCLUDED.in_app, email=EXCLUDED.email, updated_at=EXCLUDED.updated_at`,
		p.TenantID, p.UserID, p.Category, p.InApp, p.Email, p.UpdatedAt)
	return db.MapError(err, "preference not found")
}

// ---------------------------------------------------------------------------
// Certificates
// ---------------------------------------------------------------------------

// CertificateRepo persists credentials and reads the eligibility projection.
type CertificateRepo struct{ exec db.Executor }

const templateCols = `id, name, issuer, criteria, validity_months, status, created_at`

func scanTemplate(rows pgx.Rows) (*engagementDomain.CertificateTemplate, error) {
	var t engagementDomain.CertificateTemplate
	var criteria []byte
	if err := rows.Scan(&t.ID, &t.Name, &t.Issuer, &criteria, &t.ValidityMonths, &t.Status, &t.CreatedAt); err != nil {
		return nil, err
	}
	if len(criteria) > 0 {
		_ = json.Unmarshal(criteria, &t.Criteria)
	}
	if t.Criteria == nil {
		t.Criteria = []string{}
	}
	return &t, nil
}

// Templates returns every template, oldest first.
func (r *CertificateRepo) Templates(ctx context.Context, tenantID uuid.UUID) ([]engagementDomain.CertificateTemplate, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+templateCols+` FROM certificate_templates WHERE tenant_id=$1 ORDER BY created_at ASC`, tenantID)
	if err != nil {
		return nil, db.MapError(err, "templates not found")
	}
	defer rows.Close()
	out := make([]engagementDomain.CertificateTemplate, 0)
	for rows.Next() {
		t, err := scanTemplate(rows)
		if err != nil {
			return nil, db.MapError(err, "template row")
		}
		out = append(out, *t)
	}
	return out, db.MapError(rows.Err(), "templates")
}

// InsertTemplate persists a tenant certificate authority record.
func (r *CertificateRepo) InsertTemplate(ctx context.Context, tenantID uuid.UUID, t *engagementDomain.CertificateTemplate) error {
	criteria, err := json.Marshal(t.Criteria)
	if err != nil {
		return db.MapError(err, "template criteria")
	}
	if t.Criteria == nil {
		criteria = []byte("[]")
	}
	_, err = r.exec.Exec(ctx, `INSERT INTO certificate_templates
		(id, tenant_id, name, issuer, criteria, validity_months, status, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$8)`,
		t.ID, tenantID, t.Name, t.Issuer, criteria, t.ValidityMonths, t.Status, t.CreatedAt)
	return db.MapError(err, "failed to save certificate template")
}

// ActiveTemplate returns the oldest active template, or nil when none exists.
func (r *CertificateRepo) ActiveTemplate(ctx context.Context, tenantID uuid.UUID) (*engagementDomain.CertificateTemplate, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+templateCols+` FROM certificate_templates WHERE tenant_id=$1 AND status='active' ORDER BY created_at ASC LIMIT 1`, tenantID)
	if err != nil {
		return nil, db.MapError(err, "template not found")
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, db.MapError(rows.Err(), "template not found")
	}
	t, err := scanTemplate(rows)
	if err != nil {
		return nil, db.MapError(err, "template row")
	}
	return t, nil
}

const candidateCols = `enrollment_id, offering_id, course_id, course_title, learner_user_id, learner_name,
	COALESCE(branch_name, ''), required_lessons, completed_lessons, completion_percent, completed_at`

func scanCandidate(rows pgx.Rows) (engagementDomain.CertificateCandidate, error) {
	var c engagementDomain.CertificateCandidate
	err := rows.Scan(&c.EnrollmentID, &c.OfferingID, &c.CourseID, &c.CourseTitle, &c.LearnerUserID,
		&c.LearnerName, &c.BranchName, &c.RequiredLessons, &c.CompletedLessons, &c.CompletionPercent, &c.CompletedAt)
	return c, err
}

func (r *CertificateRepo) listCandidates(ctx context.Context, query string, args ...any) ([]engagementDomain.CertificateCandidate, error) {
	rows, err := r.exec.Query(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err, "certificate candidates not found")
	}
	defer rows.Close()
	out := make([]engagementDomain.CertificateCandidate, 0)
	for rows.Next() {
		c, err := scanCandidate(rows)
		if err != nil {
			return nil, db.MapError(err, "candidate row")
		}
		out = append(out, c)
	}
	return out, db.MapError(rows.Err(), "certificate candidates")
}

// Candidates lists active enrolments, optionally branch-scoped.
func (r *CertificateRepo) Candidates(ctx context.Context, tenantID uuid.UUID, branchID *uuid.UUID) ([]engagementDomain.CertificateCandidate, error) {
	query := `SELECT ` + candidateCols + ` FROM engagement_certificate_candidates WHERE tenant_id=$1`
	args := []any{tenantID}
	if branchID != nil {
		query += ` AND branch_id=$2`
		args = append(args, *branchID)
	}
	query += ` ORDER BY learner_name ASC, course_title ASC`
	return r.listCandidates(ctx, query, args...)
}

// CandidatesForLearner lists one learner's active enrolments.
func (r *CertificateRepo) CandidatesForLearner(ctx context.Context, tenantID, learnerID uuid.UUID) ([]engagementDomain.CertificateCandidate, error) {
	return r.listCandidates(ctx, `SELECT `+candidateCols+` FROM engagement_certificate_candidates
		WHERE tenant_id=$1 AND learner_user_id=$2 ORDER BY course_title ASC`, tenantID, learnerID)
}

// CandidateByEnrollment resolves the row a certificate register id points to.
func (r *CertificateRepo) CandidateByEnrollment(ctx context.Context, tenantID, enrollmentID uuid.UUID) (*engagementDomain.CertificateCandidate, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+candidateCols+` FROM engagement_certificate_candidates
		WHERE tenant_id=$1 AND enrollment_id=$2`, tenantID, enrollmentID)
	if err != nil {
		return nil, db.MapError(err, "certificate candidate not found")
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, nil
	}
	c, err := scanCandidate(rows)
	if err != nil {
		return nil, db.MapError(err, "candidate row")
	}
	return &c, nil
}

const certificateCols = `id, tenant_id, template_id, learner_user_id, offering_id, course_id, course_title, learner_name,
	issuer, state, verification_token, completion_percent, issued_at, expires_at, revoked_at, revoked_reason`

func scanCertificate(rows pgx.Rows) (engagementDomain.Certificate, error) {
	var c engagementDomain.Certificate
	err := rows.Scan(&c.ID, &c.TenantID, &c.TemplateID, &c.LearnerUserID, &c.OfferingID, &c.CourseID, &c.CourseTitle,
		&c.LearnerName, &c.Issuer, &c.State, &c.VerificationToken, &c.CompletionPercent,
		&c.IssuedAt, &c.ExpiresAt, &c.RevokedAt, &c.RevokedReason)
	return c, err
}

func (r *CertificateRepo) listCertificates(ctx context.Context, query string, args ...any) ([]engagementDomain.Certificate, error) {
	rows, err := r.exec.Query(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err, "certificates not found")
	}
	defer rows.Close()
	out := make([]engagementDomain.Certificate, 0)
	for rows.Next() {
		c, err := scanCertificate(rows)
		if err != nil {
			return nil, db.MapError(err, "certificate row")
		}
		out = append(out, c)
	}
	return out, db.MapError(rows.Err(), "certificates")
}

// Certificates lists every credential in the tenant.
func (r *CertificateRepo) Certificates(ctx context.Context, tenantID uuid.UUID) ([]engagementDomain.Certificate, error) {
	return r.listCertificates(ctx, `SELECT `+certificateCols+` FROM certificates WHERE tenant_id=$1 ORDER BY issued_at DESC`, tenantID)
}

// CertificateForCandidate finds a credential by offering and learner.
func (r *CertificateRepo) CertificateForCandidate(ctx context.Context, tenantID uuid.UUID, offeringID, learnerID uuid.UUID) (*engagementDomain.Certificate, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+certificateCols+` FROM certificates
		WHERE tenant_id=$1 AND offering_id=$2 AND learner_user_id=$3 LIMIT 1`, tenantID, offeringID, learnerID)
	if err != nil {
		return nil, db.MapError(err, "certificate not found")
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, nil
	}
	c, err := scanCertificate(rows)
	if err != nil {
		return nil, db.MapError(err, "certificate row")
	}
	return &c, nil
}

// Get returns one credential by id.
func (r *CertificateRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*engagementDomain.Certificate, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+certificateCols+` FROM certificates WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	if err != nil {
		return nil, db.MapError(err, "certificate not found")
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, nil
	}
	c, err := scanCertificate(rows)
	if err != nil {
		return nil, db.MapError(err, "certificate row")
	}
	return &c, nil
}

// Insert persists an issued credential.
func (r *CertificateRepo) Insert(ctx context.Context, c *engagementDomain.Certificate) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO certificates
		(id, tenant_id, template_id, learner_user_id, offering_id, course_id, course_title, learner_name,
		 issuer, state, verification_token, completion_percent, issued_at, expires_at, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$13,$13)`,
		c.ID, c.TenantID, c.TemplateID, c.LearnerUserID, c.OfferingID, c.CourseID, c.CourseTitle,
		c.LearnerName, c.Issuer, c.State, c.VerificationToken, c.CompletionPercent, c.IssuedAt, c.ExpiresAt)
	return db.MapError(err, "certificate not found")
}

// Revoke keeps the row and records the reason.
func (r *CertificateRepo) Revoke(ctx context.Context, tenantID, id uuid.UUID, at time.Time, reason string) error {
	tag, err := r.exec.Exec(ctx, `UPDATE certificates SET state='revoked', revoked_at=$3, revoked_reason=$4, updated_at=$3
		WHERE tenant_id=$1 AND id=$2 AND state='issued'`, tenantID, id, at, reason)
	if err != nil {
		return db.MapError(err, "certificate not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeConflict, "certificate is not issued")
	}
	return nil
}

// ForLearner lists the caller's own credentials.
func (r *CertificateRepo) ForLearner(ctx context.Context, tenantID, learnerID uuid.UUID) ([]engagementDomain.Certificate, error) {
	return r.listCertificates(ctx, `SELECT `+certificateCols+` FROM certificates
		WHERE tenant_id=$1 AND learner_user_id=$2 ORDER BY issued_at DESC`, tenantID, learnerID)
}

// Verify calls the SECURITY DEFINER public projection by exact token.
func (r *CertificateRepo) Verify(ctx context.Context, token string) (*engagementDomain.CertificatePublic, error) {
	var out engagementDomain.CertificatePublic
	var issuedAt, expiresAt *time.Time
	err := r.exec.QueryRow(ctx, `SELECT state, holder_name, course_title, issuer, issued_at, expires_at
		FROM certificate_verify($1)`, token).Scan(&out.State, &out.HolderName, &out.CourseTitle, &out.Issuer, &issuedAt, &expiresAt)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, db.MapError(err, "certificate not found")
	}
	out.IssuedAt = issuedAt
	out.ExpiresAt = expiresAt
	out.Found = true
	return &out, nil
}

// ---------------------------------------------------------------------------
// Reports
// ---------------------------------------------------------------------------

// ReportRepo reads scoped measurements and persists export jobs.
type ReportRepo struct{ exec db.Executor }

// Completion returns the percentage of active enrolments that completed every
// required lesson, plus the sample size.
func (r *ReportRepo) Completion(ctx context.Context, tenantID uuid.UUID, branchID *uuid.UUID) (float64, int, error) {
	query := `SELECT COALESCE(avg(CASE WHEN completed THEN 100.0 ELSE 0.0 END), 0)::float8, count(*)
	          FROM report_completion_projection WHERE tenant_id=$1`
	args := []any{tenantID}
	if branchID != nil {
		query += ` AND branch_id=$2`
		args = append(args, *branchID)
	}
	var value float64
	var sample int
	if err := r.exec.QueryRow(ctx, query, args...).Scan(&value, &sample); err != nil {
		return 0, 0, db.MapError(err, "report completion")
	}
	return value, sample, nil
}

// ScoreMean returns the mean released score and its sample size.
func (r *ReportRepo) ScoreMean(ctx context.Context, tenantID uuid.UUID, branchID *uuid.UUID) (float64, int, error) {
	query := `SELECT COALESCE(avg(score), 0)::float8, count(*)
	          FROM report_score_projection WHERE tenant_id=$1`
	args := []any{tenantID}
	if branchID != nil {
		query += ` AND branch_id=$2`
		args = append(args, *branchID)
	}
	var value float64
	var sample int
	if err := r.exec.QueryRow(ctx, query, args...).Scan(&value, &sample); err != nil {
		return 0, 0, db.MapError(err, "report scores")
	}
	return value, sample, nil
}

const exportCols = `x.id, x.tenant_id, x.definition_id, x.definition_label, x.format, x.state, x.row_count,
	x.requested_by, COALESCE(u.display_name, u.email::text, ''), x.requested_at, x.completed_at, x.expires_at, x.error`

func scanExport(rows pgx.Rows) (engagementDomain.ReportExport, error) {
	var e engagementDomain.ReportExport
	var requestedBy *uuid.UUID
	err := rows.Scan(&e.ID, &e.TenantID, &e.DefinitionID, &e.DefinitionLabel, &e.Format, &e.State, &e.RowCount,
		&requestedBy, &e.RequestedBy, &e.RequestedAt, &e.CompletedAt, &e.ExpiresAt, &e.Error)
	if requestedBy != nil {
		e.RequestedByID = requestedBy
	}
	return e, err
}

// Exports lists scoped jobs newest first.
func (r *ReportRepo) Exports(ctx context.Context, tenantID uuid.UUID) ([]engagementDomain.ReportExport, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+exportCols+`
		FROM report_exports x
		LEFT JOIN users u ON u.id = x.requested_by
		WHERE x.tenant_id=$1 ORDER BY x.requested_at DESC`, tenantID)
	if err != nil {
		return nil, db.MapError(err, "export jobs not found")
	}
	defer rows.Close()
	out := make([]engagementDomain.ReportExport, 0)
	for rows.Next() {
		e, err := scanExport(rows)
		if err != nil {
			return nil, db.MapError(err, "export row")
		}
		out = append(out, e)
	}
	return out, db.MapError(rows.Err(), "export jobs")
}

func (r *ReportRepo) LockExportRequest(ctx context.Context, tenantID uuid.UUID, definitionID, format string) error {
	_, err := r.exec.Exec(ctx, `SELECT pg_catalog.pg_advisory_xact_lock(
		pg_catalog.hashtextextended('engagement:report-export:' || $1::uuid::text || ':' || $2::text || ':' || $3::text, 0))`,
		tenantID, definitionID, format)
	return db.MapError(err, "lock report export request")
}

// FindActiveExport runs after the transaction lock in a separate read-committed statement.
func (r *ReportRepo) FindActiveExport(ctx context.Context, tenantID uuid.UUID, definitionID, format string) (*engagementDomain.ReportExport, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+exportCols+`
		FROM report_exports x
		LEFT JOIN users u ON u.id = x.requested_by
		WHERE x.tenant_id=$1 AND x.definition_id=$2 AND x.format=$3 AND x.state IN ('queued','running')
		ORDER BY x.requested_at DESC LIMIT 1`, tenantID, definitionID, format)
	if err != nil {
		return nil, db.MapError(err, "export not found")
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, nil
	}
	e, err := scanExport(rows)
	if err != nil {
		return nil, db.MapError(err, "export row")
	}
	return &e, nil
}

// InsertExport queues a job.
func (r *ReportRepo) InsertExport(ctx context.Context, e *engagementDomain.ReportExport) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO report_exports
		(id, tenant_id, definition_id, definition_label, format, state, row_count, error, requested_by, requested_at, completed_at, expires_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		e.ID, e.TenantID, e.DefinitionID, e.DefinitionLabel, e.Format, e.State, e.RowCount, e.Error,
		e.RequestedByID, e.RequestedAt, e.CompletedAt, e.ExpiresAt)
	return db.MapError(err, "export not found")
}

// ---------------------------------------------------------------------------
// Members
// ---------------------------------------------------------------------------

// MemberRepo resolves tenant-wide announcement audiences.
type MemberRepo struct{ exec db.Executor }

const activeInstructorRoles = `('owner','admin','branch_admin','instructor','evaluator')`

// AudienceCounts counts active memberships per audience.
func (r *MemberRepo) AudienceCounts(ctx context.Context, tenantID uuid.UUID) (map[string]int, error) {
	var all, learners, instructors int
	err := r.exec.QueryRow(ctx, `SELECT
		count(*) FILTER (WHERE status='active'),
		count(*) FILTER (WHERE status='active' AND role='learner'),
		count(*) FILTER (WHERE status='active' AND role IN `+activeInstructorRoles+`)
		FROM memberships WHERE tenant_id=$1`, tenantID).Scan(&all, &learners, &instructors)
	if err != nil {
		return nil, db.MapError(err, "audience counts")
	}
	return map[string]int{
		engagementDomain.AudienceAllMembers:  all,
		engagementDomain.AudienceLearners:    learners,
		engagementDomain.AudienceInstructors: instructors,
	}, nil
}

// AudienceUserIDs resolves the recipient set for an audience.
func (r *MemberRepo) AudienceUserIDs(ctx context.Context, tenantID uuid.UUID, audience string) ([]uuid.UUID, error) {
	query := `SELECT user_id FROM memberships WHERE tenant_id=$1 AND status='active'`
	switch audience {
	case engagementDomain.AudienceLearners:
		query += ` AND role='learner'`
	case engagementDomain.AudienceInstructors:
		query += ` AND role IN ` + activeInstructorRoles
	case engagementDomain.AudienceAllMembers:
	default:
		return nil, apperror.New(apperror.CodeValidation, "unknown audience")
	}
	rows, err := r.exec.Query(ctx, query, tenantID)
	if err != nil {
		return nil, db.MapError(err, "audience not found")
	}
	defer rows.Close()
	out := make([]uuid.UUID, 0)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, db.MapError(err, "audience row")
		}
		out = append(out, id)
	}
	return out, db.MapError(rows.Err(), "audience")
}
