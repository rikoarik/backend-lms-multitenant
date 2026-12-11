// Package postgres provides pgx implementations for tenancy and organization.
package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	orgDomain "github.com/dexotic/dexotic-lms/internal/organization/domain"
	"github.com/dexotic/dexotic-lms/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/internal/shared/db"
	"github.com/dexotic/dexotic-lms/internal/shared/outbox"
	tenancyApp "github.com/dexotic/dexotic-lms/internal/tenancy/application"
	tenancyDomain "github.com/dexotic/dexotic-lms/internal/tenancy/domain"
)

// Factory binds tenancy repositories to a scoped executor.
type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (f *Factory) For(exec db.Executor) tenancyApp.Repos { return &repos{exec: exec} }

type repos struct{ exec db.Executor }

func (r *repos) Tenants() tenancyApp.TenantRepo         { return &TenantRepo{exec: r.exec} }
func (r *repos) Memberships() tenancyApp.MembershipRepo { return &MembershipRepo{exec: r.exec} }
func (r *repos) Invitations() tenancyApp.InvitationRepo { return &InvitationRepo{exec: r.exec} }
func (r *repos) Branches() tenancyApp.BranchRepo        { return &BranchRepo{exec: r.exec} }
func (r *repos) MembershipBranches() tenancyApp.MembershipBranchRepo {
	return &MembershipBranchRepo{exec: r.exec}
}
func (r *repos) Onboarding() tenancyApp.OnboardingRepo { return &OnboardingRepo{exec: r.exec} }
func (r *repos) WhiteLabel() tenancyApp.WhiteLabelRepo { return &WhiteLabelRepo{exec: r.exec} }
func (r *repos) Outbox() tenancyApp.OutboxPublisher    { return &Publisher{exec: r.exec} }

// TenantRepo pgx impl.
type TenantRepo struct{ exec db.Executor }

func (r *TenantRepo) FindByID(ctx context.Context, id uuid.UUID) (*tenancyDomain.Tenant, error) {
	const q = `SELECT id,slug,name,preset,lifecycle,plan_name,created_at,updated_at FROM tenants WHERE id=$1`
	return scanTenant(r.exec.QueryRow(ctx, q, id))
}

func (r *TenantRepo) FindBySlug(ctx context.Context, slug string) (*tenancyDomain.Tenant, error) {
	const q = `SELECT id,slug,name,preset,lifecycle,plan_name,created_at,updated_at FROM tenants WHERE slug=$1`
	return scanTenant(r.exec.QueryRow(ctx, q, slug))
}

func scanTenant(row interface{ Scan(...any) error }) (*tenancyDomain.Tenant, error) {
	var t tenancyDomain.Tenant
	err := row.Scan(&t.ID, &t.Slug, &t.Name, &t.Preset, &t.Lifecycle, &t.PlanName, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return nil, db.MapError(err, "tenant not found")
	}
	return &t, nil
}

func (r *TenantRepo) Create(ctx context.Context, t *tenancyDomain.Tenant) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO tenants(id,slug,name,preset,lifecycle,plan_name,created_at,updated_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		t.ID, t.Slug, t.Name, t.Preset, t.Lifecycle, t.PlanName, t.CreatedAt, t.UpdatedAt)
	if err != nil {
		return db.MapError(err, "failed to create tenant")
	}
	return nil
}

func (r *TenantRepo) Update(ctx context.Context, t *tenancyDomain.Tenant) error {
	_, err := r.exec.Exec(ctx, `UPDATE tenants SET name=$2,preset=$3,lifecycle=$4,plan_name=$5,updated_at=$6 WHERE id=$1`,
		t.ID, t.Name, t.Preset, t.Lifecycle, t.PlanName, t.UpdatedAt)
	if err != nil {
		return db.MapError(err, "failed to update tenant")
	}
	return nil
}

// MembershipRepo pgx impl.
type MembershipRepo struct{ exec db.Executor }

const membershipCols = `id,tenant_id,user_id,role,status,created_at`

