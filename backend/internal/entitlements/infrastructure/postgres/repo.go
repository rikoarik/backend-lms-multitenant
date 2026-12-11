// Package postgres provides pgx implementations for the entitlement and
// platform-catalog module. All writes run inside the caller's scoped
// transaction, so RLS and the immutable plan triggers apply.
package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	entApp "github.com/dexotic/dexotic-lms/backend/internal/entitlements/application"
	entDomain "github.com/dexotic/dexotic-lms/backend/internal/entitlements/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/outbox"
)

const nilUUID = "00000000-0000-0000-0000-000000000000"

func appConflict(msg string) error {
	return apperror.New(apperror.CodeConflict, msg)
}

// Factory binds repositories to a scoped executor.
type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (f *Factory) For(exec db.Executor) entApp.Repos { return &repos{exec: exec} }

type repos struct{ exec db.Executor }

func (r *repos) Modules() entApp.ModuleRepo             { return &ModuleRepo{exec: r.exec} }
func (r *repos) Plans() entApp.PlanRepo                 { return &PlanRepo{exec: r.exec} }
func (r *repos) Subscriptions() entApp.SubscriptionRepo { return &SubscriptionRepo{exec: r.exec} }
func (r *repos) TenantModules() entApp.TenantModuleRepo { return &TenantModuleRepo{exec: r.exec} }
func (r *repos) Branding() entApp.BrandingRepo          { return &BrandingRepo{exec: r.exec} }
func (r *repos) Domains() entApp.DomainRepo             { return &DomainRepo{exec: r.exec} }
func (r *repos) Changes() entApp.ChangeRepo             { return &ChangeRepo{exec: r.exec} }
func (r *repos) Tenants() entApp.TenantDirectory        { return &TenantRepo{exec: r.exec} }
func (r *repos) Outbox() entApp.OutboxPublisher         { return &Publisher{exec: r.exec} }
func (r *repos) Audit() entApp.AuditRepo                { return &AuditRepo{exec: r.exec} }

// ---------------------------------------------------------------------------
// Modules
// ---------------------------------------------------------------------------

type ModuleRepo struct{ exec db.Executor }

const moduleSelect = `
SELECT md.key, md.name, md.category, md.description, md.core, md.status,
       COALESCE(array_agg(mdep.depends_on_key ORDER BY mdep.depends_on_key)
         FILTER (WHERE mdep.depends_on_key IS NOT NULL), '{}')
FROM module_definitions md
LEFT JOIN module_dependencies mdep ON mdep.module_key = md.key`

