# WP03 evidence — media uploads, processing, playback and embedding

Date: 2026-12-06
Status: core verified with provisional local adapters; object-storage and transcode
vendor selection deferred to G1 (ADR-005). G0–G5 remain unapproved.

## Scope verified

- Signed direct uploads: one-time scoped tokens, per-kind size ceilings, MIME
  magic-byte match, tenant quota check against the published `storage_gb` plan
  limit (`media_assets`, `media_uploads`).
- Durable scan/transcode pipeline driven by the worker (`media_jobs`): structural
  scan, `uploading → scanning → processing → ready`, bounded retries, terminal
  failure after 3 attempts, quarantine path.
- Derived variants (`media_variants`): thumbnail/HLS/poster keys produced by the
  provisional ffmpeg adapter and published atomically.
- Playback and embed tokens (`media_playback_tokens`) with server-side TTL and
  tenant-scoped resolution; embed allowlist (`media_embed_hosts`) enforced per
  origin.
- Per-tenant storage accounting (`SumBytes`) surfaced as quota in the library.
- Tenant isolation through RLS on every media table plus a platform-scope job
  claim policy.
- Live Next.js adapter for LR-12 (`data.get` + `requestMediaUpload`) against the
  real Go API.

Out of scope by decision: managed object storage, managed transcoding, CDN,
DRM, and virus-engine integration beyond the structural scanner. See ADR-005.

## Migration

`db/migrations/000007_media.sql` applied to `dexotic_lms_dev` and
`dexotic_lms_test` with `psql -v ON_ERROR_STOP=1 -f`.

- 6 new tables: `media_assets`, `media_uploads`, `media_variants`, `media_jobs`,
  `media_playback_tokens`, `media_embed_hosts`.
- 7 policies: tenant-scope access on five tables, `media_embed_hosts_tenant_access`,
  and `media_jobs_platform_claim` for the worker.
- Test database state after `000001`–`000007`: **36 tables**, **35 RLS-enabled
  tables**, **56 policies** (WP02 baseline was 30 tables / 29 RLS-enabled / 49
  policies).

## Commands and results (real)

| Command | Result |
|---|---|
| `go build ./...` | EXIT 0 |
| `go vet ./...` | EXIT 0 |
| `go test ./...` | EXIT 0 — 9 packages ok |
| `go test -tags=integration -race -p 1 ./internal/...` | EXIT 0 — 12 packages ok, incl. `TestMediaRLSTenantIsolation` as `dexotic_app` |
| `node tools/guard-backend.mjs` | OK — import boundaries, handler no direct SQL, domain no chi/pgx, `x-provisional`, config lint |
| `node tools/select-runtime.mjs live && npm --workspace @lms/web run typecheck` | EXIT 0 |
| `npm run verify` (demo restored) | EXIT 0 — 16 files / 166 tests |
| `npm run baseline:check` | EXIT 0 — 8 specifications unchanged |
| OpenAPI parse | 42 paths / 66 schemas, 9 media paths, 46 provisional operations, `info.version: 0.0.4-wp03-provisional` |
| `bash docs/backend/evidence/WP03/wp03-e2e.sh` against Go API + worker + real PostgreSQL `:8099` | **39 passed, 0 failed** |

## End-to-end coverage (39 assertions)

- Health, admin/owner/other accounts, tenant provisioning.
- Plan assigned with a published `storage_gb = 1` limit; library quota reflects it.
- Upload validation: unsupported extension rejected (400), over-quota request
  rejected (409), non-member denied (404).
- Signed upload: token issued, body accepted (202), token is one-time (409 on
  replay), unknown token rejected (404).
- Worker pipeline: asset reaches `ready` through scan + transcode.
- Playback: token issued (200), served as `image/jpeg`, non-zero bytes.
- Embed allowlist: list, add (201), invalid host rejected (400), unlisted origin
  rejected (403), allowlisted origin accepted (200), remove (200).
- Retry guard: retrying a `ready` asset rejected (409).
- Cross-tenant isolation: non-member denied library and playback (404).

## Bugs found and fixed during WP03 verification

Two real defects surfaced from the live E2E run and were fixed with unit +
integration coverage:

1. **`db.MapError(nil, …)` returned an internal error.** The shared helper fell
   through to `CodeInternal` when passed `nil`. Ten media repository writes call
   it unconditionally after a successful `Exec`, so every successful asset/upload
   insert failed with `500`. Fixed by making `MapError(nil, …)` return `nil`; the
   two call sites that intentionally passed `nil` (invitation re-redemption,
   domain delete of a missing row) now return explicit `conflict`/`not_found`
   instead of relying on the bug.
2. **`Asset.Transition` used a value receiver and never advanced state.** Every
   upload persisted the old `uploading` state, and the worker then failed with
   `uploading → processing`. Fixed to a pointer receiver that assigns the new
   state; the domain transition table is unchanged.

The E2E fixture also originally embedded a malformed 1×1 PNG that ffmpeg 8
rejects (`chunk too big`); it was replaced with a valid RGBA 1×1 PNG so the
transcode assertion exercises a real file.

## RLS negative test (real runtime role)

`internal/media/infrastructure/postgres_test/rls_test.go` runs as `dexotic_app`
(NOSUPERUSER/NOBYPASSRLS):

- Tenant A sees only its own assets/jobs/tokens.
- A cross-tenant `media_assets` insert is rejected by `WITH CHECK`.
- With no tenant context, media rows are invisible.
- The worker can claim jobs only through `media_jobs_platform_claim`.

## Reproduce

```bash
# 1. Apply the migration to the dev/test DB (forward-only).
psql "postgres:///dexotic_lms_dev?host=/tmp&sslmode=disable" -v ON_ERROR_STOP=1 \
  -f db/migrations/000007_media.sql
psql "postgres:///dexotic_lms_test?host=/tmp&sslmode=disable" -v ON_ERROR_STOP=1 \
  -f db/migrations/000007_media.sql

# 2. Start the API (public upload/playback routes mount before auth).
LMS_API_ADDR=:8099 LMS_PLATFORM_ADMIN_EMAILS=wp03-admin@example.com \
  LMS_MEDIA_STORAGE_DIR=/tmp/wp03-media go run ./apps/api

# 3. Start the worker (structural scan + ffmpeg transcode).
LMS_PLATFORM_ADMIN_EMAILS=wp03-admin@example.com \
  LMS_MEDIA_STORAGE_DIR=/tmp/wp03-media go run ./apps/worker

# 4. Run the end-to-end script.
bash docs/backend/evidence/WP03/wp03-e2e.sh
```

## Notes / limitations

- Storage is the provisional local filesystem (`LMS_MEDIA_STORAGE_DIR`), scanning
  is structural only (`clamscan` is not installed), and transcoding shells out to
  the local `ffmpeg`/`ffprobe` pair. A managed provider replaces these at G1.
- Upload and playback tokens carry a tenant prefix so the unauthenticated request
  can set the RLS scope before reading the token row; raw tokens are never stored.
- Size ceilings are provisional platform defaults; only the `storage_gb` plan
  limit bounds the tenant total, and an unpublished limit means unlimited.
- The library exposes quota from the platform catalog only; no pricing, invoice or
  payment data is involved.
