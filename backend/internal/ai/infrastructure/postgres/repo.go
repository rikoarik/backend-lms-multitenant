// Package postgres provides pgx implementations for the AI module. Every write
// runs inside the caller's tenant-scoped transaction so RLS applies.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	aiApp "github.com/dexotic/dexotic-lms/backend/internal/ai/application"
	aiDomain "github.com/dexotic/dexotic-lms/backend/internal/ai/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// Factory binds repositories to a scoped executor.
type Factory struct{}

// NewFactory builds the postgres repository factory.
func NewFactory() *Factory { return &Factory{} }

// For returns repositories bound to exec.
func (f *Factory) For(exec db.Executor) aiApp.Repos { return &repos{exec: exec} }

type repos struct{ exec db.Executor }

func (r *repos) Policies() aiApp.PolicyRepo    { return policyRepo{exec: r.exec} }
func (r *repos) Usage() aiApp.UsageRepo        { return usageRepo{exec: r.exec} }
func (r *repos) Citations() aiApp.CitationRepo { return citationRepo{exec: r.exec} }
func (r *repos) Feedback() aiApp.FeedbackRepo  { return feedbackRepo{exec: r.exec} }

const policyColumns = `id, tenant_id, enabled, allowed_models, default_model,
  retention_days, tutor_instructions, authoring_instructions, updated_by,
  created_at, updated_at`

type policyRepo struct{ exec db.Executor }

func (r policyRepo) Get(ctx context.Context, tenantID uuid.UUID) (*aiDomain.Policy, error) {
	policy, err := scanPolicy(r.exec.QueryRow(ctx, `SELECT `+policyColumns+` FROM ai_policies WHERE tenant_id=$1`, tenantID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, db.MapError(err, "AI policy not found")
	}
	return &policy, nil
}

func scanPolicy(row pgx.Row) (aiDomain.Policy, error) {
	var policy aiDomain.Policy
	var raw []byte
	var updatedBy *uuid.UUID
	err := row.Scan(
		&policy.ID, &policy.TenantID, &policy.Enabled, &raw, &policy.DefaultModel,
		&policy.RetentionDays, &policy.TutorInstructions, &policy.AuthoringInstructions,
		&updatedBy, &policy.CreatedAt, &policy.UpdatedAt,
	)
	if err != nil {
		return aiDomain.Policy{}, err
	}
	policy.UpdatedBy = updatedBy
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &policy.AllowedModels); err != nil {
			return aiDomain.Policy{}, err
		}
	}
	if policy.AllowedModels == nil {
		policy.AllowedModels = []string{}
	}
	return policy, nil
}

func (r policyRepo) Upsert(ctx context.Context, p *aiDomain.Policy) error {
	models, err := json.Marshal(p.AllowedModels)
	if err != nil {
		return db.MapError(err, "AI policy allowlist is malformed")
	}
	_, err = r.exec.Exec(ctx, `
INSERT INTO ai_policies (
  id, tenant_id, enabled, allowed_models, default_model, retention_days,
  tutor_instructions, authoring_instructions, updated_by, created_at, updated_at
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
ON CONFLICT (tenant_id) DO UPDATE SET
  enabled=EXCLUDED.enabled,
  allowed_models=EXCLUDED.allowed_models,
  default_model=EXCLUDED.default_model,
  retention_days=EXCLUDED.retention_days,
  tutor_instructions=EXCLUDED.tutor_instructions,
  authoring_instructions=EXCLUDED.authoring_instructions,
  updated_by=EXCLUDED.updated_by,
  updated_at=EXCLUDED.updated_at`,
		p.ID, p.TenantID, p.Enabled, models, p.DefaultModel, p.RetentionDays,
		p.TutorInstructions, p.AuthoringInstructions, p.UpdatedBy, p.CreatedAt, p.UpdatedAt)
	return db.MapError(err, "AI policy not found")
}

func (r policyRepo) UpdateRetention(ctx context.Context, p aiDomain.Policy) (aiDomain.Policy, error) {
	models, err := json.Marshal(p.AllowedModels)
	if err != nil {
		return aiDomain.Policy{}, db.MapError(err, "AI policy allowlist is malformed")
	}
	policy, err := scanPolicy(r.exec.QueryRow(ctx, `
INSERT INTO ai_policies (
  id, tenant_id, enabled, allowed_models, default_model, retention_days,
  tutor_instructions, authoring_instructions, updated_by, created_at, updated_at
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
ON CONFLICT (tenant_id) DO UPDATE SET
  retention_days=EXCLUDED.retention_days,
  updated_by=EXCLUDED.updated_by,
  updated_at=EXCLUDED.updated_at
RETURNING `+policyColumns, p.ID, p.TenantID, p.Enabled, models, p.DefaultModel,
		p.RetentionDays, p.TutorInstructions, p.AuthoringInstructions, p.UpdatedBy, p.CreatedAt, p.UpdatedAt))
	if err != nil {
		return aiDomain.Policy{}, db.MapError(err, "AI retention could not be saved")
	}
	return policy, nil
}

