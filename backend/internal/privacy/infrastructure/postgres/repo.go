// Package postgres provides pgx implementations for the privacy module.
// Every tenant write runs inside the caller's tenant-scoped transaction so
// RLS applies. Security incidents run inside a platform-scoped transaction.
// The module never writes another module's tables; exports and anonymization
// cross the boundary only through the ExportJobSink and Anonymizer ports.
package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	privacyApp "github.com/dexotic/dexotic-lms/backend/internal/privacy/application"
	privacyDomain "github.com/dexotic/dexotic-lms/backend/internal/privacy/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// Factory binds repositories to a scoped executor.
type Factory struct{}

// NewFactory builds the postgres repository factory.
func NewFactory() *Factory { return &Factory{} }

// For returns repositories bound to exec.
func (f *Factory) For(exec db.Executor) privacyApp.Repos { return &repos{exec: exec} }

type repos struct{ exec db.Executor }

func (r *repos) Requests() privacyApp.RequestRepo    { return &RequestRepo{exec: r.exec} }
func (r *repos) Holds() privacyApp.HoldRepo          { return &HoldRepo{exec: r.exec} }
func (r *repos) Tickets() privacyApp.TicketRepo      { return &TicketRepo{exec: r.exec} }
func (r *repos) Abuse() privacyApp.AbuseRepo         { return &AbuseRepo{exec: r.exec} }
func (r *repos) Incidents() privacyApp.IncidentRepo  { return &IncidentRepo{exec: r.exec} }
func (r *repos) Retention() privacyApp.RetentionRepo { return &RetentionRepo{exec: r.exec} }
func (r *repos) Audit() privacyApp.AuditRepo         { return &AuditRepo{exec: r.exec} }

// ---------------------------------------------------------------------------
// Privacy requests
// ---------------------------------------------------------------------------

// RequestRepo persists data-subject requests.
type RequestRepo struct{ exec db.Executor }

const requestCols = `id, tenant_id, subject_user_id, kind, state, idempotency_key, requested_by,
	verified_at, verified_by, executed_at, export_job_ref, note, created_at, updated_at`

func scanRequest(row pgx.Row) (*privacyDomain.PrivacyRequest, error) {
	var r privacyDomain.PrivacyRequest
	if err := row.Scan(&r.ID, &r.TenantID, &r.SubjectUserID, &r.Kind, &r.State, &r.IdempotencyKey,
		&r.RequestedBy, &r.VerifiedAt, &r.VerifiedBy, &r.ExecutedAt, &r.ExportJobRef, &r.Note,
		&r.CreatedAt, &r.UpdatedAt); err != nil {
		return nil, err
	}
	return &r, nil
}

// Create inserts one request.
func (r *RequestRepo) Create(ctx context.Context, req *privacyDomain.PrivacyRequest) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO privacy_requests (`+requestCols+`)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`,
		req.ID, req.TenantID, req.SubjectUserID, req.Kind, req.State, req.IdempotencyKey,
		req.RequestedBy, req.VerifiedAt, req.VerifiedBy, req.ExecutedAt, req.ExportJobRef,
		req.Note, req.CreatedAt, req.UpdatedAt)
	return db.MapError(err, "privacy request not found")
}

// Get returns one request in the tenant.
func (r *RequestRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*privacyDomain.PrivacyRequest, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+requestCols+` FROM privacy_requests WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	req, err := scanRequest(row)
	if err != nil {
		return nil, db.MapError(err, "privacy request not found")
	}
	return req, nil
}

// FindByIdempotency returns the stored row for a repeated key, if any.
func (r *RequestRepo) FindByIdempotency(ctx context.Context, tenantID uuid.UUID, key string) (*privacyDomain.PrivacyRequest, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+requestCols+` FROM privacy_requests WHERE tenant_id=$1 AND idempotency_key=$2`, tenantID, key)
	req, err := scanRequest(row)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, db.MapError(err, "privacy request not found")
	}
	return req, nil
}