func (r *MembershipRepo) FindByID(ctx context.Context, id uuid.UUID) (*tenancyDomain.Membership, error) {
	return scanMembership(r.exec.QueryRow(ctx, `SELECT `+membershipCols+` FROM memberships WHERE id=$1`, id))
}

func (r *MembershipRepo) FindByTenantAndUser(ctx context.Context, tenantID, userID uuid.UUID) (*tenancyDomain.Membership, error) {
	return scanMembership(r.exec.QueryRow(ctx, `SELECT `+membershipCols+` FROM memberships WHERE tenant_id=$1 AND user_id=$2`, tenantID, userID))
}

// FindByTenantAndUserForUpdate holds the membership row until commit so a
// concurrent revocation cannot land mid-transaction.
func (r *MembershipRepo) FindByTenantAndUserForUpdate(ctx context.Context, tenantID, userID uuid.UUID) (*tenancyDomain.Membership, error) {
	return scanMembership(r.exec.QueryRow(ctx, `SELECT `+membershipCols+` FROM memberships WHERE tenant_id=$1 AND user_id=$2 FOR SHARE`, tenantID, userID))
}

func scanMembership(row interface{ Scan(...any) error }) (*tenancyDomain.Membership, error) {
	var m tenancyDomain.Membership
	err := row.Scan(&m.ID, &m.TenantID, &m.UserID, &m.Role, &m.Status, &m.CreatedAt)
	if err != nil {
		return nil, db.MapError(err, "membership not found")
	}
	return &m, nil
}