type usageRepo struct{ exec db.Executor }

func (r usageRepo) Insert(ctx context.Context, e *aiDomain.UsageEvent) error {
	_, err := r.exec.Exec(ctx, `
INSERT INTO ai_usage_events (
  id, tenant_id, user_id, feature, model, status, input_tokens, output_tokens,
  correlation_id, created_at
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		e.ID, e.TenantID, e.UserID, e.Feature, e.Model, e.Status,
		e.InputTokens, e.OutputTokens, e.CorrelationID, e.CreatedAt)
	return db.MapError(err, "usage event not found")
}

func (r usageRepo) Summary(ctx context.Context, tenantID uuid.UUID, from, to time.Time) (aiApp.UsageSummary, error) {
	rows, err := r.exec.Query(ctx, `
SELECT feature, status, count(*)
FROM ai_usage_events
WHERE tenant_id=$1 AND created_at >= $2 AND created_at < $3
GROUP BY feature, status`, tenantID, from, to)
	if err != nil {
		return aiApp.UsageSummary{}, db.MapError(err, "usage summary not found")
	}
	defer rows.Close()
	out := aiApp.UsageSummary{ByFeature: map[string]int{}}
	for rows.Next() {
		var feature, status string
		var count int
		if err := rows.Scan(&feature, &status, &count); err != nil {
			return aiApp.UsageSummary{}, db.MapError(err, "usage summary not found")
		}
		switch status {
		case aiDomain.UsageSucceeded:
			out.Succeeded += count
			out.ByFeature[feature] += count
		case aiDomain.UsageRefused:
			out.Refused += count
		}
	}
	if err := rows.Err(); err != nil {
		return aiApp.UsageSummary{}, db.MapError(err, "usage summary not found")
	}
	return out, nil
}

func (r usageRepo) GetForUser(ctx context.Context, tenantID, userID, id uuid.UUID) (*aiDomain.UsageEvent, error) {
	row := r.exec.QueryRow(ctx, `
SELECT id, tenant_id, user_id, feature, model, status, input_tokens,
  output_tokens, correlation_id, created_at
FROM ai_usage_events
WHERE tenant_id=$1 AND user_id=$2 AND id=$3`, tenantID, userID, id)
	var event aiDomain.UsageEvent
	err := row.Scan(
		&event.ID, &event.TenantID, &event.UserID, &event.Feature, &event.Model,
		&event.Status, &event.InputTokens, &event.OutputTokens, &event.CorrelationID,
		&event.CreatedAt,
	)
	if err != nil {
		return nil, db.MapError(err, "usage event not found")
	}
	return &event, nil
}

type citationRepo struct{ exec db.Executor }

func (r citationRepo) InsertMany(ctx context.Context, tenantID uuid.UUID, citations []aiDomain.Citation) error {
	for _, citation := range citations {
		if citation.TenantID != tenantID {
			return db.MapError(errors.New("cross-tenant citation"), "citation not found")
		}
		_, err := r.exec.Exec(ctx, `
INSERT INTO ai_citations (
  id, tenant_id, usage_event_id, course_id, chunk_ref, source_title,
  source_locator, quote, created_at
) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
			citation.ID, citation.TenantID, citation.UsageEventID, citation.CourseID,
			citation.ChunkRef, citation.SourceTitle, citation.SourceLocator,
			citation.Quote, citation.CreatedAt)
		if err != nil {
			return db.MapError(err, "citation not found")
		}
	}
	return nil
}

func (r citationRepo) ListForEvent(ctx context.Context, tenantID, usageEventID uuid.UUID) ([]aiDomain.Citation, error) {
	rows, err := r.exec.Query(ctx, `
SELECT id, tenant_id, usage_event_id, course_id, chunk_ref, source_title,
  source_locator, quote, created_at
FROM ai_citations
WHERE tenant_id=$1 AND usage_event_id=$2
ORDER BY created_at, id`, tenantID, usageEventID)
	if err != nil {
		return nil, db.MapError(err, "citations not found")
	}
	defer rows.Close()
	var out []aiDomain.Citation
	for rows.Next() {
		var citation aiDomain.Citation
		if err := rows.Scan(
			&citation.ID, &citation.TenantID, &citation.UsageEventID, &citation.CourseID,
			&citation.ChunkRef, &citation.SourceTitle, &citation.SourceLocator,
			&citation.Quote, &citation.CreatedAt,
		); err != nil {
			return nil, db.MapError(err, "citations not found")
		}
		out = append(out, citation)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err, "citations not found")
	}
	return out, nil
}

type feedbackRepo struct{ exec db.Executor }

func (r feedbackRepo) Insert(ctx context.Context, f *aiDomain.Feedback) error {
	_, err := r.exec.Exec(ctx, `
INSERT INTO ai_feedback (
  id, tenant_id, usage_event_id, user_id, helpful, comment, created_at
) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		f.ID, f.TenantID, f.UsageEventID, f.UserID, f.Helpful, f.Comment, f.CreatedAt)
	return db.MapError(err, "feedback not found")
}