// List returns requests newest first, optionally filtered by state and by the
// caller's own rows (filed or subject).
func (r *RequestRepo) List(ctx context.Context, tenantID uuid.UUID, state string, mine *uuid.UUID, limit int) ([]privacyDomain.PrivacyRequest, error) {
	query := `SELECT ` + requestCols + ` FROM privacy_requests WHERE tenant_id=$1`
	args := []any{tenantID}
	if state != "" {
		query += ` AND state=$2`
		args = append(args, state)
	}
	if mine != nil {
		query += ` AND (requested_by=$` + itoa(len(args)+1) + ` OR subject_user_id=$` + itoa(len(args)+1) + `)`
		args = append(args, *mine)
	}
	query += ` ORDER BY created_at DESC`
	if limit > 0 {
		query += ` LIMIT $` + itoa(len(args)+1)
		args = append(args, limit)
	}
	rows, err := r.exec.Query(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err, "privacy requests not found")
	}
	defer rows.Close()
	out := make([]privacyDomain.PrivacyRequest, 0)
	for rows.Next() {
		req, err := scanRequest(rows)
		if err != nil {
			return nil, db.MapError(err, "privacy request row")
		}
		out = append(out, *req)
	}
	return out, db.MapError(rows.Err(), "privacy requests")
}

// SetState moves a request when the previous state still matches.
func (r *RequestRepo) SetState(ctx context.Context, tenantID, id uuid.UUID, from, to string, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE privacy_requests SET state=$4, updated_at=$5
		WHERE tenant_id=$1 AND id=$2 AND state=$3`, tenantID, id, from, to, at)
	if err != nil {
		return db.MapError(err, "privacy request not found")
	}
	if tag.RowsAffected() == 0 {
		return db.MapError(pgx.ErrNoRows, "privacy request not found")
	}
	return nil
}

// MarkVerified records the reviewer decision timestamp.
func (r *RequestRepo) MarkVerified(ctx context.Context, tenantID, id, by uuid.UUID, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE privacy_requests SET verified_at=$3, verified_by=$4, updated_at=$3
		WHERE tenant_id=$1 AND id=$2 AND verified_at IS NULL`, tenantID, id, at, by)
	if err != nil {
		return db.MapError(err, "privacy request not found")
	}
	if tag.RowsAffected() == 0 {
		// Already verified: keep the original timestamp; not a conflict.
		return nil
	}
	return nil
}