func (r *MembershipRepo) Create(ctx context.Context, m *tenancyDomain.Membership) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO memberships(id,tenant_id,user_id,role,status,created_at) VALUES ($1,$2,$3,$4,$5,$6)`,
		m.ID, m.TenantID, m.UserID, m.Role, m.Status, m.CreatedAt)
	if err != nil {
		return db.MapError(err, "failed to create membership")
	}
	return nil
}

func (r *MembershipRepo) ListByUser(ctx context.Context, userID uuid.UUID) ([]tenancyDomain.Membership, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+membershipCols+` FROM memberships WHERE user_id=$1 ORDER BY created_at`, userID)
	if err != nil {
		return nil, db.MapError(err, "failed to list memberships")
	}
	defer rows.Close()
	var out []tenancyDomain.Membership
	for rows.Next() {
		var m tenancyDomain.Membership
		if err := rows.Scan(&m.ID, &m.TenantID, &m.UserID, &m.Role, &m.Status, &m.CreatedAt); err != nil {
			return nil, db.MapError(err, "failed to read membership")
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *MembershipRepo) ListByTenant(ctx context.Context, tenantID uuid.UUID) ([]tenancyDomain.Member, error) {
	rows, err := r.exec.Query(ctx, `SELECT m.id, m.user_id, u.email, u.display_name, m.role, m.status, m.created_at
		FROM memberships m JOIN users u ON u.id = m.user_id
		WHERE m.tenant_id=$1 ORDER BY m.created_at`, tenantID)
	if err != nil {
		return nil, db.MapError(err, "failed to list tenant members")
	}
	defer rows.Close()
	var out []tenancyDomain.Member
	for rows.Next() {
		var m tenancyDomain.Member
		if err := rows.Scan(&m.MembershipID, &m.UserID, &m.Email, &m.DisplayName, &m.Role, &m.Status, &m.CreatedAt); err != nil {
			return nil, db.MapError(err, "failed to read tenant member")
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *MembershipRepo) UpdateStatus(ctx context.Context, id uuid.UUID, status tenancyDomain.MembershipStatus) error {
	_, err := r.exec.Exec(ctx, `UPDATE memberships SET status=$2 WHERE id=$1`, id, status)
	if err != nil {
		return db.MapError(err, "failed to update membership")
	}
	return nil
}

// InvitationRepo pgx impl.
type InvitationRepo struct{ exec db.Executor }

const invitationCols = `id,tenant_id,email,role,token_hash,expires_at,accepted_at,declined_at,created_by,created_at`

func scanInvitation(row interface{ Scan(...any) error }) (*tenancyDomain.Invitation, error) {
	var inv tenancyDomain.Invitation
	err := row.Scan(&inv.ID, &inv.TenantID, &inv.Email, &inv.Role, &inv.TokenHash, &inv.ExpiresAt,
		&inv.AcceptedAt, &inv.DeclinedAt, &inv.CreatedBy, &inv.CreatedAt)
	if err != nil {
		return nil, db.MapError(err, "invitation not found")
	}
	return &inv, nil
}

func (r *InvitationRepo) FindByTokenHash(ctx context.Context, hash string) (*tenancyDomain.Invitation, error) {
	return scanInvitation(r.exec.QueryRow(ctx, `SELECT `+invitationCols+` FROM invitations WHERE token_hash=$1`, hash))
}

func (r *InvitationRepo) FindByID(ctx context.Context, id uuid.UUID) (*tenancyDomain.Invitation, error) {
	return scanInvitation(r.exec.QueryRow(ctx, `SELECT `+invitationCols+` FROM invitations WHERE id=$1`, id))
}

func (r *InvitationRepo) ListByTenant(ctx context.Context, tenantID uuid.UUID) ([]tenancyDomain.Invitation, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+invitationCols+` FROM invitations WHERE tenant_id=$1 ORDER BY created_at DESC`, tenantID)
	if err != nil {
		return nil, db.MapError(err, "failed to list invitations")
	}
	defer rows.Close()
	var out []tenancyDomain.Invitation
	for rows.Next() {
		var inv tenancyDomain.Invitation
		if err := rows.Scan(&inv.ID, &inv.TenantID, &inv.Email, &inv.Role, &inv.TokenHash, &inv.ExpiresAt,
			&inv.AcceptedAt, &inv.DeclinedAt, &inv.CreatedBy, &inv.CreatedAt); err != nil {
			return nil, db.MapError(err, "failed to read invitation")
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

// ListByEmail returns invitations addressed to the verified actor email. The
// invitations actor-read policy limits the result to that email.
func (r *InvitationRepo) ListByEmail(ctx context.Context, email string) ([]tenancyDomain.Invitation, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+invitationCols+` FROM invitations
		WHERE email=$1 AND accepted_at IS NULL AND declined_at IS NULL
		ORDER BY created_at DESC`, email)
	if err != nil {
		return nil, db.MapError(err, "failed to list invitations")
	}
	defer rows.Close()
	var out []tenancyDomain.Invitation
	for rows.Next() {
		var inv tenancyDomain.Invitation
		if err := rows.Scan(&inv.ID, &inv.TenantID, &inv.Email, &inv.Role, &inv.TokenHash, &inv.ExpiresAt,
			&inv.AcceptedAt, &inv.DeclinedAt, &inv.CreatedBy, &inv.CreatedAt); err != nil {
			return nil, db.MapError(err, "failed to read invitation")
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

func (r *InvitationRepo) Create(ctx context.Context, inv *tenancyDomain.Invitation) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO invitations(id,tenant_id,email,role,token_hash,expires_at,created_by,created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		inv.ID, inv.TenantID, inv.Email, inv.Role, inv.TokenHash, inv.ExpiresAt, inv.CreatedBy, inv.CreatedAt)
	if err != nil {
		return db.MapError(err, "failed to create invitation")
	}
	return nil
}

// MarkAccepted is conditional so concurrent redemption cannot both succeed,
// and so a declined invitation can never be accepted afterwards.
func (r *InvitationRepo) MarkAccepted(ctx context.Context, id uuid.UUID, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE invitations SET accepted_at=$2
		WHERE id=$1 AND accepted_at IS NULL AND declined_at IS NULL`, id, at)
	if err != nil {
		return db.MapError(err, "failed to accept invitation")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeConflict, "invitation already answered")
	}
	return nil
}

