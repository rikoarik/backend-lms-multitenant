// Package postgres provides pgx implementations for the media module. Every
// write runs inside the caller's scoped transaction so RLS applies; only the
// worker claims jobs under explicit platform scope.
package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	mediaApp "github.com/dexotic/dexotic-lms/backend/internal/media/application"
	mediaDomain "github.com/dexotic/dexotic-lms/backend/internal/media/domain"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/apperror"
	"github.com/dexotic/dexotic-lms/backend/internal/shared/db"
)

// Factory binds repositories to a scoped executor.
type Factory struct{}

func NewFactory() *Factory { return &Factory{} }

func (f *Factory) For(exec db.Executor) mediaApp.Repos { return &repos{exec: exec} }

type repos struct{ exec db.Executor }

func (r *repos) Assets() mediaApp.AssetRepo     { return &AssetRepo{exec: r.exec} }
func (r *repos) Uploads() mediaApp.UploadRepo   { return &UploadRepo{exec: r.exec} }
func (r *repos) Variants() mediaApp.VariantRepo { return &VariantRepo{exec: r.exec} }
func (r *repos) Jobs() mediaApp.JobRepo         { return &JobRepo{exec: r.exec} }
func (r *repos) Tokens() mediaApp.TokenRepo     { return &TokenRepo{exec: r.exec} }
func (r *repos) Embed() mediaApp.EmbedRepo      { return &EmbedRepo{exec: r.exec} }

// ---------------------------------------------------------------------------
// Assets
// ---------------------------------------------------------------------------

type AssetRepo struct{ exec db.Executor }

func (r *AssetRepo) LockUploadReservations(ctx context.Context, tenantID uuid.UUID) error {
	_, err := r.exec.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('media:upload-reservation:' || $1::uuid::text, 0))`, tenantID)
	return db.MapError(err, "media reservation lock unavailable")
}

const assetSelect = `
SELECT id, tenant_id, branch_id, name, kind, mime, size_bytes, checksum, state,
       storage_key, error, uploaded_by, created_at, updated_at, ready_at
FROM media_assets`

func scanAsset(row interface {
	Scan(dest ...any) error
}) (*mediaDomain.Asset, error) {
	var a mediaDomain.Asset
	var uploadedBy *uuid.UUID
	if err := row.Scan(
		&a.ID, &a.TenantID, &a.BranchID, &a.Name, &a.Kind, &a.Mime, &a.SizeBytes, &a.Checksum,
		&a.State, &a.StorageKey, &a.Error, &uploadedBy, &a.CreatedAt, &a.UpdatedAt, &a.ReadyAt,
	); err != nil {
		return nil, err
	}
	if uploadedBy != nil {
		a.UploadedBy = *uploadedBy
	}
	return &a, nil
}

func (r *AssetRepo) Create(ctx context.Context, a *mediaDomain.Asset) error {
	_, err := r.exec.Exec(ctx, `
INSERT INTO media_assets (id, tenant_id, branch_id, name, kind, mime, size_bytes, checksum,
  state, storage_key, error, uploaded_by, created_at, updated_at, ready_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)`,
		a.ID, a.TenantID, a.BranchID, a.Name, a.Kind, a.Mime, a.SizeBytes, a.Checksum,
		a.State, a.StorageKey, a.Error, nullUUID(a.UploadedBy), a.CreatedAt, a.UpdatedAt, a.ReadyAt)
	return db.MapError(err, "asset not found")
}

func (r *AssetRepo) Get(ctx context.Context, tenantID, id uuid.UUID) (*mediaDomain.Asset, error) {
	row := r.exec.QueryRow(ctx, assetSelect+` WHERE tenant_id = $1 AND id = $2`, tenantID, id)
	a, err := scanAsset(row)
	if err != nil {
		return nil, db.MapError(err, "asset not found")
	}
	return a, nil
}

func (r *AssetRepo) ListForTenant(ctx context.Context, tenantID uuid.UUID) ([]mediaDomain.Asset, error) {
	rows, err := r.exec.Query(ctx, assetSelect+` WHERE tenant_id = $1 ORDER BY created_at DESC`, tenantID)
	if err != nil {
		return nil, db.MapError(err, "media library unavailable")
	}
	defer rows.Close()
	var out []mediaDomain.Asset
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			return nil, db.MapError(err, "failed to read media library")
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

func (r *AssetRepo) ListByIDs(ctx context.Context, tenantID uuid.UUID, ids []uuid.UUID) ([]mediaDomain.Asset, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := r.exec.Query(ctx, assetSelect+` WHERE tenant_id = $1 AND id = ANY($2)`, tenantID, ids)
	if err != nil {
		return nil, db.MapError(err, "asset not found")
	}
	defer rows.Close()
	var out []mediaDomain.Asset
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

func (r *AssetRepo) Update(ctx context.Context, a *mediaDomain.Asset) error {
	tag, err := r.exec.Exec(ctx, `
UPDATE media_assets SET name=$3, kind=$4, mime=$5, size_bytes=$6, checksum=$7, state=$8,
  storage_key=$9, error=$10, branch_id=$11, updated_at=$12, ready_at=$13