// MarkExecuted records the job reference or in-place completion timestamp.
func (r *RequestRepo) MarkExecuted(ctx context.Context, tenantID, id uuid.UUID, jobRef string, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE privacy_requests SET executed_at=$3, export_job_ref=$4, updated_at=$3
		WHERE tenant_id=$1 AND id=$2 AND executed_at IS NULL`, tenantID, id, at, jobRef)
	if err != nil {
		return db.MapError(err, "privacy request not found")
	}
	if tag.RowsAffected() == 0 {
		return db.MapError(pgx.ErrNoRows, "privacy request not found")
	}
	return nil
}

const requestEventCols = `id, tenant_id, request_id, from_state, to_state, actor_id, reason, created_at`

func scanRequestEvent(row pgx.Row) (*privacyDomain.PrivacyRequestEvent, error) {
	var e privacyDomain.PrivacyRequestEvent
	if err := row.Scan(&e.ID, &e.TenantID, &e.RequestID, &e.FromState, &e.ToState, &e.ActorID, &e.Reason, &e.CreatedAt); err != nil {
		return nil, err
	}
	return &e, nil
}

// AppendEvent appends one history row; updates and deletes are rejected by
// the append-only trigger.
func (r *RequestRepo) AppendEvent(ctx context.Context, e *privacyDomain.PrivacyRequestEvent) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO privacy_request_events (`+requestEventCols+`)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		e.ID, e.TenantID, e.RequestID, e.FromState, e.ToState, e.ActorID, e.Reason, e.CreatedAt)
	return db.MapError(err, "privacy request event not found")
}

// ListEvents returns the history oldest first.
func (r *RequestRepo) ListEvents(ctx context.Context, tenantID, requestID uuid.UUID) ([]privacyDomain.PrivacyRequestEvent, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+requestEventCols+` FROM privacy_request_events
		WHERE tenant_id=$1 AND request_id=$2 ORDER BY created_at ASC`, tenantID, requestID)
	if err != nil {
		return nil, db.MapError(err, "privacy request history not found")
	}
	defer rows.Close()
	out := make([]privacyDomain.PrivacyRequestEvent, 0)
	for rows.Next() {
		e, err := scanRequestEvent(rows)
		if err != nil {
			return nil, db.MapError(err, "privacy request history row")
		}
		out = append(out, *e)
	}
	return out, db.MapError(rows.Err(), "privacy request history")
}

// ---------------------------------------------------------------------------
// Legal holds
// ---------------------------------------------------------------------------

// HoldRepo persists legal holds.
type HoldRepo struct{ exec db.Executor }

const holdCols = `id, tenant_id, scope, subject_user_id, reason, active,
	created_by, revoked_by, revoke_reason, created_at, revoked_at`

func scanHold(row pgx.Row) (*privacyDomain.LegalHold, error) {
	var h privacyDomain.LegalHold
	if err := row.Scan(&h.ID, &h.TenantID, &h.Scope, &h.SubjectUserID, &h.Reason, &h.Active,
		&h.CreatedBy, &h.RevokedBy, &h.RevokeReason, &h.CreatedAt, &h.RevokedAt); err != nil {
		return nil, err
	}
	return &h, nil
}

// Create inserts one hold.
func (r *HoldRepo) Create(ctx context.Context, h *privacyDomain.LegalHold) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO privacy_legal_holds (`+holdCols+`)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		h.ID, h.TenantID, h.Scope, h.SubjectUserID, h.Reason, h.Active,
		h.CreatedBy, h.RevokedBy, h.RevokeReason, h.CreatedAt, h.RevokedAt)
	return db.MapError(err, "legal hold not found")
}

// Get returns one hold in the tenant.
func (r *HoldRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*privacyDomain.LegalHold, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+holdCols+` FROM privacy_legal_holds WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	h, err := scanHold(row)
	if err != nil {
		return nil, db.MapError(err, "legal hold not found")
	}
	return h, nil
}

func (r *HoldRepo) list(ctx context.Context, query string, args ...any) ([]privacyDomain.LegalHold, error) {
	rows, err := r.exec.Query(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err, "legal holds not found")
	}
	defer rows.Close()
	out := make([]privacyDomain.LegalHold, 0)
	for rows.Next() {
		h, err := scanHold(rows)
		if err != nil {
			return nil, db.MapError(err, "legal hold row")
		}
		out = append(out, *h)
	}
	return out, db.MapError(rows.Err(), "legal holds")
}

// List returns all holds newest first.
func (r *HoldRepo) List(ctx context.Context, tenantID uuid.UUID) ([]privacyDomain.LegalHold, error) {
	return r.list(ctx, `SELECT `+holdCols+` FROM privacy_legal_holds WHERE tenant_id=$1 ORDER BY created_at DESC`, tenantID)
}

// ListActive returns active holds newest first.
func (r *HoldRepo) ListActive(ctx context.Context, tenantID uuid.UUID) ([]privacyDomain.LegalHold, error) {
	return r.list(ctx, `SELECT `+holdCols+` FROM privacy_legal_holds WHERE tenant_id=$1 AND active ORDER BY created_at DESC`, tenantID)
}