// MarkDeclined records a refusal once. A second response or an already
// accepted invitation reports a conflict instead of overwriting history.
func (r *InvitationRepo) MarkDeclined(ctx context.Context, id uuid.UUID, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE invitations SET declined_at=$2
		WHERE id=$1 AND accepted_at IS NULL AND declined_at IS NULL`, id, at)
	if err != nil {
		return db.MapError(err, "failed to decline invitation")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeConflict, "invitation already answered")
	}
	return nil
}

// BranchRepo pgx impl.
type BranchRepo struct{ exec db.Executor }

const branchCols = `id,tenant_id,code,name,status,timezone,address,created_at`

func scanBranch(row interface{ Scan(...any) error }) (*orgDomain.Branch, error) {
	var b orgDomain.Branch
	err := row.Scan(&b.ID, &b.TenantID, &b.Code, &b.Name, &b.Status, &b.Timezone, &b.Address, &b.CreatedAt)
	if err != nil {
		return nil, db.MapError(err, "branch not found")
	}
	return &b, nil
}

func (r *BranchRepo) FindByTenantAndCode(ctx context.Context, tenantID uuid.UUID, code string) (*orgDomain.Branch, error) {
	return scanBranch(r.exec.QueryRow(ctx, `SELECT `+branchCols+` FROM branches WHERE tenant_id=$1 AND code=$2`, tenantID, code))
}

func (r *BranchRepo) FindByTenantAndID(
	ctx context.Context, tenantID, id uuid.UUID,
) (*orgDomain.Branch, error) {
	return scanBranch(r.exec.QueryRow(ctx,
		`SELECT `+branchCols+` FROM branches WHERE tenant_id=$1 AND id=$2`, tenantID, id))
}

func (r *BranchRepo) ListByTenant(ctx context.Context, tenantID uuid.UUID) ([]orgDomain.Branch, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+branchCols+` FROM branches WHERE tenant_id=$1 ORDER BY code`, tenantID)
	if err != nil {
		return nil, db.MapError(err, "failed to list branches")
	}
	defer rows.Close()
	var out []orgDomain.Branch
	for rows.Next() {
		var b orgDomain.Branch
		if err := rows.Scan(&b.ID, &b.TenantID, &b.Code, &b.Name, &b.Status, &b.Timezone, &b.Address, &b.CreatedAt); err != nil {
			return nil, db.MapError(err, "failed to read branch")
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (r *BranchRepo) Create(ctx context.Context, b *orgDomain.Branch) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO branches(id,tenant_id,code,name,status,timezone,address,created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		b.ID, b.TenantID, b.Code, b.Name, b.Status, b.Timezone, b.Address, b.CreatedAt)
	if err != nil {
		return db.MapError(err, "failed to create branch")
	}
	return nil
}

// Publisher writes versioned events inside the caller's transaction.
type Publisher struct{ exec db.Executor }

func marshalPayload(payload map[string]any) (string, error) {
	if payload == nil {
		return "{}", nil
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (p *Publisher) appendEvent(ctx context.Context, e outbox.Event) error {
	raw, err := marshalPayload(e.Payload)
	if err != nil {
		return db.MapError(err, "failed to encode outbox payload")
	}
	var tenant any
	if e.TenantID != nil {
		tenant = *e.TenantID
	}
	_, err = p.exec.Exec(ctx, `INSERT INTO outbox(event_id,event_type,schema_version,tenant_id,aggregate_id,aggregate_version,occurred_at,actor_ref,correlation_id,payload)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		e.EventID, e.EventType, e.SchemaVersion, tenant, e.AggregateID, e.AggregateVer, e.OccurredAt, e.ActorRef, e.CorrelationID, raw)
	if err != nil {
		return db.MapError(err, "failed to append outbox event")
	}
	return nil
}

func (p *Publisher) PublishTenantProvisioned(ctx context.Context, tenantID uuid.UUID, slug, actorRef, correlationID string) error {
	tid := tenantID
	return p.appendEvent(ctx, outbox.New("tenant.provisioned", 1, &tid, tenantID.String(), 1, actorRef, correlationID,
		map[string]any{"slug": slug}))
}

func (p *Publisher) PublishMemberInvited(ctx context.Context, tenantID, invitationID uuid.UUID, email, actorRef, correlationID string) error {
	tid := tenantID
	return p.appendEvent(ctx, outbox.New("member.invited", 1, &tid, invitationID.String(), 1, actorRef, correlationID,
		map[string]any{"email": email}))
}