WHERE tenant_id=$1 AND id=$2`,
		a.TenantID, a.ID, a.Name, a.Kind, a.Mime, a.SizeBytes, a.Checksum, a.State,
		a.StorageKey, a.Error, a.BranchID, a.UpdatedAt, a.ReadyAt)
	if err != nil {
		return db.MapError(err, "asset not found")
	}
	if tag.RowsAffected() == 0 {
		return apperror.New(apperror.CodeNotFound, "asset not found")
	}
	return nil
}

func (r *AssetRepo) SumBytes(ctx context.Context, tenantID uuid.UUID) (int64, error) {
	var used int64
	if err := r.exec.QueryRow(ctx, `
SELECT COALESCE(SUM(size_bytes), 0) FROM media_assets
WHERE tenant_id = $1 AND state <> 'archived'`, tenantID).Scan(&used); err != nil {
		return 0, db.MapError(err, "storage usage unavailable")
	}
	return used, nil
}

// ---------------------------------------------------------------------------
// Uploads
// ---------------------------------------------------------------------------

type UploadRepo struct{ exec db.Executor }

func (r *UploadRepo) Create(ctx context.Context, s *mediaDomain.UploadSession) error {
	_, err := r.exec.Exec(ctx, `
INSERT INTO media_uploads (id, tenant_id, asset_id, token_hash, max_bytes, expires_at, created_by, created_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		s.ID, s.TenantID, s.AssetID, s.TokenHash, s.MaxBytes, s.ExpiresAt, nullUUID(s.CreatedBy), s.CreatedAt)
	return db.MapError(err, "upload session not found")
}

func (r *UploadRepo) LockByHash(ctx context.Context, hash string) (*mediaDomain.UploadSession, error) {
	row := r.exec.QueryRow(ctx, `
SELECT id, tenant_id, asset_id, token_hash, max_bytes, expires_at, consumed_at, created_by, created_at
FROM media_uploads WHERE token_hash = $1 FOR UPDATE`, hash)
	var s mediaDomain.UploadSession
	var createdBy *uuid.UUID
	if err := row.Scan(&s.ID, &s.TenantID, &s.AssetID, &s.TokenHash, &s.MaxBytes, &s.ExpiresAt,
		&s.ConsumedAt, &createdBy, &s.CreatedAt); err != nil {
		return nil, db.MapError(err, "upload session not found")
	}
	if createdBy != nil {
		s.CreatedBy = *createdBy
	}
	return &s, nil
}

func (r *UploadRepo) Consume(ctx context.Context, id uuid.UUID, at time.Time) error {
	tag, err := r.exec.Exec(ctx, `
UPDATE media_uploads SET consumed_at = $2 WHERE id = $1 AND consumed_at IS NULL`, id, at)
	if err != nil {
		return db.MapError(err, "upload session not found")
	}
	if tag.RowsAffected() != 1 {
		return apperror.New(apperror.CodeConflict, "upload session already used")
	}
	return nil
}

// ---------------------------------------------------------------------------
// Variants
// ---------------------------------------------------------------------------

type VariantRepo struct{ exec db.Executor }