// Revoke keeps the row and records the reason; it never deletes history.
func (r *HoldRepo) Revoke(ctx context.Context, tenantID, id, by uuid.UUID, reason string, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE privacy_legal_holds
		SET active=false, revoked_by=$3, revoke_reason=$4, revoked_at=$5
		WHERE tenant_id=$1 AND id=$2 AND active`, tenantID, id, by, reason, at)
	if err != nil {
		return db.MapError(err, "legal hold not found")
	}
	if tag.RowsAffected() == 0 {
		return db.MapError(pgx.ErrNoRows, "legal hold not found")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Support tickets
// ---------------------------------------------------------------------------

// TicketRepo persists support tickets.
type TicketRepo struct{ exec db.Executor }

const ticketCols = `id, tenant_id, requester_id, subject, state, severity, assignee_user_id, idempotency_key, created_at, updated_at`

func scanTicket(row pgx.Row) (*privacyDomain.SupportTicket, error) {
	var t privacyDomain.SupportTicket
	if err := row.Scan(&t.ID, &t.TenantID, &t.RequesterID, &t.Subject, &t.State, &t.Severity,
		&t.AssigneeID, &t.IdempotencyKey, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return nil, err
	}
	return &t, nil
}

// Create inserts one ticket.
func (r *TicketRepo) Create(ctx context.Context, t *privacyDomain.SupportTicket) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO support_tickets (`+ticketCols+`) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		t.ID, t.TenantID, t.RequesterID, t.Subject, t.State, t.Severity, t.AssigneeID, t.IdempotencyKey, t.CreatedAt, t.UpdatedAt)
	return db.MapError(err, "support ticket not found")
}

// Get returns one ticket in the tenant.
func (r *TicketRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*privacyDomain.SupportTicket, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+ticketCols+` FROM support_tickets WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	t, err := scanTicket(row)
	if err != nil {
		return nil, db.MapError(err, "support ticket not found")
	}
	return t, nil
}

// FindByIdempotency returns the stored row for a repeated key, if any.
func (r *TicketRepo) FindByIdempotency(ctx context.Context, tenantID uuid.UUID, key string) (*privacyDomain.SupportTicket, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+ticketCols+` FROM support_tickets WHERE tenant_id=$1 AND idempotency_key=$2`, tenantID, key)
	t, err := scanTicket(row)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, db.MapError(err, "support ticket not found")
	}
	return t, nil
}

// List returns tickets newest first, optionally filtered by state and by the
// caller's own rows.
func (r *TicketRepo) List(ctx context.Context, tenantID uuid.UUID, state string, mine *uuid.UUID, limit int) ([]privacyDomain.SupportTicket, error) {
	query := `SELECT ` + ticketCols + ` FROM support_tickets WHERE tenant_id=$1`
	args := []any{tenantID}
	if state != "" {
		query += ` AND state=$2`
		args = append(args, state)
	}
	if mine != nil {
		query += ` AND requester_id=$` + itoa(len(args)+1)
		args = append(args, *mine)
	}
	query += ` ORDER BY updated_at DESC, created_at DESC`
	if limit > 0 {
		query += ` LIMIT $` + itoa(len(args)+1)
		args = append(args, limit)
	}
	rows, err := r.exec.Query(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err, "support tickets not found")
	}
	defer rows.Close()
	out := make([]privacyDomain.SupportTicket, 0)
	for rows.Next() {
		t, err := scanTicket(rows)
		if err != nil {
			return nil, db.MapError(err, "support ticket row")
		}
		out = append(out, *t)
	}
	return out, db.MapError(rows.Err(), "support tickets")
}