func (p *Publisher) PublishMemberJoined(ctx context.Context, tenantID, userID uuid.UUID, actorRef, correlationID string) error {
	tid := tenantID
	return p.appendEvent(ctx, outbox.New("member.joined", 1, &tid, userID.String(), 1, actorRef, correlationID,
		map[string]any{"userId": userID.String()}))
}

// OnboardingRepo pgx impl. Both tables are platform-scoped by RLS; callers must
// open a platform transaction.
type OnboardingRepo struct{ exec db.Executor }

const onboardingCaseCols = `id,case_ref,customer_name,target_tenant_slug,preset,assigned_to,assigned_user_id,
status,status_reason,csv_file_name,csv_columns,csv_rows,csv_issues,csv_summary,provisioning_id,
provisioning_steps,provisioning_started_at,provisioning_finished_at,created_by,created_at,updated_at`

type onboardingSummaryJSON struct {
	Valid    int `json:"valid"`
	Warnings int `json:"warnings"`
	Errors   int `json:"errors"`
}

func onboardingRowsJSON(rows []map[string]string) ([]byte, error) {
	if rows == nil {
		rows = []map[string]string{}
	}
	return json.Marshal(rows)
}

func onboardingIssuesJSON(issues []tenancyDomain.CsvIssue) ([]byte, error) {
	if issues == nil {
		issues = []tenancyDomain.CsvIssue{}
	}
	return json.Marshal(issues)
}

func onboardingStepsJSON(steps []tenancyDomain.ProvisioningStep) ([]byte, error) {
	if steps == nil {
		steps = []tenancyDomain.ProvisioningStep{}
	}
	return json.Marshal(steps)
}

func scanOnboardingCase(row interface{ Scan(...any) error }) (*tenancyDomain.OnboardingCase, error) {
	var c tenancyDomain.OnboardingCase
	var rowsRaw, issuesRaw, summaryRaw, stepsRaw []byte
	err := row.Scan(
		&c.ID, &c.CaseRef, &c.CustomerName, &c.TargetTenantSlug, &c.Preset, &c.AssignedTo,
		&c.AssignedUserID, &c.Status, &c.StatusReason, &c.CSV.FileName, &c.CSV.Columns,
		&rowsRaw, &issuesRaw, &summaryRaw, &c.ProvisioningID, &stepsRaw,
		&c.StartedAt, &c.FinishedAt, &c.CreatedBy, &c.CreatedAt, &c.UpdatedAt,
	)
	if err != nil {
		return nil, db.MapError(err, "onboarding case not found")
	}
	if err := json.Unmarshal(rowsRaw, &c.CSV.Rows); err != nil {
		return nil, db.MapError(err, "failed to read the roster preview")
	}
	if err := json.Unmarshal(issuesRaw, &c.CSV.Issues); err != nil {
		return nil, db.MapError(err, "failed to read roster issues")
	}
	var summary onboardingSummaryJSON
	if err := json.Unmarshal(summaryRaw, &summary); err != nil {
		return nil, db.MapError(err, "failed to read roster summary")
	}
	c.CSV.Valid, c.CSV.Warnings, c.CSV.Errors = summary.Valid, summary.Warnings, summary.Errors
	if err := json.Unmarshal(stepsRaw, &c.Steps); err != nil {
		return nil, db.MapError(err, "failed to read provisioning steps")
	}
	if c.CSV.Rows == nil {
		c.CSV.Rows = []map[string]string{}
	}
	if c.CSV.Issues == nil {
		c.CSV.Issues = []tenancyDomain.CsvIssue{}
	}
	if c.CSV.Columns == nil {
		c.CSV.Columns = []string{}
	}
	if c.Steps == nil {
		c.Steps = []tenancyDomain.ProvisioningStep{}
	}
	return &c, nil
}

