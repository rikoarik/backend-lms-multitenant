// Package postgres implements the WP11 community repositories. Every write runs
// inside the caller's tenant-scoped transaction so RLS applies.
package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	communityApp "github.com/dexotic/dexotic-lms/backend/internal/community/application"
	communityDomain "github.com/dexotic/dexotic-lms/backend/internal/community/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// Factory binds repositories to a scoped executor.
type Factory struct{}

// NewFactory builds the postgres repository factory.
func NewFactory() *Factory { return &Factory{} }

// For returns repositories bound to exec.
func (f *Factory) For(exec db.Executor) communityApp.Repos { return &repos{exec: exec} }

type repos struct{ exec db.Executor }

func (r *repos) Settings() communityApp.SettingsRepo     { return &SettingsRepo{exec: r.exec} }
func (r *repos) Groups() communityApp.GroupRepo          { return &GroupRepo{exec: r.exec} }
func (r *repos) Posts() communityApp.PostRepo            { return &PostRepo{exec: r.exec} }
func (r *repos) Events() communityApp.EventRepo          { return &EventRepo{exec: r.exec} }
func (r *repos) Moderation() communityApp.ModerationRepo { return &ModerationRepo{exec: r.exec} }
func (r *repos) Consents() communityApp.ConsentRepo      { return &ConsentRepo{exec: r.exec} }

// ---------------------------------------------------------------------------
// Settings
// ---------------------------------------------------------------------------

type SettingsRepo struct{ exec db.Executor }

func (r *SettingsRepo) Get(ctx context.Context, tenantID uuid.UUID) (communityDomain.Settings, error) {
	var s communityDomain.Settings
	err := r.exec.QueryRow(ctx, `SELECT tenant_id, leaderboard_opt_in_enabled, require_guardian_consent,
		max_post_length, posts_per_hour, updated_at
		FROM community_settings WHERE tenant_id = $1`, tenantID).
		Scan(&s.TenantID, &s.LeaderboardOptInEnabled, &s.RequireGuardianConsent,
			&s.MaxPostLength, &s.PostsPerHour, &s.UpdatedAt)
	if err != nil {
		return communityDomain.Settings{}, db.MapError(err, "community settings not found")
	}
	return s, nil
}

func (r *SettingsRepo) Upsert(ctx context.Context, s *communityDomain.Settings) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO community_settings
		(tenant_id, leaderboard_opt_in_enabled, require_guardian_consent, max_post_length, posts_per_hour, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (tenant_id) DO UPDATE SET
			leaderboard_opt_in_enabled = EXCLUDED.leaderboard_opt_in_enabled,
			require_guardian_consent = EXCLUDED.require_guardian_consent,
			max_post_length = EXCLUDED.max_post_length,
			posts_per_hour = EXCLUDED.posts_per_hour,
			updated_at = EXCLUDED.updated_at`,
		s.TenantID, s.LeaderboardOptInEnabled, s.RequireGuardianConsent, s.MaxPostLength, s.PostsPerHour, s.UpdatedAt)
	return db.MapError(err, "community settings")
}

// ---------------------------------------------------------------------------
// Groups and members
// ---------------------------------------------------------------------------

type GroupRepo struct{ exec db.Executor }

const groupCols = `id, tenant_id, name, description, join_policy, visibility, state, created_by, created_at`

func scanGroup(row pgx.Row) (*communityDomain.Group, error) {
	var g communityDomain.Group
	if err := row.Scan(&g.ID, &g.TenantID, &g.Name, &g.Description, &g.JoinPolicy,
		&g.Visibility, &g.State, &g.CreatedBy, &g.CreatedAt); err != nil {
		return nil, err
	}
	return &g, nil
}

func (r *GroupRepo) List(ctx context.Context, tenantID uuid.UUID) ([]communityDomain.Group, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+groupCols+` FROM community_groups
		WHERE tenant_id = $1 ORDER BY name`, tenantID)
	if err != nil {
		return nil, db.MapError(err, "groups not found")
	}
	defer rows.Close()
	out := make([]communityDomain.Group, 0)
	for rows.Next() {
		g, err := scanGroup(rows)
		if err != nil {
			return nil, db.MapError(err, "group row")
		}
		out = append(out, *g)
	}
	return out, db.MapError(rows.Err(), "groups")
}

func (r *GroupRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*communityDomain.Group, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+groupCols+` FROM community_groups
		WHERE tenant_id = $1 AND id = $2`, tenantID, id)
	g, err := scanGroup(row)
	if err != nil {
		return nil, db.MapError(err, "group not found")
	}
	return g, nil
}

func (r *GroupRepo) Create(ctx context.Context, g *communityDomain.Group) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO community_groups
		(id, tenant_id, name, description, join_policy, visibility, state, created_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)`,
		g.ID, g.TenantID, g.Name, g.Description, g.JoinPolicy, g.Visibility, g.State, g.CreatedBy, g.CreatedAt)
	return db.MapError(err, "group")
}

func (r *GroupRepo) Transition(ctx context.Context, tenantID, id uuid.UUID, from, to string, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE community_groups SET state = $4, updated_at = $5
		WHERE tenant_id = $1 AND id = $2 AND state = $3`, tenantID, id, from, to, at)
	if err != nil {
		return db.MapError(err, "group transition")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeConflict, "group state changed")
	}
	return nil
}

const memberCols = `m.group_id, m.user_id,
  COALESCE(NULLIF(u.display_name, ''), u.email::text, ''),
  m.role, m.state, m.expires_at, m.joined_at,
  EXISTS (SELECT 1 FROM community_consents c
          WHERE c.tenant_id = m.tenant_id AND c.user_id = m.user_id
            AND c.policy = 'community_participation' AND c.granted AND c.revoked_at IS NULL)`

func scanMember(row pgx.Row) (*communityDomain.Member, error) {
	var m communityDomain.Member
	if err := row.Scan(&m.GroupID, &m.UserID, &m.UserName, &m.Role, &m.State,
		&m.ExpiresAt, &m.JoinedAt, &m.HasConsent); err != nil {
		return nil, err
	}
	return &m, nil
}

func (r *GroupRepo) Membership(ctx context.Context, tenantID, groupID, userID uuid.UUID) (*communityDomain.Member, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+memberCols+`
		FROM community_group_members m LEFT JOIN users u ON u.id = m.user_id
		WHERE m.tenant_id = $1 AND m.group_id = $2 AND m.user_id = $3`, tenantID, groupID, userID)
	m, err := scanMember(row)
	if err != nil {
		return nil, db.MapError(err, "membership not found")
	}
	return m, nil
}

func (r *GroupRepo) AddMember(ctx context.Context, tenantID, groupID, userID uuid.UUID, role, state string, at time.Time) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO community_group_members
		(tenant_id, group_id, user_id, role, state, joined_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $6)`, tenantID, groupID, userID, role, state, at)
	return db.MapError(err, "group membership")
}

func (r *GroupRepo) SetMemberState(ctx context.Context, tenantID, groupID, userID uuid.UUID, state string, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE community_group_members SET state = $4
		WHERE tenant_id = $1 AND group_id = $2 AND user_id = $3`, tenantID, groupID, userID, state)
	if err != nil {
		return db.MapError(err, "membership state")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeConflict, "membership state changed")
	}
	return nil
}

func (r *GroupRepo) ListMembers(ctx context.Context, tenantID, groupID uuid.UUID) ([]communityDomain.Member, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+memberCols+`
		FROM community_group_members m LEFT JOIN users u ON u.id = m.user_id
		WHERE m.tenant_id = $1 AND m.group_id = $2
		ORDER BY m.role, u.display_name`, tenantID, groupID)
	if err != nil {
		return nil, db.MapError(err, "members not found")
	}
	defer rows.Close()
	out := make([]communityDomain.Member, 0)
	for rows.Next() {
		m, err := scanMember(rows)
		if err != nil {
			return nil, db.MapError(err, "member row")
		}
		out = append(out, *m)
	}
	return out, db.MapError(rows.Err(), "members")
}

// ---------------------------------------------------------------------------
// Posts
// ---------------------------------------------------------------------------

type PostRepo struct{ exec db.Executor }

const postCols = `p.id, p.tenant_id, p.group_id, p.author_user_id,
  COALESCE(NULLIF(u.display_name, ''), u.email::text, ''),
  p.parent_id, p.body, p.state, p.removed_reason, p.created_at`

func scanPost(row pgx.Row) (*communityDomain.Post, error) {
	var p communityDomain.Post
	if err := row.Scan(&p.ID, &p.TenantID, &p.GroupID, &p.AuthorUserID, &p.AuthorName,
		&p.ParentID, &p.Body, &p.State, &p.RemovedReason, &p.CreatedAt); err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *PostRepo) List(ctx context.Context, tenantID, groupID uuid.UUID, limit int) ([]communityDomain.Post, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+postCols+`
		FROM community_posts p LEFT JOIN users u ON u.id = p.author_user_id
		WHERE p.tenant_id = $1 AND p.group_id = $2 AND p.state = 'visible'
		ORDER BY p.created_at DESC LIMIT $3`, tenantID, groupID, limit)
	if err != nil {
		return nil, db.MapError(err, "posts not found")
	}
	defer rows.Close()
	out := make([]communityDomain.Post, 0)
	for rows.Next() {
		p, err := scanPost(rows)
		if err != nil {
			return nil, db.MapError(err, "post row")
		}
		out = append(out, *p)
	}
	return out, db.MapError(rows.Err(), "posts")
}

func (r *PostRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*communityDomain.Post, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+postCols+`
		FROM community_posts p LEFT JOIN users u ON u.id = p.author_user_id
		WHERE p.tenant_id = $1 AND p.id = $2`, tenantID, id)
	p, err := scanPost(row)
	if err != nil {
		return nil, db.MapError(err, "post not found")
	}
	return p, nil
}

func (r *PostRepo) Create(ctx context.Context, p *communityDomain.Post) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO community_posts
		(id, tenant_id, group_id, author_user_id, parent_id, body, state, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8)`,
		p.ID, p.TenantID, p.GroupID, p.AuthorUserID, p.ParentID, p.Body, p.State, p.CreatedAt)
	return db.MapError(err, "post")
}

func (r *PostRepo) SetState(ctx context.Context, tenantID, id uuid.UUID, state, reason string, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE community_posts SET state = $3, removed_reason = $4, updated_at = $5
		WHERE tenant_id = $1 AND id = $2`, tenantID, id, state, reason, at)
	if err != nil {
		return db.MapError(err, "post state")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeConflict, "post state changed")
	}
	return nil
}

func (r *PostRepo) CountByAuthorSince(ctx context.Context, tenantID, authorID uuid.UUID, since time.Time) (int, error) {
	var n int
	err := r.exec.QueryRow(ctx, `SELECT count(*) FROM community_posts
		WHERE tenant_id = $1 AND author_user_id = $2 AND created_at >= $3`, tenantID, authorID, since).Scan(&n)
	if err != nil {
		return 0, db.MapError(err, "post count")
	}
	return n, nil
}

// ---------------------------------------------------------------------------
// Events
// ---------------------------------------------------------------------------

type EventRepo struct{ exec db.Executor }

const eventCols = `id, tenant_id, group_id, title, description, starts_at, ends_at, location, state, created_by, created_at`

func scanEvent(row pgx.Row) (*communityDomain.Event, error) {
	var e communityDomain.Event
	if err := row.Scan(&e.ID, &e.TenantID, &e.GroupID, &e.Title, &e.Description, &e.StartsAt,
		&e.EndsAt, &e.Location, &e.State, &e.CreatedBy, &e.CreatedAt); err != nil {
		return nil, err
	}
	return &e, nil
}

func (r *EventRepo) List(ctx context.Context, tenantID, groupID uuid.UUID) ([]communityDomain.Event, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+eventCols+` FROM community_events
		WHERE tenant_id = $1 AND group_id = $2 ORDER BY starts_at`, tenantID, groupID)
	if err != nil {
		return nil, db.MapError(err, "events not found")
	}
	defer rows.Close()
	out := make([]communityDomain.Event, 0)
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, db.MapError(err, "event row")
		}
		out = append(out, *e)
	}
	return out, db.MapError(rows.Err(), "events")
}

func (r *EventRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*communityDomain.Event, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+eventCols+` FROM community_events
		WHERE tenant_id = $1 AND id = $2`, tenantID, id)
	e, err := scanEvent(row)
	if err != nil {
		return nil, db.MapError(err, "event not found")
	}
	return e, nil
}

func (r *EventRepo) Create(ctx context.Context, e *communityDomain.Event) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO community_events
		(id, tenant_id, group_id, title, description, starts_at, ends_at, location, state, created_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $11)`,
		e.ID, e.TenantID, e.GroupID, e.Title, e.Description, e.StartsAt, e.EndsAt, e.Location,
		e.State, e.CreatedBy, e.CreatedAt)
	return db.MapError(err, "event")
}

func (r *EventRepo) SetState(ctx context.Context, tenantID, id uuid.UUID, state string, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE community_events SET state = $3, updated_at = $4
		WHERE tenant_id = $1 AND id = $2`, tenantID, id, state, at)
	if err != nil {
		return db.MapError(err, "event state")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeConflict, "event state changed")
	}
	return nil
}

func (r *EventRepo) RSVP(ctx context.Context, tenantID, eventID, userID uuid.UUID, state string, at time.Time) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO community_event_rsvps
		(tenant_id, event_id, user_id, state, updated_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (event_id, user_id) DO UPDATE SET state = EXCLUDED.state, updated_at = EXCLUDED.updated_at`,
		tenantID, eventID, userID, state, at)
	return db.MapError(err, "event rsvp")
}

func (r *EventRepo) ListRSVPs(ctx context.Context, tenantID, eventID uuid.UUID) (map[uuid.UUID]string, error) {
	rows, err := r.exec.Query(ctx, `SELECT user_id, state FROM community_event_rsvps
		WHERE tenant_id = $1 AND event_id = $2`, tenantID, eventID)
	if err != nil {
		return nil, db.MapError(err, "rsvps not found")
	}
	defer rows.Close()
	out := map[uuid.UUID]string{}
	for rows.Next() {
		var userID uuid.UUID
		var state string
		if err := rows.Scan(&userID, &state); err != nil {
			return nil, db.MapError(err, "rsvp row")
		}
		out[userID] = state
	}
	return out, db.MapError(rows.Err(), "rsvps")
}

// ---------------------------------------------------------------------------
// Moderation
// ---------------------------------------------------------------------------

type ModerationRepo struct{ exec db.Executor }

const reportCols = `id, tenant_id, target_type, target_id, reporter_user_id, reason_code, note,
  state, resolution_action, resolution_note, resolved_by, resolved_at, created_at`

func scanReport(row pgx.Row) (*communityDomain.Report, error) {
	var r communityDomain.Report
	if err := row.Scan(&r.ID, &r.TenantID, &r.TargetType, &r.TargetID, &r.ReporterUserID,
		&r.ReasonCode, &r.Note, &r.State, &r.ResolutionAction, &r.ResolutionNote,
		&r.ResolvedBy, &r.ResolvedAt, &r.CreatedAt); err != nil {
		return nil, err
	}
	return &r, nil
}

func (r *ModerationRepo) CreateReport(ctx context.Context, rep *communityDomain.Report) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO community_reports
		(id, tenant_id, target_type, target_id, reporter_user_id, reason_code, note, state, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		rep.ID, rep.TenantID, rep.TargetType, rep.TargetID, rep.ReporterUserID,
		rep.ReasonCode, rep.Note, rep.State, rep.CreatedAt)
	return db.MapError(err, "report")
}

func (r *ModerationRepo) GetReport(ctx context.Context, tenantID, id uuid.UUID) (*communityDomain.Report, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+reportCols+` FROM community_reports
		WHERE tenant_id = $1 AND id = $2`, tenantID, id)
	rep, err := scanReport(row)
	if err != nil {
		return nil, db.MapError(err, "report not found")
	}
	return rep, nil
}

func (r *ModerationRepo) ListReports(ctx context.Context, tenantID uuid.UUID, state string) ([]communityDomain.Report, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+reportCols+` FROM community_reports
		WHERE tenant_id = $1 AND state = $2 ORDER BY created_at`, tenantID, state)
	if err != nil {
		return nil, db.MapError(err, "reports not found")
	}
	defer rows.Close()
	out := make([]communityDomain.Report, 0)
	for rows.Next() {
		rep, err := scanReport(rows)
		if err != nil {
			return nil, db.MapError(err, "report row")
		}
		out = append(out, *rep)
	}
	return out, db.MapError(rows.Err(), "reports")
}

func (r *ModerationRepo) ResolveReport(ctx context.Context, tenantID, id uuid.UUID, state, action, note string, actorID uuid.UUID, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE community_reports
		SET state = $3, resolution_action = $4, resolution_note = $5, resolved_by = $6, resolved_at = $7
		WHERE tenant_id = $1 AND id = $2 AND state = 'open'`,
		tenantID, id, state, action, note, actorID, at)
	if err != nil {
		return db.MapError(err, "report resolution")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeConflict, "the report is no longer open")
	}
	return nil
}

const actionCols = `id, tenant_id, report_id, target_type, target_id, action, reason, actor_user_id, created_at`

func scanAction(row pgx.Row) (*communityDomain.Action, error) {
	var a communityDomain.Action
	if err := row.Scan(&a.ID, &a.TenantID, &a.ReportID, &a.TargetType, &a.TargetID,
		&a.Action, &a.Reason, &a.ActorUserID, &a.CreatedAt); err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *ModerationRepo) CreateAction(ctx context.Context, a *communityDomain.Action) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO community_moderation_actions
		(id, tenant_id, report_id, target_type, target_id, action, reason, actor_user_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		a.ID, a.TenantID, a.ReportID, a.TargetType, a.TargetID, a.Action, a.Reason, a.ActorUserID, a.CreatedAt)
	return db.MapError(err, "moderation action")
}

func (r *ModerationRepo) ListActions(ctx context.Context, tenantID, targetID uuid.UUID) ([]communityDomain.Action, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+actionCols+` FROM community_moderation_actions
		WHERE tenant_id = $1 AND target_id = $2 ORDER BY created_at DESC`, tenantID, targetID)
	if err != nil {
		return nil, db.MapError(err, "moderation actions not found")
	}
	defer rows.Close()
	out := make([]communityDomain.Action, 0)
	for rows.Next() {
		a, err := scanAction(rows)
		if err != nil {
			return nil, db.MapError(err, "action row")
		}
		out = append(out, *a)
	}
	return out, db.MapError(rows.Err(), "actions")
}

// ---------------------------------------------------------------------------
// Consent
// ---------------------------------------------------------------------------

type ConsentRepo struct{ exec db.Executor }

const consentCols = `id, tenant_id, user_id, policy, granted, granted_by, created_at, revoked_at`

func (r *ConsentRepo) Latest(ctx context.Context, tenantID, userID uuid.UUID, policy string) (*communityDomain.Consent, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+consentCols+` FROM community_consents
		WHERE tenant_id = $1 AND user_id = $2 AND policy = $3
		ORDER BY created_at DESC LIMIT 1`, tenantID, userID, policy)
	var c communityDomain.Consent
	if err := row.Scan(&c.ID, &c.TenantID, &c.UserID, &c.Policy, &c.Granted,
		&c.GrantedBy, &c.CreatedAt, &c.RevokedAt); err != nil {
		return nil, db.MapError(err, "consent not found")
	}
	return &c, nil
}

func (r *ConsentRepo) Create(ctx context.Context, c *communityDomain.Consent) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO community_consents
		(id, tenant_id, user_id, policy, granted, granted_by, created_at, revoked_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		c.ID, c.TenantID, c.UserID, c.Policy, c.Granted, c.GrantedBy, c.CreatedAt, c.RevokedAt)
	return db.MapError(err, "consent")
}
