-- +goose Up
-- +goose StatementBegin
-- 000007_media — WP03 core: signed direct uploads, structural scan, ffmpeg
-- processing, playback/embed tokens, embed allowlist and per-tenant storage
-- accounting. The storage/transcode adapters are provisional and local
-- (ADR-005); no object-storage or media-provider vendor is chosen here.


CREATE TABLE IF NOT EXISTS media_assets (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  branch_id uuid REFERENCES branches(id) ON DELETE SET NULL,
  name text NOT NULL,
  kind text NOT NULL CHECK (kind IN ('video', 'audio', 'image', 'pdf')),
  mime text NOT NULL DEFAULT '',
  size_bytes bigint NOT NULL DEFAULT 0 CHECK (size_bytes >= 0),
  checksum text NOT NULL DEFAULT '',
  state text NOT NULL DEFAULT 'uploading'
    CHECK (state IN ('uploading', 'scanning', 'processing', 'ready', 'failed', 'quarantined', 'archived')),
  storage_key text NOT NULL DEFAULT '',
  error text NOT NULL DEFAULT '',
  uploaded_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  ready_at timestamptz
);
CREATE INDEX IF NOT EXISTS media_assets_tenant_created_idx ON media_assets (tenant_id, created_at DESC);

CREATE TABLE IF NOT EXISTS media_uploads (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  asset_id uuid NOT NULL REFERENCES media_assets(id) ON DELETE CASCADE,
  token_hash text NOT NULL UNIQUE,
  max_bytes bigint NOT NULL CHECK (max_bytes > 0),
  expires_at timestamptz NOT NULL,
  consumed_at timestamptz,
  created_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS media_variants (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  asset_id uuid NOT NULL REFERENCES media_assets(id) ON DELETE CASCADE,
  kind text NOT NULL CHECK (kind IN ('hls', 'thumbnail', 'poster', 'original')),
  storage_key text NOT NULL,
  width integer NOT NULL DEFAULT 0,
  height integer NOT NULL DEFAULT 0,
  duration_seconds integer NOT NULL DEFAULT 0,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS media_variants_asset_idx ON media_variants (asset_id);

CREATE TABLE IF NOT EXISTS media_jobs (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  asset_id uuid NOT NULL REFERENCES media_assets(id) ON DELETE CASCADE,
  kind text NOT NULL CHECK (kind IN ('scan', 'transcode')),
  status text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'done', 'failed')),
  attempts integer NOT NULL DEFAULT 0,
  last_error text NOT NULL DEFAULT '',
  run_after timestamptz NOT NULL DEFAULT now(),
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS media_jobs_claim_idx ON media_jobs (status, run_after);
CREATE INDEX IF NOT EXISTS media_jobs_asset_idx ON media_jobs (asset_id);

CREATE TABLE IF NOT EXISTS media_playback_tokens (
  id uuid PRIMARY KEY,
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  asset_id uuid NOT NULL REFERENCES media_assets(id) ON DELETE CASCADE,
  token_hash text NOT NULL UNIQUE,
  purpose text NOT NULL DEFAULT 'playback' CHECK (purpose IN ('playback', 'embed')),
  expires_at timestamptz NOT NULL,
  created_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS media_embed_hosts (
  tenant_id uuid NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  host text NOT NULL,
  created_by uuid REFERENCES users(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (tenant_id, host)
);

-- ---------------------------------------------------------------------------
-- RLS: every media row is tenant-scoped. Uploads/playback resolve the tenant
-- from the token row before touching content. Jobs are claimed by the trusted
-- worker under explicit platform scope only.
-- ---------------------------------------------------------------------------
ALTER TABLE media_assets ENABLE ROW LEVEL SECURITY;
ALTER TABLE media_uploads ENABLE ROW LEVEL SECURITY;
ALTER TABLE media_variants ENABLE ROW LEVEL SECURITY;
ALTER TABLE media_jobs ENABLE ROW LEVEL SECURITY;
ALTER TABLE media_playback_tokens ENABLE ROW LEVEL SECURITY;
ALTER TABLE media_embed_hosts ENABLE ROW LEVEL SECURITY;

DO $$
DECLARE
  t text;
  tables text[] := ARRAY['media_assets', 'media_uploads', 'media_variants', 'media_jobs', 'media_playback_tokens', 'media_embed_hosts'];
BEGIN
  FOREACH t IN ARRAY tables LOOP
    EXECUTE format('DROP POLICY IF EXISTS %I ON %I', t || '_tenant_access', t);
    EXECUTE format(
      'CREATE POLICY %I ON %I USING (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid) WITH CHECK (tenant_id = nullif(current_setting(''app.tenant_id'', true), '''')::uuid)',
      t || '_tenant_access', t);
  END LOOP;
END $$;

DROP POLICY IF EXISTS media_jobs_platform_claim ON media_jobs;
CREATE POLICY media_jobs_platform_claim ON media_jobs
  USING (nullif(current_setting('app.platform', true), '') = '1')
  WITH CHECK (nullif(current_setting('app.platform', true), '') = '1');

GRANT SELECT, INSERT, UPDATE, DELETE ON
  media_assets, media_uploads, media_variants, media_jobs,
  media_playback_tokens, media_embed_hosts
TO dexotic_app;

-- +goose StatementEnd