// SetState moves a ticket when the previous state still matches.
func (r *TicketRepo) SetState(ctx context.Context, tenantID, id uuid.UUID, from, to string, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE support_tickets SET state=$4, updated_at=$5
		WHERE tenant_id=$1 AND id=$2 AND state=$3`, tenantID, id, from, to, at)
	if err != nil {
		return db.MapError(err, "support ticket not found")
	}
	if tag.RowsAffected() == 0 {
		return db.MapError(pgx.ErrNoRows, "support ticket not found")
	}
	return nil
}

// AppendEvent appends one history row.
func (r *TicketRepo) AppendEvent(ctx context.Context, e *privacyDomain.SupportTicketEvent) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO support_ticket_events
		(id, tenant_id, ticket_id, kind, body, from_state, to_state, actor_id, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		e.ID, e.TenantID, e.TicketID, e.Kind, e.Body, e.FromState, e.ToState, e.ActorID, e.CreatedAt)
	return db.MapError(err, "support ticket event not found")
}

// ListEvents returns the history oldest first.
func (r *TicketRepo) ListEvents(ctx context.Context, tenantID, ticketID uuid.UUID) ([]privacyDomain.SupportTicketEvent, error) {
	rows, err := r.exec.Query(ctx, `SELECT id, tenant_id, ticket_id, kind, body, from_state, to_state, actor_id, created_at
		FROM support_ticket_events WHERE tenant_id=$1 AND ticket_id=$2 ORDER BY created_at ASC`, tenantID, ticketID)
	if err != nil {
		return nil, db.MapError(err, "support ticket history not found")
	}
	defer rows.Close()
	out := make([]privacyDomain.SupportTicketEvent, 0)
	for rows.Next() {
		var e privacyDomain.SupportTicketEvent
		if err := rows.Scan(&e.ID, &e.TenantID, &e.TicketID, &e.Kind, &e.Body, &e.FromState, &e.ToState, &e.ActorID, &e.CreatedAt); err != nil {
			return nil, db.MapError(err, "support ticket history row")
		}
		out = append(out, e)
	}
	return out, db.MapError(rows.Err(), "support ticket history")
}

// ---------------------------------------------------------------------------
// Platform support case queue (PL-07)
//
// These queries run in a platform-scope transaction. They select case metadata
// and the tenant name/slug only; the platform read policies added in migration
// 000020 narrow history access to support-authored internal notes.
// ---------------------------------------------------------------------------

const platformCaseCols = `t.id, t.tenant_id, tn.name, tn.slug::text, t.subject, t.severity,
	t.state, t.assignee_user_id, COALESCE(u.display_name, ''), t.created_at, t.updated_at`

// platformCaseFrom is shared by the list and single-case reads. It is a scoped
// platform read projection: tenants and users are global/platform tables, not
// another module's business rows.
const platformCaseFrom = ` FROM support_tickets t
	JOIN tenants tn ON tn.id = t.tenant_id
	LEFT JOIN users u ON u.id = t.assignee_user_id`

func scanPlatformCase(row pgx.Row) (*privacyDomain.SupportCase, error) {
	var c privacyDomain.SupportCase
	if err := row.Scan(&c.TicketID, &c.TenantID, &c.TenantName, &c.TenantSlug, &c.Subject,
		&c.Severity, &c.State, &c.AssigneeID, &c.AssigneeName, &c.OpenedAt, &c.UpdatedAt); err != nil {
		return nil, err
	}
	return &c, nil
}

// ListPlatform returns case metadata newest first, optionally filtered by the
// tenant state (already mapped from the console status) and severity.
func (r *TicketRepo) ListPlatform(ctx context.Context, state, severity string, limit int) ([]privacyDomain.SupportCase, error) {
	query := `SELECT ` + platformCaseCols + platformCaseFrom + ` WHERE true`
	args := []any{}
	if state != "" {
		args = append(args, state)
		query += ` AND t.state=$` + itoa(len(args))
	}
	if severity != "" {
		args = append(args, severity)
		query += ` AND t.severity=$` + itoa(len(args))
	}
	query += ` ORDER BY t.updated_at DESC, t.created_at DESC`
	if limit > 0 {
		args = append(args, limit)
		query += ` LIMIT $` + itoa(len(args))
	}
	rows, err := r.exec.Query(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err, "support cases not found")
	}
	defer rows.Close()
	out := make([]privacyDomain.SupportCase, 0)
	for rows.Next() {
		c, err := scanPlatformCase(rows)
		if err != nil {
			return nil, db.MapError(err, "support case row")
		}
		out = append(out, *c)
	}
	return out, db.MapError(rows.Err(), "support cases")
}

// GetPlatform returns one case by id across tenants.
func (r *TicketRepo) GetPlatform(ctx context.Context, id uuid.UUID) (*privacyDomain.SupportCase, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+platformCaseCols+platformCaseFrom+` WHERE t.id=$1`, id)
	c, err := scanPlatformCase(row)
	if err != nil {
		return nil, db.MapError(err, "support case not found")
	}
	return c, nil
}

// LatestInternalNote returns the newest support-authored note for a case. It is
// empty when no note exists; the console shows an explicit empty summary rather
// than a fabricated one.
func (r *TicketRepo) LatestInternalNote(ctx context.Context, ticketID uuid.UUID) (string, error) {
	var body string
	err := r.exec.QueryRow(ctx, `SELECT body FROM support_ticket_events
		WHERE ticket_id=$1 AND kind='internal_note' ORDER BY created_at DESC LIMIT 1`, ticketID).Scan(&body)
	if err == pgx.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", db.MapError(err, "support case summary unavailable")
	}
	return body, nil
}

// ---------------------------------------------------------------------------
// Abuse reports
// ---------------------------------------------------------------------------

// AbuseRepo persists cross-module abuse reports.
type AbuseRepo struct{ exec db.Executor }

const abuseCols = `id, tenant_id, reporter_id, target_type, target_id, reason_code, note, state,
	action_note, appeal_count, appeal_reason, appealed_by, appealed_at, created_at, updated_at`

func scanAbuse(row pgx.Row) (*privacyDomain.AbuseReport, error) {
	var r privacyDomain.AbuseReport
	if err := row.Scan(&r.ID, &r.TenantID, &r.ReporterID, &r.TargetType, &r.TargetID,
		&r.ReasonCode, &r.Note, &r.State, &r.ActionNote, &r.AppealCount, &r.AppealReason,
		&r.AppealedBy, &r.AppealedAt, &r.CreatedAt, &r.UpdatedAt); err != nil {
		return nil, err
	}
	return &r, nil
}

// Create inserts one report. The unique (tenant, reporter, target) constraint
// maps a repeat to CodeConflict for dedupe.
func (r *AbuseRepo) Create(ctx context.Context, rep *privacyDomain.AbuseReport) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO abuse_reports (`+abuseCols+`)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		rep.ID, rep.TenantID, rep.ReporterID, rep.TargetType, rep.TargetID,
		rep.ReasonCode, rep.Note, rep.State, rep.ActionNote, rep.AppealCount,
		rep.AppealReason, rep.AppealedBy, rep.AppealedAt, rep.CreatedAt, rep.UpdatedAt)
	return db.MapError(err, "abuse report not found")
}

// Get returns one report in the tenant.
func (r *AbuseRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*privacyDomain.AbuseReport, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+abuseCols+` FROM abuse_reports WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	rep, err := scanAbuse(row)
	if err != nil {
		return nil, db.MapError(err, "abuse report not found")
	}
	return rep, nil
}

// List returns reports newest first, optionally filtered by state and reporter.
func (r *AbuseRepo) List(ctx context.Context, tenantID uuid.UUID, state string, reporter *uuid.UUID, limit int) ([]privacyDomain.AbuseReport, error) {
	query := `SELECT ` + abuseCols + ` FROM abuse_reports WHERE tenant_id=$1`
	args := []any{tenantID}
	if state != "" {
		query += ` AND state=$2`
		args = append(args, state)
	}
	if reporter != nil {
		query += ` AND reporter_id=$` + itoa(len(args)+1)
		args = append(args, *reporter)
	}
	query += ` ORDER BY created_at DESC`
	if limit > 0 {
		query += ` LIMIT $` + itoa(len(args)+1)
		args = append(args, limit)
	}
	rows, err := r.exec.Query(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err, "abuse reports not found")
	}
	defer rows.Close()
	out := make([]privacyDomain.AbuseReport, 0)
	for rows.Next() {
		rep, err := scanAbuse(rows)
		if err != nil {
			return nil, db.MapError(err, "abuse report row")
		}
		out = append(out, *rep)
	}
	return out, db.MapError(rows.Err(), "abuse reports")
}

// SetState moves a report when the previous state still matches.
func (r *AbuseRepo) SetState(ctx context.Context, tenantID, id uuid.UUID, from, to, actionNote string, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE abuse_reports SET state=$4, action_note=$5, updated_at=$6
		WHERE tenant_id=$1 AND id=$2 AND state=$3`, tenantID, id, from, to, actionNote, at)
	if err != nil {
		return db.MapError(err, "abuse report not found")
	}
	if tag.RowsAffected() == 0 {
		return db.MapError(pgx.ErrNoRows, "abuse report not found")
	}
	return nil
}

// Appeal reopens a report to open and records the appeal with reason, actor
// and timestamp.
func (r *AbuseRepo) Appeal(ctx context.Context, tenantID, id, by uuid.UUID, reason string, at time.Time) error {
	_, err := r.exec.Exec(ctx, `UPDATE abuse_reports
		SET appeal_count=appeal_count+1, appeal_reason=$3, appealed_by=$4, appealed_at=$5, updated_at=$5
		WHERE tenant_id=$1 AND id=$2`, tenantID, id, reason, by, at)
	return db.MapError(err, "abuse report not found")
}

// ---------------------------------------------------------------------------
// Security incidents
// ---------------------------------------------------------------------------

// IncidentRepo persists platform-scoped incidents.
type IncidentRepo struct{ exec db.Executor }

const incidentCols = `id, tenant_id, title, severity, state, summary,
	access_reason, access_by, accessed_at, created_by, created_at, updated_at`

func scanIncident(row pgx.Row) (*privacyDomain.SecurityIncident, error) {
	var inc privacyDomain.SecurityIncident
	if err := row.Scan(&inc.ID, &inc.TenantID, &inc.Title, &inc.Severity, &inc.State, &inc.Summary,
		&inc.AccessReason, &inc.AccessBy, &inc.AccessedAt, &inc.CreatedBy, &inc.CreatedAt, &inc.UpdatedAt); err != nil {
		return nil, err
	}
	return &inc, nil
}

// Create inserts one incident.
func (r *IncidentRepo) Create(ctx context.Context, inc *privacyDomain.SecurityIncident) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO security_incidents (`+incidentCols+`)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		inc.ID, inc.TenantID, inc.Title, inc.Severity, inc.State, inc.Summary,
		inc.AccessReason, inc.AccessBy, inc.AccessedAt, inc.CreatedBy, inc.CreatedAt, inc.UpdatedAt)
	return db.MapError(err, "security incident not found")
}

// Get returns one incident by id.
func (r *IncidentRepo) Get(ctx context.Context, id uuid.UUID) (*privacyDomain.SecurityIncident, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+incidentCols+` FROM security_incidents WHERE id=$1`, id)
	inc, err := scanIncident(row)
	if err != nil {
		return nil, db.MapError(err, "security incident not found")
	}
	return inc, nil
}

// List returns incidents newest first, optionally filtered.
func (r *IncidentRepo) List(ctx context.Context, tenantID *uuid.UUID, state string, limit int) ([]privacyDomain.SecurityIncident, error) {
	query := `SELECT ` + incidentCols + ` FROM security_incidents WHERE true`
	args := []any{}
	if tenantID != nil {
		query += ` AND tenant_id=$` + itoa(len(args)+1)
		args = append(args, *tenantID)
	}
	if state != "" {
		query += ` AND state=$` + itoa(len(args)+1)
		args = append(args, state)
	}
	query += ` ORDER BY created_at DESC`
	if limit > 0 {
		query += ` LIMIT $` + itoa(len(args)+1)
		args = append(args, limit)
	}
	rows, err := r.exec.Query(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err, "security incidents not found")
	}
	defer rows.Close()
	out := make([]privacyDomain.SecurityIncident, 0)
	for rows.Next() {
		inc, err := scanIncident(rows)
		if err != nil {
			return nil, db.MapError(err, "security incident row")
		}
		out = append(out, *inc)
	}
	return out, db.MapError(rows.Err(), "security incidents")
}

// SetState moves an incident when the previous state still matches.
func (r *IncidentRepo) SetState(ctx context.Context, id uuid.UUID, from, to string, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE security_incidents SET state=$3, updated_at=$4
		WHERE id=$1 AND state=$2`, id, from, to, at)
	if err != nil {
		return db.MapError(err, "security incident not found")
	}
	if tag.RowsAffected() == 0 {
		return db.MapError(pgx.ErrNoRows, "security incident not found")
	}
	return nil
}