func (r *OnboardingRepo) Create(ctx context.Context, c *tenancyDomain.OnboardingCase) error {
	rows, err := onboardingRowsJSON(c.CSV.Rows)
	if err != nil {
		return db.MapError(err, "failed to encode the roster preview")
	}
	issues, err := onboardingIssuesJSON(c.CSV.Issues)
	if err != nil {
		return db.MapError(err, "failed to encode roster issues")
	}
	summary, err := json.Marshal(onboardingSummaryJSON{Valid: c.CSV.Valid, Warnings: c.CSV.Warnings, Errors: c.CSV.Errors})
	if err != nil {
		return db.MapError(err, "failed to encode the roster summary")
	}
	steps, err := onboardingStepsJSON(c.Steps)
	if err != nil {
		return db.MapError(err, "failed to encode provisioning steps")
	}
	err = r.exec.QueryRow(ctx, `INSERT INTO onboarding_cases(
		id,customer_name,target_tenant_slug,preset,assigned_to,assigned_user_id,status,status_reason,
		csv_file_name,csv_columns,csv_rows,csv_issues,csv_summary,provisioning_id,provisioning_steps,
		provisioning_started_at,provisioning_finished_at,created_by,created_at,updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20)
		RETURNING case_ref`,
		c.ID, c.CustomerName, c.TargetTenantSlug, c.Preset, c.AssignedTo, c.AssignedUserID, c.Status,
		c.StatusReason, c.CSV.FileName, c.CSV.Columns, rows, issues, summary, c.ProvisioningID, steps,
		c.StartedAt, c.FinishedAt, c.CreatedBy, c.CreatedAt, c.UpdatedAt,
	).Scan(&c.CaseRef)
	if err != nil {
		return db.MapError(err, "failed to create the onboarding case")
	}
	return nil
}

func (r *OnboardingRepo) FindByRef(ctx context.Context, caseRef string) (*tenancyDomain.OnboardingCase, error) {
	return scanOnboardingCase(r.exec.QueryRow(ctx,
		`SELECT `+onboardingCaseCols+` FROM onboarding_cases WHERE case_ref=$1`, caseRef))
}

func (r *OnboardingRepo) FindOpenByTarget(ctx context.Context, targetTenantSlug string) (*tenancyDomain.OnboardingCase, error) {
	return scanOnboardingCase(r.exec.QueryRow(ctx,
		`SELECT `+onboardingCaseCols+` FROM onboarding_cases
		 WHERE target_tenant_slug=$1 AND status IN ('queued','running','needs_attention')
		 LIMIT 1`, targetTenantSlug))
}