func (r *VariantRepo) Insert(ctx context.Context, v *mediaDomain.Variant) error {
	_, err := r.exec.Exec(ctx, `
INSERT INTO media_variants (id, tenant_id, asset_id, kind, storage_key, width, height, duration_seconds, created_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		v.ID, v.TenantID, v.AssetID, v.Kind, v.StorageKey, v.Width, v.Height, v.DurationSeconds, v.CreatedAt)
	return db.MapError(err, "variant not found")
}

func (r *VariantRepo) ListForAsset(ctx context.Context, tenantID, assetID uuid.UUID) ([]mediaDomain.Variant, error) {
	rows, err := r.exec.Query(ctx, `
SELECT id, tenant_id, asset_id, kind, storage_key, width, height, duration_seconds, created_at
FROM media_variants WHERE tenant_id = $1 AND asset_id = $2 ORDER BY created_at`, tenantID, assetID)
	if err != nil {
		return nil, db.MapError(err, "variants unavailable")
	}
	defer rows.Close()
	var out []mediaDomain.Variant
	for rows.Next() {
		var v mediaDomain.Variant
		if err := rows.Scan(&v.ID, &v.TenantID, &v.AssetID, &v.Kind, &v.StorageKey, &v.Width,
			&v.Height, &v.DurationSeconds, &v.CreatedAt); err != nil {
			return nil, db.MapError(err, "failed to read variants")
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------------------
// Jobs
// ---------------------------------------------------------------------------

type JobRepo struct{ exec db.Executor }

func (r *JobRepo) Enqueue(ctx context.Context, j *mediaDomain.Job) error {
	_, err := r.exec.Exec(ctx, `
INSERT INTO media_jobs (id, tenant_id, asset_id, kind, status, attempts, last_error, run_after, created_at, updated_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		j.ID, j.TenantID, j.AssetID, j.Kind, j.Status, j.Attempts, j.LastError, j.RunAfter, j.CreatedAt, j.UpdatedAt)
	return db.MapError(err, "job not found")
}

// ClaimNext selects and locks the next due job. It must run under platform
// scope; skip-locked keeps concurrent workers from colliding.
func (r *JobRepo) ClaimNext(ctx context.Context) (*mediaDomain.Job, error) {
	row := r.exec.QueryRow(ctx, `
UPDATE media_jobs SET status = 'running', attempts = attempts + 1, updated_at = now()
WHERE id = (
  SELECT id FROM media_jobs
  WHERE status = 'queued' AND run_after <= now()
  ORDER BY run_after
  FOR UPDATE SKIP LOCKED
  LIMIT 1
)
RETURNING id, tenant_id, asset_id, kind, status, attempts, last_error, run_after, created_at, updated_at`)
	var j mediaDomain.Job
	if err := row.Scan(&j.ID, &j.TenantID, &j.AssetID, &j.Kind, &j.Status, &j.Attempts,
		&j.LastError, &j.RunAfter, &j.CreatedAt, &j.UpdatedAt); err != nil {
		if isNoRows(err) {
			return nil, nil
		}
		return nil, db.MapError(err, "job unavailable")
	}
	return &j, nil
}

func (r *JobRepo) Complete(ctx context.Context, id uuid.UUID) error {
	_, err := r.exec.Exec(ctx, `
UPDATE media_jobs SET status = 'done', last_error = '', updated_at = now() WHERE id = $1`, id)
	return db.MapError(err, "job not found")
}

func (r *JobRepo) Fail(ctx context.Context, id uuid.UUID, message string, retryAt time.Time, terminal bool) error {
	status := "queued"
	if terminal {
		status = "failed"
	}
	_, err := r.exec.Exec(ctx, `
UPDATE media_jobs SET status = $2, last_error = $3, run_after = $4, updated_at = now() WHERE id = $1`,
		id, status, message, retryAt)
	return db.MapError(err, "job not found")
}

// ---------------------------------------------------------------------------
// Playback tokens
// ---------------------------------------------------------------------------

type TokenRepo struct{ exec db.Executor }

func (r *TokenRepo) Create(ctx context.Context, t *mediaDomain.PlaybackToken) error {
	_, err := r.exec.Exec(ctx, `
INSERT INTO media_playback_tokens (id, tenant_id, asset_id, token_hash, purpose, expires_at, created_by, created_at)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
		t.ID, t.TenantID, t.AssetID, t.TokenHash, t.Purpose, t.ExpiresAt, nullUUID(t.CreatedBy), t.CreatedAt)
	return db.MapError(err, "playback token not found")
}

func (r *TokenRepo) GetByHash(ctx context.Context, hash string) (*mediaDomain.PlaybackToken, error) {
	row := r.exec.QueryRow(ctx, `
SELECT id, tenant_id, asset_id, token_hash, purpose, expires_at, created_by, created_at
FROM media_playback_tokens WHERE token_hash = $1`, hash)
	var t mediaDomain.PlaybackToken
	var createdBy *uuid.UUID
	if err := row.Scan(&t.ID, &t.TenantID, &t.AssetID, &t.TokenHash, &t.Purpose, &t.ExpiresAt,
		&createdBy, &t.CreatedAt); err != nil {
		return nil, db.MapError(err, "playback token not found")
	}
	if createdBy != nil {
		t.CreatedBy = *createdBy
	}
	return &t, nil
}

// ---------------------------------------------------------------------------
// Embed hosts
// ---------------------------------------------------------------------------

type EmbedRepo struct{ exec db.Executor }

func (r *EmbedRepo) List(ctx context.Context, tenantID uuid.UUID) ([]mediaDomain.EmbedHost, error) {
	rows, err := r.exec.Query(ctx, `
SELECT tenant_id, host, created_by, created_at FROM media_embed_hosts
WHERE tenant_id = $1 ORDER BY host`, tenantID)
	if err != nil {
		return nil, db.MapError(err, "embed allowlist unavailable")
	}
	defer rows.Close()
	var out []mediaDomain.EmbedHost
	for rows.Next() {
		var h mediaDomain.EmbedHost
		var createdBy *uuid.UUID
		if err := rows.Scan(&h.TenantID, &h.Host, &createdBy, &h.CreatedAt); err != nil {
			return nil, db.MapError(err, "failed to read embed allowlist")
		}
		if createdBy != nil {
			h.CreatedBy = *createdBy
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (r *EmbedRepo) Add(ctx context.Context, h *mediaDomain.EmbedHost) error {
	_, err := r.exec.Exec(ctx, `
INSERT INTO media_embed_hosts (tenant_id, host, created_by, created_at)
VALUES ($1,$2,$3,$4) ON CONFLICT (tenant_id, host) DO NOTHING`,
		h.TenantID, h.Host, nullUUID(h.CreatedBy), h.CreatedAt)
	return db.MapError(err, "embed host not found")
}

func (r *EmbedRepo) Remove(ctx context.Context, tenantID uuid.UUID, host string) error {
	_, err := r.exec.Exec(ctx, `DELETE FROM media_embed_hosts WHERE tenant_id = $1 AND host = $2`, tenantID, host)
	return db.MapError(err, "embed host not found")
}

func nullUUID(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }
