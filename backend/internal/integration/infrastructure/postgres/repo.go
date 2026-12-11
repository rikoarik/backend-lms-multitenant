// Package postgres provides pgx implementations for the WP15 integration
// module. Every read and write runs inside the caller's tenant-scoped
// transaction so RLS applies. Repositories never touch another module's
// tables; cross-module effects go through application ports.
package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	integrationApp "github.com/dexotic/dexotic-lms/backend/internal/integration/application"
	integrationDomain "github.com/dexotic/dexotic-lms/backend/internal/integration/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// Factory binds repositories to a scoped executor.
type Factory struct{}

// NewFactory builds the postgres repository factory.
func NewFactory() *Factory { return &Factory{} }

// For returns repositories bound to exec.
func (f *Factory) For(exec db.Executor) integrationApp.Repos { return &repos{exec: exec} }

type repos struct{ exec db.Executor }

func (r *repos) Credentials() integrationApp.CredentialRepo { return &CredentialRepo{exec: r.exec} }
func (r *repos) Webhooks() integrationApp.WebhookRepo       { return &WebhookRepo{exec: r.exec} }
func (r *repos) CSV() integrationApp.CSVRepo                { return &CSVRepo{exec: r.exec} }
func (r *repos) Automations() integrationApp.AutomationRepo { return &AutomationRepo{exec: r.exec} }

// ---------------------------------------------------------------------------
// Credentials
// ---------------------------------------------------------------------------

// CredentialRepo persists scoped credentials (hash only).
type CredentialRepo struct{ exec db.Executor }

const credentialCols = `id, tenant_id, name, scopes, secret_hash, revoked_at, idempotency_key, created_by, created_at, updated_at`

func scanCredential(row pgx.Row) (*integrationDomain.ServiceCredential, error) {
	var c integrationDomain.ServiceCredential
	if err := row.Scan(&c.ID, &c.TenantID, &c.Name, &c.Scopes, &c.SecretHash,
		&c.RevokedAt, &c.IdempotencyKey, &c.CreatedBy, &c.CreatedAt, &c.UpdatedAt); err != nil {
		return nil, err
	}
	if c.Scopes == nil {
		c.Scopes = []string{}
	}
	return &c, nil
}

// Insert persists a credential hash. Plaintext never reaches this layer.
func (r *CredentialRepo) Insert(ctx context.Context, c *integrationDomain.ServiceCredential) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO service_credentials
		(id, tenant_id, name, scopes, secret_hash, revoked_at, idempotency_key, created_by, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		c.ID, c.TenantID, c.Name, c.Scopes, c.SecretHash, c.RevokedAt,
		c.IdempotencyKey, c.CreatedBy, c.CreatedAt, c.UpdatedAt)
	return db.MapError(err, "credential not found")
}

// FindByIdempotency returns the existing credential for a replayed key.
func (r *CredentialRepo) FindByIdempotency(ctx context.Context, tenantID uuid.UUID, key string) (*integrationDomain.ServiceCredential, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+credentialCols+` FROM service_credentials WHERE tenant_id=$1 AND idempotency_key=$2`,
		tenantID, key)
	c, err := scanCredential(row)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, db.MapError(err, "credential not found")
	}
	return c, nil
}

// List returns credentials oldest first without secret material (hash only).
func (r *CredentialRepo) List(ctx context.Context, tenantID uuid.UUID) ([]integrationDomain.ServiceCredential, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+credentialCols+` FROM service_credentials WHERE tenant_id=$1 ORDER BY created_at ASC`, tenantID)
	if err != nil {
		return nil, db.MapError(err, "credentials not found")
	}
	defer rows.Close()
	out := make([]integrationDomain.ServiceCredential, 0)
	for rows.Next() {
		c, err := scanCredential(rows)
		if err != nil {
			return nil, db.MapError(err, "credential row")
		}
		out = append(out, *c)
	}
	return out, db.MapError(rows.Err(), "credentials")
}

// Get returns one credential in the tenant.
func (r *CredentialRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*integrationDomain.ServiceCredential, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+credentialCols+` FROM service_credentials WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	c, err := scanCredential(row)
	if err != nil {
		return nil, db.MapError(err, "credential not found")
	}
	return c, nil
}

// Revoke marks a credential revoked exactly once.
func (r *CredentialRepo) Revoke(ctx context.Context, tenantID, id uuid.UUID, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `UPDATE service_credentials SET revoked_at=$3, updated_at=$3
		WHERE tenant_id=$1 AND id=$2 AND revoked_at IS NULL`, tenantID, id, at)
	if err != nil {
		return db.MapError(err, "credential not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeConflict, "credential is already revoked")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Webhooks
// ---------------------------------------------------------------------------

// WebhookRepo persists endpoints and append-only deliveries.
type WebhookRepo struct{ exec db.Executor }

const endpointCols = `id, tenant_id, name, url, events, secret_hash, status, idempotency_key, created_at, updated_at`

func scanEndpoint(row pgx.Row) (*integrationDomain.WebhookEndpoint, error) {
	var e integrationDomain.WebhookEndpoint
	if err := row.Scan(&e.ID, &e.TenantID, &e.Name, &e.URL, &e.Events, &e.SecretHash,
		&e.Status, &e.IdempotencyKey, &e.CreatedAt, &e.UpdatedAt); err != nil {
		return nil, err
	}
	if e.Events == nil {
		e.Events = []string{}
	}
	return &e, nil
}

// InsertEndpoint persists an endpoint hash. Plaintext never reaches this layer.
func (r *WebhookRepo) InsertEndpoint(ctx context.Context, e *integrationDomain.WebhookEndpoint) error {
	_, err := r.exec.Exec(ctx, `INSERT INTO webhook_endpoints
		(id, tenant_id, name, url, events, secret_hash, status, idempotency_key, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		e.ID, e.TenantID, e.Name, e.URL, e.Events, e.SecretHash, e.Status, e.IdempotencyKey, e.CreatedAt, e.UpdatedAt)
	return db.MapError(err, "webhook endpoint not found")
}

// FindEndpointByIdempotency returns the existing endpoint for a replayed key.
func (r *WebhookRepo) FindEndpointByIdempotency(ctx context.Context, tenantID uuid.UUID, key string) (*integrationDomain.WebhookEndpoint, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+endpointCols+` FROM webhook_endpoints WHERE tenant_id=$1 AND idempotency_key=$2`, tenantID, key)
	e, err := scanEndpoint(row)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, db.MapError(err, "webhook endpoint not found")
	}
	return e, nil
}

// ListEndpoints returns endpoints oldest first.
func (r *WebhookRepo) ListEndpoints(ctx context.Context, tenantID uuid.UUID) ([]integrationDomain.WebhookEndpoint, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+endpointCols+` FROM webhook_endpoints WHERE tenant_id=$1 ORDER BY created_at ASC`, tenantID)
	if err != nil {
		return nil, db.MapError(err, "webhook endpoints not found")
	}
	defer rows.Close()
	out := make([]integrationDomain.WebhookEndpoint, 0)
	for rows.Next() {
		e, err := scanEndpoint(rows)
		if err != nil {
			return nil, db.MapError(err, "webhook endpoint row")
		}
		out = append(out, *e)
	}
	return out, db.MapError(rows.Err(), "webhook endpoints")
}

// GetEndpoint returns one endpoint in the tenant.
func (r *WebhookRepo) GetEndpoint(ctx context.Context, tenantID, id uuid.UUID) (*integrationDomain.WebhookEndpoint, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+endpointCols+` FROM webhook_endpoints WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	e, err := scanEndpoint(row)
	if err != nil {
		return nil, db.MapError(err, "webhook endpoint not found")
	}
	return e, nil
}

// UpdateEndpoint changes URL, event filter or status.
func (r *WebhookRepo) UpdateEndpoint(ctx context.Context, e *integrationDomain.WebhookEndpoint) error {
	tag, err := r.exec.Exec(ctx, `UPDATE webhook_endpoints
		SET name=$3, url=$4, events=$5, status=$6, updated_at=$7
		WHERE tenant_id=$1 AND id=$2`, e.TenantID, e.ID, e.Name, e.URL, e.Events, e.Status, e.UpdatedAt)
	if err != nil {
		return db.MapError(err, "webhook endpoint not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "webhook endpoint not found")
	}
	return nil
}

const deliveryCols = `id, tenant_id, endpoint_id, event_id, event_type, payload_hash, status, attempt, next_retry_at, last_error, idempotency_key, created_at, updated_at`

func scanDelivery(row pgx.Row) (*integrationDomain.WebhookDelivery, error) {
	var d integrationDomain.WebhookDelivery
	if err := row.Scan(&d.ID, &d.TenantID, &d.EndpointID, &d.EventID, &d.EventType, &d.PayloadHash,
		&d.Status, &d.Attempt, &d.NextRetryAt, &d.LastError, &d.IdempotencyKey, &d.CreatedAt, &d.UpdatedAt); err != nil {
		return nil, err
	}
	return &d, nil
}

// InsertDelivery appends one delivery. A duplicate endpoint+event or
// idempotency key is a no-op returning inserted=false.
func (r *WebhookRepo) InsertDelivery(ctx context.Context, d *integrationDomain.WebhookDelivery) (bool, error) {
	tag, err := r.exec.Exec(ctx, `INSERT INTO webhook_deliveries
		(id, tenant_id, endpoint_id, event_id, event_type, payload_hash, status, attempt, next_retry_at, last_error, idempotency_key, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) ON CONFLICT DO NOTHING`,
		d.ID, d.TenantID, d.EndpointID, d.EventID, d.EventType, d.PayloadHash, d.Status,
		d.Attempt, d.NextRetryAt, d.LastError, d.IdempotencyKey, d.CreatedAt, d.UpdatedAt)
	if err != nil {
		return false, db.MapError(err, "webhook delivery not found")
	}
	return tag.RowsAffected() > 0, nil
}

// ListDeliveries lists deliveries newest first, optionally per endpoint.
func (r *WebhookRepo) ListDeliveries(ctx context.Context, tenantID uuid.UUID, endpointID *uuid.UUID, limit int) ([]integrationDomain.WebhookDelivery, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	query := `SELECT ` + deliveryCols + ` FROM webhook_deliveries WHERE tenant_id=$1`
	args := []any{tenantID}
	if endpointID != nil {
		query += ` AND endpoint_id=$2`
		args = append(args, *endpointID)
	}
	query += ` ORDER BY created_at DESC LIMIT ` + itoa(limit)
	rows, err := r.exec.Query(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err, "webhook deliveries not found")
	}
	defer rows.Close()
	out := make([]integrationDomain.WebhookDelivery, 0)
	for rows.Next() {
		d, err := scanDelivery(rows)
		if err != nil {
			return nil, db.MapError(err, "webhook delivery row")
		}
		out = append(out, *d)
	}
	return out, db.MapError(rows.Err(), "webhook deliveries")
}

// GetDelivery returns one delivery in the tenant.
func (r *WebhookRepo) GetDelivery(ctx context.Context, tenantID, id uuid.UUID) (*integrationDomain.WebhookDelivery, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+deliveryCols+` FROM webhook_deliveries WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	d, err := scanDelivery(row)
	if err != nil {
		return nil, db.MapError(err, "webhook delivery not found")
	}
	return d, nil
}