func (r *ModuleRepo) List(ctx context.Context) ([]entDomain.Module, error) {
	rows, err := r.exec.Query(ctx, moduleSelect+`
GROUP BY md.key, md.name, md.category, md.description, md.core, md.status
ORDER BY md.key`)
	if err != nil {
		return nil, db.MapError(err, "module catalog unavailable")
	}
	defer rows.Close()
	var out []entDomain.Module
	for rows.Next() {
		var m entDomain.Module
		if err := rows.Scan(&m.Key, &m.Name, &m.Category, &m.Description, &m.Core, &m.Status, &m.Dependencies); err != nil {
			return nil, db.MapError(err, "failed to read module catalog")
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *ModuleRepo) Get(ctx context.Context, key string) (*entDomain.Module, error) {
	row := r.exec.QueryRow(ctx, moduleSelect+`
WHERE md.key = $1
GROUP BY md.key, md.name, md.category, md.description, md.core, md.status`, key)
	var m entDomain.Module
	if err := row.Scan(&m.Key, &m.Name, &m.Category, &m.Description, &m.Core, &m.Status, &m.Dependencies); err != nil {
		return nil, db.MapError(err, "module not found")
	}
	return &m, nil
}

func (r *ModuleRepo) Upsert(ctx context.Context, m entDomain.Module) error {
	_, err := r.exec.Exec(ctx, `
INSERT INTO module_definitions(key, name, category, description, core, status, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6, now(), now())
ON CONFLICT (key) DO UPDATE SET
  name = EXCLUDED.name,
  category = EXCLUDED.category,
  description = EXCLUDED.description,
  core = EXCLUDED.core,
  status = EXCLUDED.status,
  updated_at = now()`,
		m.Key, m.Name, m.Category, m.Description, m.Core, string(m.Status))
	if err != nil {
		return db.MapError(err, "failed to save module")
	}
	return nil
}

func (r *ModuleRepo) SetDependencies(ctx context.Context, key string, deps []string) error {
	if _, err := r.exec.Exec(ctx, `DELETE FROM module_dependencies WHERE module_key = $1`, key); err != nil {
		return db.MapError(err, "failed to replace module dependencies")
	}
	for _, dep := range deps {
		if _, err := r.exec.Exec(ctx,
			`INSERT INTO module_dependencies(module_key, depends_on_key) VALUES ($1,$2)`, key, dep); err != nil {
			return db.MapError(err, "failed to save module dependency")
		}
	}
	return nil
}

func (r *ModuleRepo) TenantUsage(ctx context.Context) (map[string][]entApp.TenantRef, error) {
	rows, err := r.exec.Query(ctx, `
SELECT module_key, tenant_id, tenant_name, tenant_slug FROM (
  SELECT pm.module_key, t.id AS tenant_id, t.name AS tenant_name, t.slug::text AS tenant_slug
  FROM tenant_subscriptions s
  JOIN plan_versions pv ON pv.id = s.plan_version_id
  JOIN plan_version_modules pm ON pm.plan_version_id = pv.id
  JOIN tenants t ON t.id = s.tenant_id
  WHERE s.status IN ('trialing','active','past_due')
  UNION
  SELECT tm.module_key, t.id, t.name, t.slug::text
  FROM tenant_modules tm JOIN tenants t ON t.id = tm.tenant_id
  WHERE tm.state = 'enabled'
  UNION
  SELECT md.key, t.id, t.name, t.slug::text
  FROM module_definitions md CROSS JOIN tenants t
  WHERE md.core
) u
ORDER BY module_key, tenant_name`)
	if err != nil {
		return nil, db.MapError(err, "module usage unavailable")
	}
	defer rows.Close()
	out := make(map[string][]entApp.TenantRef)
	seen := make(map[string]map[uuid.UUID]bool)
	for rows.Next() {
		var key string
		var ref entApp.TenantRef
		if err := rows.Scan(&key, &ref.ID, &ref.Name, &ref.Slug); err != nil {
			return nil, db.MapError(err, "failed to read module usage")
		}
		if seen[key] == nil {
			seen[key] = make(map[uuid.UUID]bool)
		}
		if seen[key][ref.ID] {
			continue
		}
		seen[key][ref.ID] = true
		out[key] = append(out[key], ref)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// Plans
// ---------------------------------------------------------------------------

type PlanRepo struct{ exec db.Executor }

const planSelect = `
SELECT id, plan_key::text, plan_name, version, status, currency,
       price_month_minor, price_year_minor, trial_days, effective_at, published_at,
       COALESCE(created_by, '` + nilUUID + `'::uuid), created_at, updated_at
FROM plan_versions`

func (r *PlanRepo) List(ctx context.Context) ([]entDomain.PlanVersion, error) {
	rows, err := r.exec.Query(ctx, planSelect+` ORDER BY plan_key, version DESC`)
	if err != nil {
		return nil, db.MapError(err, "plan catalog unavailable")
	}
	defer rows.Close()
	var plans []entDomain.PlanVersion
	ids := make([]uuid.UUID, 0)
	for rows.Next() {
		p, err := scanPlan(rows)
		if err != nil {
			return nil, err
		}
		plans = append(plans, *p)
		ids = append(ids, p.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err, "failed to read plan catalog")
	}
	if err := loadPlanChildren(ctx, r.exec, ids, plans); err != nil {
		return nil, err
	}
	return plans, nil
}

func (r *PlanRepo) Get(ctx context.Context, id uuid.UUID) (*entDomain.PlanVersion, error) {
	row := r.exec.QueryRow(ctx, planSelect+` WHERE id = $1`, id)
	p, err := scanPlan(row)
	if err != nil {
		return nil, err
	}
	plans := []entDomain.PlanVersion{*p}
	if err := loadPlanChildren(ctx, r.exec, []uuid.UUID{id}, plans); err != nil {
		return nil, err
	}
	return &plans[0], nil
}

func scanPlan(row interface{ Scan(...any) error }) (*entDomain.PlanVersion, error) {
	var p entDomain.PlanVersion
	err := row.Scan(&p.ID, &p.PlanKey, &p.PlanName, &p.Version, &p.Status, &p.Currency,
		&p.PriceMonthMinor, &p.PriceYearMinor, &p.TrialDays, &p.EffectiveAt, &p.PublishedAt,
		&p.CreatedBy, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, db.MapError(err, "plan version not found")
	}
	return &p, nil
}

func loadPlanChildren(ctx context.Context, exec db.Executor, ids []uuid.UUID, plans []entDomain.PlanVersion) error {
	if len(ids) == 0 {
		return nil
	}
	modules := make(map[uuid.UUID][]string)
	rows, err := exec.Query(ctx,
		`SELECT plan_version_id, module_key FROM plan_version_modules WHERE plan_version_id = ANY($1) ORDER BY module_key`, ids)
	if err != nil {
		return db.MapError(err, "failed to read plan modules")
	}
	for rows.Next() {
		var id uuid.UUID
		var key string
		if err := rows.Scan(&id, &key); err != nil {
			rows.Close()
			return db.MapError(err, "failed to read plan modules")
		}
		modules[id] = append(modules[id], key)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return db.MapError(err, "failed to read plan modules")
	}

	limits := make(map[uuid.UUID][]entDomain.PlanLimit)
	lrows, err := exec.Query(ctx,
		`SELECT plan_version_id, key, label, limit_value, unit FROM plan_version_limits WHERE plan_version_id = ANY($1) ORDER BY key`, ids)
	if err != nil {
		return db.MapError(err, "failed to read plan limits")
	}
	for lrows.Next() {
		var id uuid.UUID
		var l entDomain.PlanLimit
		if err := lrows.Scan(&id, &l.Key, &l.Label, &l.Value, &l.Unit); err != nil {
			lrows.Close()
			return db.MapError(err, "failed to read plan limits")
		}
		limits[id] = append(limits[id], l)
	}
	lrows.Close()
	if err := lrows.Err(); err != nil {
		return db.MapError(err, "failed to read plan limits")
	}

	for i := range plans {
		plans[i].Modules = modules[plans[i].ID]
		if plans[i].Modules == nil {
			plans[i].Modules = []string{}
		}
		plans[i].Limits = limits[plans[i].ID]
		if plans[i].Limits == nil {
			plans[i].Limits = []entDomain.PlanLimit{}
		}
	}
	return nil
}

func (r *PlanRepo) Create(ctx context.Context, p *entDomain.PlanVersion) error {
	_, err := r.exec.Exec(ctx, `
INSERT INTO plan_versions(id, plan_key, plan_name, version, status, currency,
  price_month_minor, price_year_minor, trial_days, effective_at, published_at,
  created_by, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,NULLIF($12, '`+nilUUID+`'::uuid),$13,$14)`,
		p.ID, p.PlanKey, p.PlanName, p.Version, string(p.Status), p.Currency,
		p.PriceMonthMinor, p.PriceYearMinor, p.TrialDays, p.EffectiveAt, p.PublishedAt,
		p.CreatedBy, p.CreatedAt, p.UpdatedAt)
	if err != nil {
		return db.MapError(err, "failed to create plan version")
	}
	return r.replaceChildren(ctx, p)
}

func (r *PlanRepo) ReplaceDraft(ctx context.Context, p *entDomain.PlanVersion) error {
	tag, err := r.exec.Exec(ctx, `
UPDATE plan_versions SET
  plan_name = $2, currency = $3, price_month_minor = $4, price_year_minor = $5,
  trial_days = $6, effective_at = $7, updated_at = $8
WHERE id = $1 AND status = 'draft'`,
		p.ID, p.PlanName, p.Currency, p.PriceMonthMinor, p.PriceYearMinor,
		p.TrialDays, p.EffectiveAt, p.UpdatedAt)
	if err != nil {
		return db.MapError(err, "failed to update plan version")
	}
	if tag.RowsAffected() == 0 {
		return appConflict("only a draft plan version can be edited")
	}
	if _, err := r.exec.Exec(ctx, `DELETE FROM plan_version_modules WHERE plan_version_id = $1`, p.ID); err != nil {
		return db.MapError(err, "failed to replace plan modules")
	}
	if _, err := r.exec.Exec(ctx, `DELETE FROM plan_version_limits WHERE plan_version_id = $1`, p.ID); err != nil {
		return db.MapError(err, "failed to replace plan limits")
	}
	return r.replaceChildren(ctx, p)
}

func (r *PlanRepo) replaceChildren(ctx context.Context, p *entDomain.PlanVersion) error {
	for _, key := range p.Modules {
		if _, err := r.exec.Exec(ctx,
			`INSERT INTO plan_version_modules(plan_version_id, module_key) VALUES ($1,$2)`, p.ID, key); err != nil {
			return db.MapError(err, "failed to save plan module")
		}
	}
	for _, l := range p.Limits {
		if _, err := r.exec.Exec(ctx, `
INSERT INTO plan_version_limits(plan_version_id, key, label, limit_value, unit)
VALUES ($1,$2,$3,$4,$5)`, p.ID, l.Key, l.Label, l.Value, l.Unit); err != nil {
			return db.MapError(err, "failed to save plan limit")
		}
	}
	return nil
}

func (r *PlanRepo) Publish(ctx context.Context, id uuid.UUID, at time.Time) error {
	tag, err := r.exec.Exec(ctx,
		`UPDATE plan_versions SET status='published', published_at=$2, updated_at=$2 WHERE id=$1 AND status='draft'`,
		id, at)
	if err != nil {
		return db.MapError(err, "failed to publish plan version")
	}
	if tag.RowsAffected() == 0 {
		return appConflict("only a draft plan version can be published")
	}
	return nil
}

func (r *PlanRepo) MaxVersion(ctx context.Context, planKey string) (int, error) {
	var max int
	if err := r.exec.QueryRow(ctx,
		`SELECT COALESCE(MAX(version), 0) FROM plan_versions WHERE plan_key = $1`, planKey).Scan(&max); err != nil {
		return 0, db.MapError(err, "failed to read plan version")
	}
	return max, nil
}

func (r *PlanRepo) CountPublishedUsing(ctx context.Context, moduleKey string) (int, error) {
	var count int
	if err := r.exec.QueryRow(ctx, `
SELECT COUNT(DISTINCT pm.plan_version_id)
FROM plan_version_modules pm
JOIN plan_versions pv ON pv.id = pm.plan_version_id
WHERE pm.module_key = $1 AND pv.status = 'published'`, moduleKey).Scan(&count); err != nil {
		return 0, db.MapError(err, "failed to read plan usage")
	}
	return count, nil
}

// ---------------------------------------------------------------------------
// Subscriptions
// ---------------------------------------------------------------------------

type SubscriptionRepo struct{ exec db.Executor }

func (r *SubscriptionRepo) LockAssignment(ctx context.Context, tenantID uuid.UUID) error {
	// The lock also serializes first assignments, before a subscription row exists.
	_, err := r.exec.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('entitlements:subscription:' || $1::uuid::text, 0))`, tenantID)
	return db.MapError(err, "subscription assignment lock unavailable")
}

const subscriptionSelect = `
SELECT id, tenant_id, plan_version_id, status, trial_started_at, trial_ends_at,
       current_period_start, current_period_end, cancel_at_period_end, created_at, updated_at
FROM tenant_subscriptions`

func (r *SubscriptionRepo) GetByTenant(ctx context.Context, tenantID uuid.UUID) (*entDomain.Subscription, error) {
	var s entDomain.Subscription
	err := r.exec.QueryRow(ctx, subscriptionSelect+` WHERE tenant_id = $1`, tenantID).Scan(
		&s.ID, &s.TenantID, &s.PlanVersionID, &s.Status, &s.TrialStartedAt, &s.TrialEndsAt,
		&s.CurrentPeriodStart, &s.CurrentPeriodEnd, &s.CancelAtPeriodEnd, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		return nil, db.MapError(err, "subscription not found")
	}
	return &s, nil
}

func (r *SubscriptionRepo) Upsert(ctx context.Context, s *entDomain.Subscription) error {
	return r.exec.QueryRow(ctx, `
INSERT INTO tenant_subscriptions(id, tenant_id, plan_version_id, status,
  trial_started_at, trial_ends_at, current_period_start, current_period_end,
  cancel_at_period_end, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
ON CONFLICT (tenant_id) DO UPDATE SET
  plan_version_id = EXCLUDED.plan_version_id,
  status = EXCLUDED.status,
  trial_started_at = EXCLUDED.trial_started_at,
  trial_ends_at = EXCLUDED.trial_ends_at,
  current_period_start = EXCLUDED.current_period_start,
  current_period_end = EXCLUDED.current_period_end,
  cancel_at_period_end = EXCLUDED.cancel_at_period_end,
  updated_at = EXCLUDED.updated_at
RETURNING id, created_at`,
		s.ID, s.TenantID, s.PlanVersionID, string(s.Status), s.TrialStartedAt, s.TrialEndsAt,
		s.CurrentPeriodStart, s.CurrentPeriodEnd, s.CancelAtPeriodEnd, s.CreatedAt, s.UpdatedAt,
	).Scan(&s.ID, &s.CreatedAt)
}

// ---------------------------------------------------------------------------
// Tenant modules
// ---------------------------------------------------------------------------

type TenantModuleRepo struct{ exec db.Executor }

const tenantModuleSelect = `
SELECT id, tenant_id, module_key, state, source, COALESCE(activated_by, '` + nilUUID + `'::uuid),
       activated_at, deactivated_at, reason, updated_at
FROM tenant_modules`

func (r *TenantModuleRepo) ListForTenant(ctx context.Context, tenantID uuid.UUID) ([]entDomain.TenantModule, error) {
	rows, err := r.exec.Query(ctx, tenantModuleSelect+` WHERE tenant_id = $1 ORDER BY module_key`, tenantID)
	if err != nil {
		return nil, db.MapError(err, "module activations unavailable")
	}
	defer rows.Close()
	var out []entDomain.TenantModule
	for rows.Next() {
		var m entDomain.TenantModule
		if err := rows.Scan(&m.ID, &m.TenantID, &m.ModuleKey, &m.State, &m.Source, &m.ActivatedBy,
			&m.ActivatedAt, &m.DeactivatedAt, &m.Reason, &m.UpdatedAt); err != nil {
			return nil, db.MapError(err, "failed to read module activations")
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (r *TenantModuleRepo) GetForTenant(ctx context.Context, tenantID uuid.UUID, key string) (*entDomain.TenantModule, error) {
	var m entDomain.TenantModule
	err := r.exec.QueryRow(ctx, tenantModuleSelect+` WHERE tenant_id = $1 AND module_key = $2`, tenantID, key).Scan(
		&m.ID, &m.TenantID, &m.ModuleKey, &m.State, &m.Source, &m.ActivatedBy,
		&m.ActivatedAt, &m.DeactivatedAt, &m.Reason, &m.UpdatedAt)
	if err != nil {
		return nil, db.MapError(err, "module activation not found")
	}
	return &m, nil
}

func (r *TenantModuleRepo) Upsert(ctx context.Context, m *entDomain.TenantModule) error {
	return r.exec.QueryRow(ctx, `
INSERT INTO tenant_modules(id, tenant_id, module_key, state, source, activated_by,
  activated_at, deactivated_at, reason, updated_at)
VALUES ($1,$2,$3,$4,$5,NULLIF($6, '`+nilUUID+`'::uuid),$7,$8,$9,$10)
ON CONFLICT (tenant_id, module_key) DO UPDATE SET
  state = EXCLUDED.state,
  source = EXCLUDED.source,
  activated_by = COALESCE(EXCLUDED.activated_by, tenant_modules.activated_by),
  activated_at = COALESCE(tenant_modules.activated_at, EXCLUDED.activated_at),
  deactivated_at = EXCLUDED.deactivated_at,
  reason = EXCLUDED.reason,
  updated_at = EXCLUDED.updated_at
RETURNING id`,
		m.ID, m.TenantID, m.ModuleKey, string(m.State), m.Source, m.ActivatedBy,
		m.ActivatedAt, m.DeactivatedAt, m.Reason, m.UpdatedAt).Scan(&m.ID)
}

// ---------------------------------------------------------------------------
// Branding
// ---------------------------------------------------------------------------

type BrandingRepo struct{ exec db.Executor }

func (r *BrandingRepo) Get(ctx context.Context, tenantID uuid.UUID) (*entDomain.Branding, error) {
	var b entDomain.Branding
	var terms []byte
	err := r.exec.QueryRow(ctx, `
SELECT tenant_id, accent, on_accent, terminology, locale, time_zone, product_name,
       COALESCE(updated_by, '`+nilUUID+`'::uuid), updated_at
FROM tenant_branding WHERE tenant_id = $1`, tenantID).Scan(
		&b.TenantID, &b.Accent, &b.OnAccent, &terms, &b.Locale, &b.TimeZone, &b.ProductName,
		&b.UpdatedBy, &b.UpdatedAt)
	if err != nil {
		return nil, db.MapError(err, "branding not found")
	}
	if len(terms) > 0 {
		if err := json.Unmarshal(terms, &b.Terminology); err != nil {
			return nil, db.MapError(err, "failed to read branding terminology")
		}
	}
	if b.Terminology == nil {
		b.Terminology = map[string]string{}
	}
	return &b, nil
}

func (r *BrandingRepo) Upsert(ctx context.Context, b *entDomain.Branding) error {
	terms, err := json.Marshal(b.Terminology)
	if err != nil {
		return db.MapError(err, "failed to encode branding terminology")
	}
	_, err = r.exec.Exec(ctx, `
INSERT INTO tenant_branding(tenant_id, accent, on_accent, terminology, locale, time_zone,
  product_name, updated_by, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,NULLIF($8, '`+nilUUID+`'::uuid),$9)
ON CONFLICT (tenant_id) DO UPDATE SET
  accent = EXCLUDED.accent,
  on_accent = EXCLUDED.on_accent,
  terminology = EXCLUDED.terminology,
  locale = EXCLUDED.locale,
  time_zone = EXCLUDED.time_zone,
  product_name = EXCLUDED.product_name,
  updated_by = EXCLUDED.updated_by,
  updated_at = EXCLUDED.updated_at`,
		b.TenantID, b.Accent, b.OnAccent, terms, b.Locale, b.TimeZone, b.ProductName, b.UpdatedBy, b.UpdatedAt)
	if err != nil {
		return db.MapError(err, "failed to save branding")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Custom domains
// ---------------------------------------------------------------------------

type DomainRepo struct{ exec db.Executor }

const domainSelect = `
SELECT id, tenant_id, host::text, verified, verification_token, checked_at, last_error,
       COALESCE(requested_by, '` + nilUUID + `'::uuid), created_at
FROM tenant_domains`

func (r *DomainRepo) ListForTenant(ctx context.Context, tenantID uuid.UUID) ([]entDomain.CustomDomain, error) {
	rows, err := r.exec.Query(ctx, domainSelect+` WHERE tenant_id = $1 ORDER BY created_at`, tenantID)
	if err != nil {
		return nil, db.MapError(err, "domains unavailable")
	}
	defer rows.Close()
	var out []entDomain.CustomDomain
	for rows.Next() {
		d, err := scanDomain(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}

func (r *DomainRepo) GetForTenant(ctx context.Context, tenantID, id uuid.UUID) (*entDomain.CustomDomain, error) {
	return scanDomain(r.exec.QueryRow(ctx, domainSelect+` WHERE tenant_id = $1 AND id = $2`, tenantID, id))
}

func (r *DomainRepo) FindByHost(ctx context.Context, host string) (*entDomain.CustomDomain, error) {
	return scanDomain(r.exec.QueryRow(ctx, domainSelect+` WHERE host = $1`, host))
}

func scanDomain(row interface{ Scan(...any) error }) (*entDomain.CustomDomain, error) {
	var d entDomain.CustomDomain
	err := row.Scan(&d.ID, &d.TenantID, &d.Host, &d.Verified, &d.VerificationToken,
		&d.CheckedAt, &d.LastError, &d.RequestedBy, &d.CreatedAt)
	if err != nil {
		return nil, db.MapError(err, "domain not found")
	}
	return &d, nil
}

func (r *DomainRepo) Create(ctx context.Context, d *entDomain.CustomDomain) error {
	_, err := r.exec.Exec(ctx, `
INSERT INTO tenant_domains(id, tenant_id, host, verified, verification_token, requested_by, created_at)
VALUES ($1,$2,$3,$4,$5,NULLIF($6, '`+nilUUID+`'::uuid),$7)`,
		d.ID, d.TenantID, d.Host, d.Verified, d.VerificationToken, d.RequestedBy, d.CreatedAt)
	if err != nil {
		return db.MapError(err, "failed to request domain")
	}
	return nil
}

func (r *DomainRepo) UpdateVerification(ctx context.Context, d *entDomain.CustomDomain) error {
	_, err := r.exec.Exec(ctx, `
UPDATE tenant_domains SET verified = $2, checked_at = $3, last_error = $4
WHERE tenant_id = $5 AND id = $1`,
		d.ID, d.Verified, d.CheckedAt, d.LastError, d.TenantID)
	if err != nil {
		return db.MapError(err, "failed to update domain")
	}
	return nil
}

func (r *DomainRepo) DeleteForTenant(ctx context.Context, tenantID, id uuid.UUID) error {
	tag, err := r.exec.Exec(ctx, `DELETE FROM tenant_domains WHERE tenant_id = $1 AND id = $2`, tenantID, id)
	if err != nil {
		return db.MapError(err, "failed to remove domain")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "domain not found")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Change log
// ---------------------------------------------------------------------------

type ChangeRepo struct{ exec db.Executor }

func (r *ChangeRepo) Append(ctx context.Context, c *entDomain.TenantChange) error {
	detail := c.Detail
	if detail == nil {
		detail = map[string]any{}
	}
	raw, err := json.Marshal(detail)
	if err != nil {
		return db.MapError(err, "failed to encode change detail")
	}
	_, err = r.exec.Exec(ctx, `
INSERT INTO tenant_change_log(id, tenant_id, area, action, target, actor_user_id, reason, detail, created_at)
VALUES ($1,$2,$3,$4,$5,NULLIF($6, '`+nilUUID+`'::uuid),$7,$8,$9)`,
		c.ID, c.TenantID, c.Area, c.Action, c.Target, c.ActorUserID, c.Reason, raw, c.CreatedAt)
	if err != nil {
		return db.MapError(err, "failed to record tenant change")
	}
	return nil
}

func (r *ChangeRepo) ListForTenant(ctx context.Context, tenantID uuid.UUID, limit int) ([]entDomain.TenantChange, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.exec.Query(ctx, `
SELECT id, tenant_id, area, action, target, COALESCE(actor_user_id, '`+nilUUID+`'::uuid),
       reason, detail, created_at
FROM tenant_change_log WHERE tenant_id = $1 ORDER BY created_at DESC LIMIT $2`, tenantID, limit)
	if err != nil {
		return nil, db.MapError(err, "change log unavailable")
	}
	defer rows.Close()
	var out []entDomain.TenantChange
	for rows.Next() {
		var c entDomain.TenantChange
		var raw []byte
		if err := rows.Scan(&c.ID, &c.TenantID, &c.Area, &c.Action, &c.Target, &c.ActorUserID,
			&c.Reason, &raw, &c.CreatedAt); err != nil {
			return nil, db.MapError(err, "failed to read change log")
		}
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &c.Detail)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// Tenant directory projection and platform audit
// ---------------------------------------------------------------------------

type TenantRepo struct{ exec db.Executor }

func (r *TenantRepo) Name(ctx context.Context, tenantID uuid.UUID) (string, error) {
	var name string
	if err := r.exec.QueryRow(ctx, `SELECT name FROM tenants WHERE id = $1`, tenantID).Scan(&name); err != nil {
		return "", db.MapError(err, "tenant not found")
	}
	return name, nil
}

func (r *TenantRepo) List(ctx context.Context) ([]entApp.TenantRef, error) {
	rows, err := r.exec.Query(ctx, `SELECT id, name, slug::text FROM tenants ORDER BY name`)
	if err != nil {
		return nil, db.MapError(err, "tenant list unavailable")
	}
	defer rows.Close()
	var out []entApp.TenantRef
	for rows.Next() {
		var t entApp.TenantRef
		if err := rows.Scan(&t.ID, &t.Name, &t.Slug); err != nil {
			return nil, db.MapError(err, "failed to read tenants")
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

type AuditRepo struct{ exec db.Executor }

func (r *AuditRepo) Append(ctx context.Context, actorID uuid.UUID, action, targetType, targetID string, tenantID *uuid.UUID, reason, correlationID string) error {
	_, err := r.exec.Exec(ctx, `
INSERT INTO platform_audit(actor_user_id, action, target_type, target_id, tenant_id, reason, correlation_id)
VALUES (NULLIF($1, '`+nilUUID+`'::uuid), $2, $3, $4, $5, $6, $7)`,
		actorID, action, targetType, targetID, tenantID, reason, correlationID)
	if err != nil {
		return db.MapError(err, "failed to record platform audit")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Outbox
// ---------------------------------------------------------------------------

type Publisher struct{ exec db.Executor }

func (p *Publisher) appendEvent(ctx context.Context, e outbox.Event) error {
	raw, err := json.Marshal(e.Payload)
	if err != nil {
		return db.MapError(err, "failed to encode outbox payload")
	}
	var tenant any
	if e.TenantID != nil {
		tenant = *e.TenantID
	}
	if _, err := p.exec.Exec(ctx, `
INSERT INTO outbox(event_id, event_type, schema_version, tenant_id, aggregate_id,
  aggregate_version, occurred_at, actor_ref, correlation_id, payload)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		e.EventID, e.EventType, e.SchemaVersion, tenant, e.AggregateID, e.AggregateVer,
		e.OccurredAt, e.ActorRef, e.CorrelationID, string(raw)); err != nil {
		return db.MapError(err, "failed to append outbox event")
	}
	return nil
}

func (p *Publisher) PublishModuleChanged(ctx context.Context, tenantID uuid.UUID, moduleKey, action, actorRef, correlationID string) error {
	tid := tenantID
	return p.appendEvent(ctx, outbox.New("tenant.module.changed", 1, &tid, tenantID.String(), 1, actorRef, correlationID,
		map[string]any{"moduleKey": moduleKey, "action": action}))
}

func (p *Publisher) PublishSubscriptionAssigned(ctx context.Context, tenantID, planVersionID uuid.UUID, status, actorRef, correlationID string) error {
	tid := tenantID
	return p.appendEvent(ctx, outbox.New("tenant.subscription.assigned", 1, &tid, tenantID.String(), 1, actorRef, correlationID,
		map[string]any{"planVersionId": planVersionID.String(), "status": status}))
}

func (p *Publisher) PublishBrandingUpdated(ctx context.Context, tenantID uuid.UUID, actorRef, correlationID string) error {
	tid := tenantID
	return p.appendEvent(ctx, outbox.New("tenant.branding.updated", 1, &tid, tenantID.String(), 1, actorRef, correlationID,
		map[string]any{}))
}

func (p *Publisher) PublishDomainChanged(ctx context.Context, tenantID, domainID uuid.UUID, host, action, actorRef, correlationID string) error {
	tid := tenantID
	return p.appendEvent(ctx, outbox.New("tenant.domain.changed", 1, &tid, domainID.String(), 1, actorRef, correlationID,
		map[string]any{"host": host, "action": action}))
}