// RecordAccess stores the break-glass/support access record on the row.
func (r *IncidentRepo) RecordAccess(ctx context.Context, id, by uuid.UUID, reason string, at time.Time) error {
	_, err := r.exec.Exec(ctx, `UPDATE security_incidents
		SET access_reason=$2, access_by=$3, accessed_at=$4, updated_at=$4 WHERE id=$1`,
		id, reason, by, at)
	return db.MapError(err, "security incident not found")
}

// ---------------------------------------------------------------------------
// Retention policies
// ---------------------------------------------------------------------------

// RetentionRepo persists per-tenant retention overrides.
type RetentionRepo struct{ exec db.Executor }

// Get returns the stored override for one category, if any.
func (r *RetentionRepo) Get(ctx context.Context, tenantID uuid.UUID, category string) (*privacyDomain.RetentionPolicy, error) {
	var p privacyDomain.RetentionPolicy
	err := r.exec.QueryRow(ctx, `SELECT tenant_id, data_category, retention_days, updated_by, updated_at
		FROM retention_policies WHERE tenant_id=$1 AND data_category=$2`, tenantID, category).
		Scan(&p.TenantID, &p.DataCategory, &p.RetentionDays, &p.UpdatedBy, &p.UpdatedAt)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, db.MapError(err, "retention policy not found")
	}
	return &p, nil
}

// List returns the stored overrides for the tenant.
func (r *RetentionRepo) List(ctx context.Context, tenantID uuid.UUID) ([]privacyDomain.RetentionPolicy, error) {
	rows, err := r.exec.Query(ctx, `SELECT tenant_id, data_category, retention_days, updated_by, updated_at
		FROM retention_policies WHERE tenant_id=$1 ORDER BY data_category ASC`, tenantID)
	if err != nil {
		return nil, db.MapError(err, "retention policies not found")
	}
	defer rows.Close()
	out := make([]privacyDomain.RetentionPolicy, 0)
	for rows.Next() {
		var p privacyDomain.RetentionPolicy
		if err := rows.Scan(&p.TenantID, &p.DataCategory, &p.RetentionDays, &p.UpdatedBy, &p.UpdatedAt); err != nil {
			return nil, db.MapError(err, "retention policy row")
		}
		out = append(out, p)
	}
	return out, db.MapError(rows.Err(), "retention policies")
}

// Upsert stores one override.
func (r *RetentionRepo) Upsert(ctx context.Context, p *privacyDomain.RetentionPolicy) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO retention_policies (tenant_id, data_category, retention_days, updated_by, updated_at)
		VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (tenant_id, data_category)
		DO UPDATE SET retention_days=EXCLUDED.retention_days, updated_by=EXCLUDED.updated_by, updated_at=EXCLUDED.updated_at`,
		p.TenantID, p.DataCategory, p.RetentionDays, p.UpdatedBy, p.UpdatedAt)
	return db.MapError(err, "retention policy not found")
}

// ---------------------------------------------------------------------------
// Platform audit (read projection)
// ---------------------------------------------------------------------------

// AuditRepo reads the shared platform audit trail. The table is platform-only
// under RLS; no tenant scope reaches these rows.
type AuditRepo struct{ exec db.Executor }

// ListRecent returns newest platform audit rows first.
func (r *AuditRepo) ListRecent(ctx context.Context, limit int) ([]privacyDomain.PlatformAuditEntry, error) {
	query := `SELECT a.id, COALESCE(NULLIF(u.display_name, ''), u.email::text, ''),
		a.action, a.target_id, a.reason, a.tenant_id, a.created_at
		FROM platform_audit a
		LEFT JOIN users u ON u.id = a.actor_user_id
		ORDER BY a.created_at DESC`
	args := []any{}
	if limit > 0 {
		args = append(args, limit)
		query += ` LIMIT $1`
	}
	rows, err := r.exec.Query(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err, "platform audit unavailable")
	}
	defer rows.Close()
	out := make([]privacyDomain.PlatformAuditEntry, 0)
	for rows.Next() {
		var e privacyDomain.PlatformAuditEntry
		if err := rows.Scan(&e.ID, &e.Actor, &e.Action, &e.Target, &e.Reason, &e.TenantID, &e.At); err != nil {
			return nil, db.MapError(err, "platform audit row")
		}
		out = append(out, e)
	}
	return out, db.MapError(rows.Err(), "platform audit")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	out := make([]byte, 0, 2)
	for n > 0 {
		out = append([]byte{byte('0' + n%10)}, out...)
		n /= 10
	}
	return string(out)
}