func (r *OnboardingRepo) List(ctx context.Context, limit int) ([]*tenancyDomain.OnboardingCase, error) {
	rows, err := r.exec.Query(ctx,
		`SELECT `+onboardingCaseCols+` FROM onboarding_cases ORDER BY created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, db.MapError(err, "failed to list onboarding cases")
	}
	defer rows.Close()
	out := []*tenancyDomain.OnboardingCase{}
	for rows.Next() {
		c, serr := scanOnboardingCase(rows)
		if serr != nil {
			return nil, serr
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *OnboardingRepo) AppendEvent(ctx context.Context, e *tenancyDomain.OnboardingEvent) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO onboarding_case_events(
		id,case_id,actor_user_id,actor_label,action,target,reason,scope,created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		e.ID, e.CaseID, e.ActorUserID, e.ActorLabel, e.Action, e.Target, e.Reason, e.Scope, e.CreatedAt)
	if err != nil {
		return db.MapError(err, "failed to append the onboarding case event")
	}
	return nil
}

func (r *OnboardingRepo) ListEvents(ctx context.Context, caseID uuid.UUID) ([]tenancyDomain.OnboardingEvent, error) {
	rows, err := r.exec.Query(ctx, `SELECT id,case_id,actor_user_id,actor_label,action,target,reason,scope,created_at
		FROM onboarding_case_events WHERE case_id=$1 ORDER BY created_at`, caseID)
	if err != nil {
		return nil, db.MapError(err, "failed to list onboarding case events")
	}
	defer rows.Close()
	out := []tenancyDomain.OnboardingEvent{}
	for rows.Next() {
		var e tenancyDomain.OnboardingEvent
		if err := rows.Scan(&e.ID, &e.CaseID, &e.ActorUserID, &e.ActorLabel, &e.Action, &e.Target,
			&e.Reason, &e.Scope, &e.CreatedAt); err != nil {
			return nil, db.MapError(err, "failed to read the onboarding case event")
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

type MembershipBranchRepo struct{ exec db.Executor }

const appendBranchEvent = `
INSERT INTO membership_branch_events(tenant_id,membership_id,branch_id,granted,actor_user_id,occurred_at)
VALUES ($1,$2,$3,$4,$5,$6)`

func (r *MembershipBranchRepo) Grant(
	ctx context.Context, tenantID, membershipID, branchID, actorUserID uuid.UUID, at time.Time,
) error {
	const q = `INSERT INTO membership_branches(tenant_id,membership_id,branch_id) VALUES ($1,$2,$3)
		ON CONFLICT (tenant_id,membership_id,branch_id) DO NOTHING`
	tag, err := r.exec.Exec(ctx, q, tenantID, membershipID, branchID)
	if err == nil && tag.RowsAffected() > 0 {
		_, err = r.exec.Exec(ctx, appendBranchEvent, tenantID, membershipID, branchID, true, actorUserID, at)
	}
	return db.MapError(err, "failed to grant branch access")
}

func (r *MembershipBranchRepo) Revoke(
	ctx context.Context, tenantID, membershipID, branchID, actorUserID uuid.UUID, at time.Time,
) error {
	const q = `DELETE FROM membership_branches WHERE tenant_id=$1 AND membership_id=$2 AND branch_id=$3`
	tag, err := r.exec.Exec(ctx, q, tenantID, membershipID, branchID)
	if err == nil && tag.RowsAffected() > 0 {
		_, err = r.exec.Exec(ctx, appendBranchEvent, tenantID, membershipID, branchID, false, actorUserID, at)
	}
	return db.MapError(err, "failed to revoke branch access")
}

const branchScopeCols = `b.tenant_id,b.id,b.code,b.name,b.status`

func (r *MembershipBranchRepo) GrantsForTenant(
	ctx context.Context, tenantID uuid.UUID,
) ([]tenancyDomain.BranchGrant, error) {
	const q = `SELECT m.id,m.user_id,u.email,u.display_name,m.role,m.status,` + branchScopeCols + `
		FROM membership_branches mb
		JOIN memberships m ON m.tenant_id=mb.tenant_id AND m.id=mb.membership_id
		JOIN users u ON u.id=m.user_id
		JOIN branches b ON b.tenant_id=mb.tenant_id AND b.id=mb.branch_id
		WHERE mb.tenant_id=$1 ORDER BY b.name,mb.membership_id`
	rows, err := r.exec.Query(ctx, q, tenantID)
	if err != nil {
		return nil, db.MapError(err, "failed to list branch grants")
	}
	defer rows.Close()
	var out []tenancyDomain.BranchGrant
	for rows.Next() {
		var g tenancyDomain.BranchGrant
		if err := rows.Scan(
			&g.MembershipID, &g.UserID, &g.Email, &g.DisplayName, &g.Role, &g.Status,
			&g.TenantID, &g.BranchID, &g.BranchCode, &g.BranchName, &g.BranchStatus,
		); err != nil {
			return nil, db.MapError(err, "failed to read branch grant")
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (r *MembershipBranchRepo) ListForMembership(
	ctx context.Context, tenantID, membershipID uuid.UUID,
) ([]tenancyDomain.BranchScope, error) {
	const q = `SELECT ` + branchScopeCols + ` FROM membership_branches mb
		JOIN branches b ON b.tenant_id=mb.tenant_id AND b.id=mb.branch_id
		WHERE mb.tenant_id=$1 AND mb.membership_id=$2 ORDER BY b.name`
	rows, err := r.exec.Query(ctx, q, tenantID, membershipID)
	if err != nil {
		return nil, db.MapError(err, "failed to list branch grants")
	}
	defer rows.Close()
	var out []tenancyDomain.BranchScope
	for rows.Next() {
		var g tenancyDomain.BranchScope
		if err := rows.Scan(&g.TenantID, &g.BranchID, &g.BranchCode, &g.BranchName, &g.BranchStatus); err != nil {
			return nil, db.MapError(err, "failed to read branch grant")
		}
		out = append(out, g)
	}
	return out, rows.Err()
}