// UpdateDelivery advances attempt state.
func (r *WebhookRepo) UpdateDelivery(ctx context.Context, d *integrationDomain.WebhookDelivery) error {
	tag, err := r.exec.Exec(ctx, `UPDATE webhook_deliveries
		SET status=$3, attempt=$4, next_retry_at=$5, last_error=$6, updated_at=$7
		WHERE tenant_id=$1 AND id=$2`, d.TenantID, d.ID, d.Status, d.Attempt, d.NextRetryAt, d.LastError, d.UpdatedAt)
	if err != nil {
		return db.MapError(err, "webhook delivery not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "webhook delivery not found")
	}
	return nil
}

// ---------------------------------------------------------------------------
// CSV
// ---------------------------------------------------------------------------

// CSVRepo persists jobs and per-row results.
type CSVRepo struct{ exec db.Executor }

const jobCols = `id, tenant_id, kind, entity, mapping, state, total_rows, valid_rows, invalid_rows, applied_rows, error, idempotency_key, created_by, created_at, updated_at`

func scanJob(row pgx.Row) (*integrationDomain.CSVJob, error) {
	var j integrationDomain.CSVJob
	var mapping []byte
	if err := row.Scan(&j.ID, &j.TenantID, &j.Kind, &j.Entity, &mapping, &j.State,
		&j.TotalRows, &j.ValidRows, &j.InvalidRows, &j.AppliedRows, &j.Error,
		&j.IdempotencyKey, &j.CreatedBy, &j.CreatedAt, &j.UpdatedAt); err != nil {
		return nil, err
	}
	j.Mapping = map[string]string{}
	if len(mapping) > 0 {
		_ = json.Unmarshal(mapping, &j.Mapping)
	}
	if j.Mapping == nil {
		j.Mapping = map[string]string{}
	}
	return &j, nil
}

// InsertJob persists a job draft.
func (r *CSVRepo) InsertJob(ctx context.Context, j *integrationDomain.CSVJob) error {
	mapping, err := json.Marshal(j.Mapping)
	if err != nil {
		return db.MapError(err, "csv mapping")
	}
	if j.Mapping == nil {
		mapping = []byte("{}")
	}
	_, err = r.exec.Exec(ctx, `INSERT INTO csv_jobs
		(id, tenant_id, kind, entity, mapping, state, total_rows, valid_rows, invalid_rows, applied_rows, error, idempotency_key, created_by, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		j.ID, j.TenantID, j.Kind, j.Entity, mapping, j.State, j.TotalRows, j.ValidRows,
		j.InvalidRows, j.AppliedRows, j.Error, j.IdempotencyKey, j.CreatedBy, j.CreatedAt, j.UpdatedAt)
	return db.MapError(err, "csv job not found")
}

// FindJobByIdempotency returns the existing job for a replayed key.
func (r *CSVRepo) FindJobByIdempotency(ctx context.Context, tenantID uuid.UUID, key string) (*integrationDomain.CSVJob, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+jobCols+` FROM csv_jobs WHERE tenant_id=$1 AND idempotency_key=$2`, tenantID, key)
	j, err := scanJob(row)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, db.MapError(err, "csv job not found")
	}
	return j, nil
}

// GetJob returns one job in the tenant.
func (r *CSVRepo) GetJob(ctx context.Context, tenantID, id uuid.UUID) (*integrationDomain.CSVJob, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+jobCols+` FROM csv_jobs WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	j, err := scanJob(row)
	if err != nil {
		return nil, db.MapError(err, "csv job not found")
	}
	return j, nil
}

// UpdateJob persists job state and counts.
func (r *CSVRepo) UpdateJob(ctx context.Context, j *integrationDomain.CSVJob) error {
	mapping, err := json.Marshal(j.Mapping)
	if err != nil {
		return db.MapError(err, "csv mapping")
	}
	tag, err := r.exec.Exec(ctx, `UPDATE csv_jobs
		SET mapping=$3, state=$4, total_rows=$5, valid_rows=$6, invalid_rows=$7, applied_rows=$8, error=$9, updated_at=$10
		WHERE tenant_id=$1 AND id=$2`,
		j.TenantID, j.ID, mapping, j.State, j.TotalRows, j.ValidRows, j.InvalidRows, j.AppliedRows, j.Error, j.UpdatedAt)
	if err != nil {
		return db.MapError(err, "csv job not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "csv job not found")
	}
	return nil
}

// ListJobs lists jobs newest first.
func (r *CSVRepo) ListJobs(ctx context.Context, tenantID uuid.UUID, limit int) ([]integrationDomain.CSVJob, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := r.exec.Query(ctx, `SELECT `+jobCols+` FROM csv_jobs WHERE tenant_id=$1 ORDER BY created_at DESC LIMIT `+itoa(limit), tenantID)
	if err != nil {
		return nil, db.MapError(err, "csv jobs not found")
	}
	defer rows.Close()
	out := make([]integrationDomain.CSVJob, 0)
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, db.MapError(err, "csv job row")
		}
		out = append(out, *j)
	}
	return out, db.MapError(rows.Err(), "csv jobs")
}

// ReplaceRows swaps the per-row preview set for a job.
func (r *CSVRepo) ReplaceRows(ctx context.Context, tenantID, jobID uuid.UUID, rows []integrationDomain.CSVJobRow) error {
	if _, err := r.exec.Exec(ctx, `DELETE FROM csv_job_rows WHERE tenant_id=$1 AND job_id=$2`, tenantID, jobID); err != nil {
		return db.MapError(err, "csv rows not found")
	}
	for i := range rows {
		row := &rows[i]
		data, err := json.Marshal(row.Data)
		if err != nil {
			return db.MapError(err, "csv row data")
		}
		if row.Data == nil {
			data = []byte("{}")
		}
		if _, err := r.exec.Exec(ctx, `INSERT INTO csv_job_rows
			(tenant_id, job_id, row_no, status, error, data) VALUES ($1,$2,$3,$4,$5,$6)`,
			tenantID, jobID, row.RowNo, row.Status, row.Error, data); err != nil {
			return db.MapError(err, "csv row not found")
		}
	}
	return nil
}

// ListRows returns per-row results ordered by row number.
func (r *CSVRepo) ListRows(ctx context.Context, tenantID, jobID uuid.UUID) ([]integrationDomain.CSVJobRow, error) {
	rows, err := r.exec.Query(ctx, `SELECT tenant_id, job_id, row_no, status, error, data
		FROM csv_job_rows WHERE tenant_id=$1 AND job_id=$2 ORDER BY row_no ASC`, tenantID, jobID)
	if err != nil {
		return nil, db.MapError(err, "csv rows not found")
	}
	defer rows.Close()
	out := make([]integrationDomain.CSVJobRow, 0)
	for rows.Next() {
		var row integrationDomain.CSVJobRow
		var data []byte
		if err := rows.Scan(&row.TenantID, &row.JobID, &row.RowNo, &row.Status, &row.Error, &data); err != nil {
			return nil, db.MapError(err, "csv row")
		}
		row.Data = map[string]string{}
		if len(data) > 0 {
			_ = json.Unmarshal(data, &row.Data)
		}
		if row.Data == nil {
			row.Data = map[string]string{}
		}
		out = append(out, row)
	}
	return out, db.MapError(rows.Err(), "csv rows")
}

// UpdateRow persists one row outcome.
func (r *CSVRepo) UpdateRow(ctx context.Context, row *integrationDomain.CSVJobRow) error {
	data, err := json.Marshal(row.Data)
	if err != nil {
		return db.MapError(err, "csv row data")
	}
	tag, err := r.exec.Exec(ctx, `UPDATE csv_job_rows SET status=$3, error=$4, data=$5
		WHERE tenant_id=$1 AND job_id=$2 AND row_no=$6`,
		row.TenantID, row.JobID, row.Status, row.Error, data, row.RowNo)
	if err != nil {
		return db.MapError(err, "csv row not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "csv row not found")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Automations
// ---------------------------------------------------------------------------

// AutomationRepo persists rules and append-only runs.
type AutomationRepo struct{ exec db.Executor }

const ruleCols = `id, tenant_id, template, name, trigger_event, filter, action, enabled, respect_opt_out, idempotency_key, created_at, updated_at`

func scanRule(row pgx.Row) (*integrationDomain.AutomationRule, error) {
	var r integrationDomain.AutomationRule
	var filter []byte
	if err := row.Scan(&r.ID, &r.TenantID, &r.Template, &r.Name, &r.TriggerEvent, &filter,
		&r.Action, &r.Enabled, &r.RespectOptOut, &r.IdempotencyKey, &r.CreatedAt, &r.UpdatedAt); err != nil {
		return nil, err
	}
	r.Filter = map[string]string{}
	if len(filter) > 0 {
		_ = json.Unmarshal(filter, &r.Filter)
	}
	if r.Filter == nil {
		r.Filter = map[string]string{}
	}
	return &r, nil
}

// InsertRule persists a rule draft.
func (r *AutomationRepo) InsertRule(ctx context.Context, rule *integrationDomain.AutomationRule) error {
	filter, err := json.Marshal(rule.Filter)
	if err != nil {
		return db.MapError(err, "automation filter")
	}
	if rule.Filter == nil {
		filter = []byte("{}")
	}
	_, err = r.exec.Exec(ctx, `INSERT INTO automation_rules
		(id, tenant_id, template, name, trigger_event, filter, action, enabled, respect_opt_out, idempotency_key, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`,
		rule.ID, rule.TenantID, rule.Template, rule.Name, rule.TriggerEvent, filter,
		rule.Action, rule.Enabled, rule.RespectOptOut, rule.IdempotencyKey, rule.CreatedAt, rule.UpdatedAt)
	return db.MapError(err, "automation rule not found")
}

// FindRuleByIdempotency returns the existing rule for a replayed key.
func (r *AutomationRepo) FindRuleByIdempotency(ctx context.Context, tenantID uuid.UUID, key string) (*integrationDomain.AutomationRule, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+ruleCols+` FROM automation_rules WHERE tenant_id=$1 AND idempotency_key=$2`, tenantID, key)
	rule, err := scanRule(row)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, db.MapError(err, "automation rule not found")
	}
	return rule, nil
}

// ListRules lists rules oldest first.
func (r *AutomationRepo) ListRules(ctx context.Context, tenantID uuid.UUID) ([]integrationDomain.AutomationRule, error) {
	rows, err := r.exec.Query(ctx, `SELECT `+ruleCols+` FROM automation_rules WHERE tenant_id=$1 ORDER BY created_at ASC`, tenantID)
	if err != nil {
		return nil, db.MapError(err, "automation rules not found")
	}
	defer rows.Close()
	out := make([]integrationDomain.AutomationRule, 0)
	for rows.Next() {
		rule, err := scanRule(rows)
		if err != nil {
			return nil, db.MapError(err, "automation rule row")
		}
		out = append(out, *rule)
	}
	return out, db.MapError(rows.Err(), "automation rules")
}

// GetRule returns one rule in the tenant.
func (r *AutomationRepo) GetRule(ctx context.Context, tenantID, id uuid.UUID) (*integrationDomain.AutomationRule, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+ruleCols+` FROM automation_rules WHERE tenant_id=$1 AND id=$2`, tenantID, id)
	rule, err := scanRule(row)
	if err != nil {
		return nil, db.MapError(err, "automation rule not found")
	}
	return rule, nil
}

// UpdateRule persists rule edits.
func (r *AutomationRepo) UpdateRule(ctx context.Context, rule *integrationDomain.AutomationRule) error {
	filter, err := json.Marshal(rule.Filter)
	if err != nil {
		return db.MapError(err, "automation filter")
	}
	tag, err := r.exec.Exec(ctx, `UPDATE automation_rules
		SET template=$3, name=$4, trigger_event=$5, filter=$6, action=$7, enabled=$8, respect_opt_out=$9, updated_at=$10
		WHERE tenant_id=$1 AND id=$2`,
		rule.TenantID, rule.ID, rule.Template, rule.Name, rule.TriggerEvent, filter,
		rule.Action, rule.Enabled, rule.RespectOptOut, rule.UpdatedAt)
	if err != nil {
		return db.MapError(err, "automation rule not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "automation rule not found")
	}
	return nil
}

const runCols = `id, tenant_id, rule_id, event_id, status, detail, created_at`

func scanRun(row pgx.Row) (*integrationDomain.AutomationRun, error) {
	var run integrationDomain.AutomationRun
	if err := row.Scan(&run.ID, &run.TenantID, &run.RuleID, &run.EventID, &run.Status, &run.Detail, &run.CreatedAt); err != nil {
		return nil, err
	}
	return &run, nil
}

// InsertRun appends one execution. A duplicate rule+event is a no-op
// returning inserted=false.
func (r *AutomationRepo) InsertRun(ctx context.Context, run *integrationDomain.AutomationRun) (bool, error) {
	tag, err := r.exec.Exec(ctx, `INSERT INTO automation_runs
		(id, tenant_id, rule_id, event_id, status, detail, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7) ON CONFLICT DO NOTHING`,
		run.ID, run.TenantID, run.RuleID, run.EventID, run.Status, run.Detail, run.CreatedAt)
	if err != nil {
		return false, db.MapError(err, "automation run not found")
	}
	return tag.RowsAffected() > 0, nil
}

// FindRun returns an existing execution for rule+event.
func (r *AutomationRepo) FindRun(ctx context.Context, tenantID, ruleID uuid.UUID, eventID string) (*integrationDomain.AutomationRun, error) {
	row := r.exec.QueryRow(ctx, `SELECT `+runCols+` FROM automation_runs WHERE tenant_id=$1 AND rule_id=$2 AND event_id=$3`,
		tenantID, ruleID, eventID)
	run, err := scanRun(row)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, db.MapError(err, "automation run not found")
	}
	return run, nil
}

// ListRuns lists executions newest first.
func (r *AutomationRepo) ListRuns(ctx context.Context, tenantID, ruleID uuid.UUID, limit int) ([]integrationDomain.AutomationRun, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	rows, err := r.exec.Query(ctx, `SELECT `+runCols+` FROM automation_runs
		WHERE tenant_id=$1 AND rule_id=$2 ORDER BY created_at DESC LIMIT `+itoa(limit), tenantID, ruleID)
	if err != nil {
		return nil, db.MapError(err, "automation runs not found")
	}
	defer rows.Close()
	out := make([]integrationDomain.AutomationRun, 0)
	for rows.Next() {
		run, err := scanRun(rows)
		if err != nil {
			return nil, db.MapError(err, "automation run row")
		}
		out = append(out, *run)
	}
	return out, db.MapError(rows.Err(), "automation runs")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
